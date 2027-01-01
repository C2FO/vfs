package azure

import (
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/suite"

	"github.com/c2fo/vfs/v7"
	"github.com/c2fo/vfs/v7/backend/azure/mocks"
	"github.com/c2fo/vfs/v7/backend/internal/samefile"
)

type sameFileTestSuite struct {
	suite.Suite
}

func TestSameFile(t *testing.T) {
	suite.Run(t, new(sameFileTestSuite))
}

func (s *sameFileTestSuite) file(client Client, container, filePath string) *File {
	f, err := (&FileSystem{client: client, options: &Options{}}).NewFile(container, filePath)
	s.Require().NoError(err)
	return f.(*File)
}

// fakeBlobs is a server that stores blobs by path. It fails HEAD requests for an account in headStatus.
type fakeBlobs struct {
	mu         sync.Mutex
	url        string
	blobs      map[string]string
	etags      map[string]int
	version    int
	blocks     string
	headStatus map[string]int
}

func (f *fakeBlobs) put(p, content string) {
	f.version++
	f.blobs[p], f.etags[p] = content, f.version
}

func (f *fakeBlobs) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	p := r.URL.Path
	switch r.Method {
	case http.MethodPut:
		if from := r.Header.Get("x-ms-copy-source"); from != "" {
			u, _ := url.Parse(from)
			f.put(p, f.blobs[u.Path])
			w.Header().Set("x-ms-copy-status", "success")
			w.WriteHeader(http.StatusAccepted)
			return
		}
		body, _ := io.ReadAll(r.Body)
		switch r.URL.Query().Get("comp") {
		case "block":
			f.blocks += string(body)
		case "blocklist":
			f.put(p, f.blocks)
			f.blocks = ""
		default:
			f.put(p, string(body))
		}
		w.WriteHeader(http.StatusCreated)
	case http.MethodDelete:
		delete(f.blobs, p)
		w.WriteHeader(http.StatusAccepted)
	default:
		for account, status := range f.headStatus {
			if r.Method == http.MethodHead && strings.Contains(r.Header.Get("Authorization"), "SharedKey "+account+":") {
				w.WriteHeader(status)
				return
			}
		}
		content, ok := f.blobs[p]
		if !ok {
			w.Header().Set("x-ms-error-code", "BlobNotFound")
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("ETag", fmt.Sprintf("%q", strconv.Itoa(f.etags[p])))
		w.Header().Set("Last-Modified", time.Unix(1700000000, 0).UTC().Format(http.TimeFormat))
		http.ServeContent(w, r, "", time.Time{}, strings.NewReader(content))
	}
}

func (f *fakeBlobs) contents() map[string]string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return maps.Clone(f.blobs)
}

const samePath = "/container/file.txt"

// server returns a fake server, holding content at samePath unless it is empty. The version makes its ETags distinct.
func (s *sameFileTestSuite) server(content string, version int) *fakeBlobs {
	f := &fakeBlobs{blobs: map[string]string{}, etags: map[string]int{}, version: version, headStatus: map[string]int{}}
	if content != "" {
		f.put(samePath, content)
	}
	srv := httptest.NewServer(f)
	s.T().Cleanup(srv.Close)
	f.url = srv.URL
	return f
}

// fileAt opens file.txt on the server at serviceURL through a file system of its own.
func (s *sameFileTestSuite) fileAt(serviceURL, account string) *File {
	f, err := NewFileSystem(WithOptions(Options{ServiceURL: serviceURL, AccountName: account, AccountKey: "a2V5"})).
		NewFile("container", "/file.txt")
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
func otherName(serviceURL string) string {
	return strings.Replace(serviceURL, "127.0.0.1", "localhost", 1)
}

func (s *sameFileTestSuite) TestMoveOntoItself() {
	for name, move := range moves {
		s.Run(name, func() {
			server := s.server("content", 0)
			kept := map[string]string{samePath: "content"}

			s.Require().NoError(move(s.fileAt(server.url, "one"), s.fileAt(server.url, "one")))
			s.Equal(kept, server.contents(), "one service URL")

			s.Require().NoError(move(s.fileAt(server.url, "one"), s.fileAt(otherName(server.url), "one")))
			s.Equal(kept, server.contents(), "two names for one service")

			server.headStatus["writer"] = http.StatusForbidden
			s.Require().NoError(move(s.fileAt(server.url, "one"), s.fileAt(otherName(server.url), "writer")))
			s.Equal(kept, server.contents(), "target that may not be read")

			server = s.server("", 0)
			source := s.fileAt(server.url, "one")
			_, err := source.Write([]byte("new"))
			s.Require().NoError(err)
			_, err = source.Seek(0, io.SeekStart)
			s.Require().NoError(err)
			s.Require().NoError(move(source, s.fileAt(otherName(server.url), "one")))
			s.Equal(map[string]string{samePath: "new"}, server.contents(), "source that was not committed")
		})
	}
}

// TestMoveToAnotherAccount uses equal keys, like two accounts opened with one service principal, which must not make the
// copy run on the source's account.
func (s *sameFileTestSuite) TestMoveToAnotherAccount() {
	for name, move := range moves {
		for _, old := range []string{"", "old"} {
			s.Run(fmt.Sprintf("%s over %q", name, old), func() {
				source, target := s.server("new", 0), s.server(old, 10)
				s.Require().NoError(move(s.fileAt(source.url, "one"), s.fileAt(target.url, "one")))
				s.Empty(source.contents())
				s.Equal(map[string]string{samePath: "new"}, target.contents())
			})
		}
	}
}

func (s *sameFileTestSuite) TestFailedLookupDiscardsTargetWrite() {
	server := s.server("content", 0)
	server.headStatus["broken"] = http.StatusBadRequest
	target := s.fileAt(otherName(server.url), "broken")
	_, err := target.Write([]byte("draft"))
	s.Require().NoError(err)
	s.Require().Error(s.fileAt(server.url, "one").MoveToFile(target))
	s.Equal(map[string]string{samePath: "content"}, server.contents())
}

// TestBlobsWithoutETag uses custom clients that predate BlobProperties.ETag. Nothing may be copied or deleted on a guess.
func (s *sameFileTestSuite) TestBlobsWithoutETag() {
	now := time.Now()
	file := func(props *BlobProperties) *File {
		client := mocks.NewClient(s.T())
		client.EXPECT().Properties("container", "/file.txt").Return(props, nil).Maybe()
		return s.file(client, "container", "/file.txt")
	}
	props := &BlobProperties{Size: new(int64(4)), LastModified: &now}
	s.Require().ErrorContains(file(props).MoveToFile(file(props)), "cannot tell")
	_, err := file(nil).blobID()
	s.Require().ErrorIs(err, errNoProperties)
}

// TestUncommittedTargetWriteIsDiscarded relies on the mock failing the test if the write is uploaded.
func (s *sameFileTestSuite) TestUncommittedTargetWriteIsDiscarded() {
	client := mocks.NewClient(s.T())
	client.EXPECT().Properties("container", "/file.txt").Return(&BlobProperties{Size: new(int64(4))}, nil).Maybe()
	source := s.file(client, "container", "/file.txt")
	target, err := source.location.NewFile("file.txt")
	s.Require().NoError(err)
	_, err = target.Write([]byte("draft"))
	s.Require().NoError(err)

	s.Require().NoError(source.MoveToFile(target))
}

func (s *sameFileTestSuite) TestCompareServers() {
	tests := []struct {
		name     string
		a, b     Options
		expected samefile.Server
	}{
		{name: "other credentials", a: Options{AccountName: "one"}, b: Options{AccountName: "one", TenantID: "tenant"}, expected: samefile.Same},
		{
			name: "default and explicit service URL", a: Options{AccountName: "one"},
			b: Options{AccountName: "one", ServiceURL: "https://one.blob.core.windows.net"}, expected: samefile.Same,
		},
		{
			name: "service URL spelled differently", a: Options{AccountName: "one"},
			b: Options{ServiceURL: "https://ONE.blob.core.windows.net/"}, expected: samefile.Same,
		},
		{name: "other account", a: Options{AccountName: "one"}, b: Options{AccountName: "two"}, expected: samefile.Different},
		{
			name: "secondary endpoint", a: Options{AccountName: "one"},
			b: Options{ServiceURL: "https://one-secondary.blob.core.windows.net"},
		},
		{name: "other service", a: Options{AccountName: "one"}, b: Options{AccountName: "one", ServiceURL: "http://localhost:10000"}},
		{name: "invalid service URL", a: Options{ServiceURL: ":"}, b: Options{ServiceURL: ":"}},
	}
	for i := range tests {
		tt := &tests[i]
		s.Run(tt.name, func() {
			s.Equal(tt.expected, compareServers(&FileSystem{options: &tt.a}, &FileSystem{options: &tt.b}))
		})
	}
}
