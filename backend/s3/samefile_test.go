package s3

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/suite"

	"github.com/c2fo/vfs/v7"
	"github.com/c2fo/vfs/v7/backend/internal/samefile"
	"github.com/c2fo/vfs/v7/backend/s3/mocks"
	"github.com/c2fo/vfs/v7/options/newfile"
)

type fakeObject struct {
	content, contentType string
	modified             time.Time
}

// fakeS3 is a server that stores objects by path. HEAD requests signed with a key in headStatus fail with that status.
type fakeS3 struct {
	mu         sync.Mutex
	url        string
	objects    map[string]fakeObject
	clock      time.Time
	headStatus map[string]int
}

func (f *fakeS3) put(p, content, contentType string) {
	f.clock = f.clock.Add(time.Second)
	f.objects[p] = fakeObject{content: content, contentType: contentType, modified: f.clock}
}

func (f *fakeS3) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	p := r.URL.Path
	switch r.Method {
	case http.MethodPut:
		if from := r.Header.Get("X-Amz-Copy-Source"); from != "" {
			from, _ = url.PathUnescape(from)
			source, ok := f.objects["/"+from]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			f.put(p, source.content, source.contentType)
			_, _ = io.WriteString(w, "<CopyObjectResult></CopyObjectResult>")
			return
		}
		body := io.Reader(r.Body)
		if r.Header.Get("X-Amz-Decoded-Content-Length") != "" {
			body = httputil.NewChunkedReader(r.Body)
		}
		content, _ := io.ReadAll(body)
		f.put(p, string(content), r.Header.Get("Content-Type"))
	case http.MethodDelete:
		delete(f.objects, p)
		w.WriteHeader(http.StatusNoContent)
	default:
		for key, status := range f.headStatus {
			if r.Method == http.MethodHead && strings.Contains(r.Header.Get("Authorization"), "Credential="+key+"/") {
				w.WriteHeader(status)
				return
			}
		}
		object, ok := f.objects[p]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("ETag", fmt.Sprintf("%q", fmt.Sprintf("%x", object.content)))
		w.Header().Set("Last-Modified", object.modified.UTC().Format(http.TimeFormat))
		http.ServeContent(w, r, "", time.Time{}, strings.NewReader(object.content))
	}
}

func (f *fakeS3) contents() map[string]string {
	f.mu.Lock()
	defer f.mu.Unlock()
	got := map[string]string{}
	for p, object := range f.objects {
		got[p] = object.content
	}
	return got
}

type sameFileTestSuite struct {
	suite.Suite
}

func TestSameFile(t *testing.T) {
	suite.Run(t, new(sameFileTestSuite))
}

const samePath = "/bucket/file.txt"

// server returns a fake server, holding content at samePath unless it is empty.
func (s *sameFileTestSuite) server(content string) *fakeS3 {
	f := &fakeS3{objects: map[string]fakeObject{}, clock: time.Unix(1700000000, 0), headStatus: map[string]int{}}
	if content != "" {
		f.put(samePath, content, "")
	}
	srv := httptest.NewServer(f)
	s.T().Cleanup(srv.Close)
	f.url = srv.URL
	return f
}

// file opens a file on the server at endpoint through a file system of its own.
func (s *sameFileTestSuite) file(endpoint, accessKey, key string) *File {
	f, err := NewFileSystem(WithOptions(Options{
		Endpoint: endpoint, AccessKeyID: accessKey, SecretAccessKey: "secret", Region: "us-east-1", ForcePathStyle: true,
	})).NewFile("bucket", key)
	s.Require().NoError(err)
	return f.(*File)
}

// wrappedLocation hides the backend's own type, as a caller's decorator would.
type wrappedLocation struct{ vfs.Location }

var moves = map[string]func(source, target vfs.File) error{
	"MoveToFile": func(source, target vfs.File) error { return source.MoveToFile(target) },
	"MoveToLocation": func(source, target vfs.File) error {
		_, err := source.MoveToLocation(target.Location())
		return err
	},
	"MoveToLocation, wrapped": func(source, target vfs.File) error {
		_, err := source.MoveToLocation(wrappedLocation{target.Location()})
		return err
	},
}

// otherName returns another name for the server, which therefore isn't known to be the same one.
func otherName(endpoint string) string { return strings.Replace(endpoint, "127.0.0.1", "localhost", 1) }

func (s *sameFileTestSuite) TestMoveOntoItself() {
	for name, move := range moves {
		s.Run(name, func() {
			server := s.server("content")
			kept := map[string]string{samePath: "content"}

			s.Require().NoError(move(s.file(server.url, "key", "/file.txt"), s.file(server.url, "other", "/file.txt")))
			s.Equal(kept, server.contents(), "one endpoint")

			s.Require().NoError(move(s.file(server.url, "key", "/file.txt"), s.file(otherName(server.url), "key", "/file.txt")))
			s.Equal(kept, server.contents(), "two names for one endpoint")

			server.headStatus["writer"] = http.StatusForbidden
			// Close checks that a streamed upload exists, so the move fails, but the file must survive
			s.Require().Error(move(s.file(server.url, "key", "/file.txt"), s.file(otherName(server.url), "writer", "/file.txt")))
			s.Equal(kept, server.contents(), "target that may not be read")

			server = s.server("")
			source := s.file(server.url, "key", "/file.txt")
			_, err := source.Write([]byte("new"))
			s.Require().NoError(err)
			_, err = source.Seek(0, io.SeekStart)
			s.Require().NoError(err)
			s.Require().NoError(move(source, s.file(otherName(server.url), "key", "/file.txt")))
			s.Equal(map[string]string{samePath: "new"}, server.contents(), "source that was not committed")
		})
	}
}

// TestMoveToAnotherServer uses one access key for both servers, which must not make the copy run on the source's server.
func (s *sameFileTestSuite) TestMoveToAnotherServer() {
	for name, move := range moves {
		for _, old := range []string{"", "old"} {
			s.Run(fmt.Sprintf("%s over %q", name, old), func() {
				source, target := s.server("new"), s.server(old)
				s.Require().NoError(move(s.file(source.url, "key", "/file.txt"), s.file(target.url, "key", "/file.txt")))
				s.Empty(source.contents())
				s.Equal(map[string]string{samePath: "new"}, target.contents())
			})
		}
	}

	s.Run("another name", func() {
		source, target := s.server("new"), s.server("")
		sourceFile := s.file(source.url, "key", "/file.txt")
		sourceFile.opts = append(sourceFile.opts, newfile.WithContentType("text/csv"))
		s.Require().NoError(sourceFile.MoveToFile(s.file(target.url, "key", "/other.txt")))
		s.Empty(source.contents())
		s.Equal(map[string]string{"/bucket/other.txt": "new"}, target.contents())
		s.Equal("text/csv", target.objects["/bucket/other.txt"].contentType)
	})
}

func (s *sameFileTestSuite) TestFailedLookupDiscardsTargetWrite() {
	for name, move := range moves {
		s.Run(name, func() {
			server := s.server("content")
			server.headStatus["broken"] = http.StatusBadRequest
			target := s.file(otherName(server.url), "broken", "/file.txt")
			if name == "MoveToFile" {
				_, err := target.Write([]byte("draft"))
				s.Require().NoError(err)
			}
			s.Require().Error(move(s.file(server.url, "key", "/file.txt"), target))
			s.Equal(map[string]string{samePath: "content"}, server.contents())
		})
	}
}

func (s *sameFileTestSuite) TestNoMetadata() {
	client := mocks.NewClient(s.T())
	client.EXPECT().HeadObject(mock.Anything, mock.Anything).Return(nil, nil)
	f, err := NewFileSystem(WithClient(client)).NewFile("bucket", "/file.txt")
	s.Require().NoError(err)
	_, err = f.(*File).objectID()
	s.Require().ErrorIs(err, errNoMetadata)
}

func (s *sameFileTestSuite) TestCompareServers() {
	tests := []struct {
		name     string
		a, b     Options
		expected samefile.Server
	}{
		{name: "other credentials", a: Options{Region: "us-east-1", AccessKeyID: "a"}, b: Options{Region: "us-east-1"}, expected: samefile.Same},
		{name: "other region", a: Options{Region: "us-east-1"}, b: Options{Region: "eu-west-1"}, expected: samefile.Same},
		{name: "China partition", a: Options{Region: "us-east-1"}, b: Options{Region: "cn-north-1"}, expected: samefile.Different},
		{name: "GovCloud partition", a: Options{Region: "us-east-1"}, b: Options{Region: "us-gov-west-1"}, expected: samefile.Different},
		{name: "isolated partition", a: Options{Region: "us-east-1"}, b: Options{Region: "us-iso-east-1"}, expected: samefile.Different},
		{
			name: "default and explicit endpoint", a: Options{Region: "us-east-1"},
			b: Options{Region: "us-east-1", Endpoint: "https://s3.us-east-1.amazonaws.com"}, expected: samefile.Same,
		},
		{
			name: "explicit China endpoint", a: Options{Region: "cn-north-1"},
			b: Options{Region: "cn-north-1", Endpoint: "https://s3.cn-north-1.amazonaws.com.cn"}, expected: samefile.Same,
		},
		{
			name: "explicit GovCloud endpoint", a: Options{Region: "us-gov-west-1"},
			b: Options{Region: "us-gov-west-1", Endpoint: "https://s3.us-gov-west-1.amazonaws.com"}, expected: samefile.Same,
		},
		{
			name: "endpoint spelled differently", a: Options{Region: "us-east-1", Endpoint: "http://LOCALHOST:9000/"},
			b: Options{Region: "us-east-1", Endpoint: "http://localhost:9000"}, expected: samefile.Same,
		},
		{
			name: "other port", a: Options{Region: "us-east-1", Endpoint: "http://localhost:9000"},
			b: Options{Region: "us-east-1", Endpoint: "http://localhost:9001"},
		},
		{
			name: "load balancer on AWS", a: Options{Region: "us-east-1"},
			b: Options{Region: "us-east-1", Endpoint: "http://s3-proxy-1.us-east-1.elb.amazonaws.com"},
		},
		{
			name: "virtual machine on AWS", a: Options{Region: "us-east-1"},
			b: Options{Region: "us-east-1", Endpoint: "http://ec2-1-2-3-4.compute-1.amazonaws.com:9000"},
		},
	}
	for i := range tests {
		tt := &tests[i]
		s.Run(tt.name, func() {
			s.Equal(tt.expected, compareServers(&FileSystem{options: tt.a}, &FileSystem{options: tt.b}))
		})
	}

	s.Run("custom client", func() {
		client := mocks.NewClient(s.T())
		s.Equal(samefile.Same, compareServers(&FileSystem{client: client}, &FileSystem{client: client}))
		s.Equal(samefile.Unknown, compareServers(&FileSystem{client: client}, &FileSystem{client: mocks.NewClient(s.T())}))
	})
	s.Run("custom resolver", func() {
		resolver := s3.EndpointResolverFromURL("http://localhost:9000")
		legacy := s3.WithEndpointResolver(resolver) //nolint:staticcheck // deprecated, but callers can still use it
		s.Equal(server{}, serverOf(s3.New(s3.Options{Region: "us-east-1"}, legacy)))
		s.Equal(server{}, serverOf(s3.New(s3.Options{Region: "us-east-1", EndpointResolverV2: customResolver{}})))
	})
}

type customResolver struct{ s3.EndpointResolverV2 }

func (s *sameFileTestSuite) TestEndpointServer() {
	aws := map[string]string{
		"https://s3.amazonaws.com":                                      "aws",
		"https://s3-us-west-2.amazonaws.com":                            "aws",
		"https://s3.dualstack.us-west-2.amazonaws.com":                  "aws",
		"https://s3-fips.us-east-1.amazonaws.com":                       "aws",
		"https://s3-accelerate.amazonaws.com":                           "aws",
		"https://bucket.vpce-1a2b-3c4d.s3.us-east-1.vpce.amazonaws.com": "aws",
		"https://s3-fips.us-gov-west-1.amazonaws.com":                   "aws-us-gov",
		"https://s3.dualstack.cn-north-1.amazonaws.com.cn":              "aws-cn",
	}
	for endpoint, expected := range aws {
		s.Equal(server{name: expected, aws: true}, endpointServer(endpoint, ""), endpoint)
	}
	s.Equal(server{name: "not-a-url"}, endpointServer("not-a-url", ""))
}
