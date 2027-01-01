package gs

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"cloud.google.com/go/storage"
	"github.com/fsouza/fake-gcs-server/fakestorage"
	"github.com/stretchr/testify/suite"
	"google.golang.org/api/googleapi"
	"google.golang.org/api/option"
)

const (
	sameBucket = "bucket"
	sameObject = "file.txt"
)

type sameFileTestSuite struct {
	suite.Suite
}

func TestSameFile(t *testing.T) {
	suite.Run(t, new(sameFileTestSuite))
}

// server returns a fake server holding one object. The generation and creation time are fixed, so that objects on two
// servers differ only in what a test changes.
func (s *sameFileTestSuite) server(content string, generation int64) *fakestorage.Server {
	server := fakestorage.NewServer(Objects{{
		ObjectAttrs: fakestorage.ObjectAttrs{
			BucketName: sameBucket, Name: sameObject, Generation: generation, Created: time.Unix(1700000000, 0),
		},
		Content: []byte(content),
	}})
	s.T().Cleanup(server.Stop)
	return server
}

func (s *sameFileTestSuite) file(client *storage.Client) *File {
	f, err := NewFileSystem(WithClient(client)).NewFile(sameBucket, "/"+sameObject)
	s.Require().NoError(err)
	return f.(*File)
}

// readsFail answers every GET with a status, as for an account that may write but not read.
type readsFail struct {
	http.RoundTripper
	status int
}

func (r readsFail) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Method != http.MethodGet {
		return r.RoundTripper.RoundTrip(req)
	}
	return &http.Response{
		StatusCode: r.status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("")), Request: req,
	}, nil
}

func (s *sameFileTestSuite) clientWithoutReads(server *fakestorage.Server, status int) *storage.Client {
	client, err := storage.NewClient(s.T().Context(),
		option.WithHTTPClient(&http.Client{Transport: readsFail{server.HTTPClient().Transport, status}}))
	s.Require().NoError(err)
	return client
}

func (s *sameFileTestSuite) requireMoved(source, target *fakestorage.Server) {
	ctx := s.T().Context()
	s.Equal("new", string(mustReadObject(ctx, target.Client().Bucket(sameBucket), sameObject)))
	s.False(objectExists(ctx, source.Client().Bucket(sameBucket), sameObject))
}

func (s *sameFileTestSuite) TestOneObjectIsKept() {
	server := s.server("content", 1)
	s.Require().NoError(s.file(server.Client()).MoveToFile(s.file(server.Client())))
	_, err := s.file(server.Client()).MoveToLocation(s.file(server.Client()).Location())
	s.Require().NoError(err)
	s.Equal("content", string(mustReadObject(s.T().Context(), server.Client().Bucket(sameBucket), sameObject)))
}

func (s *sameFileTestSuite) TestTwoServersWithOneGeneration() {
	source, target := s.server("new", 1), s.server("old", 1)
	s.Require().NoError(s.file(source.Client()).MoveToFile(s.file(target.Client())))
	s.requireMoved(source, target)
}

func (s *sameFileTestSuite) TestTwoServersWithDifferentGenerations() {
	source, target := s.server("new", 1), s.server("old", 2)
	_, err := s.file(source.Client()).MoveToLocation(s.file(target.Client()).Location())
	s.Require().NoError(err)
	s.requireMoved(source, target)
}

func (s *sameFileTestSuite) TestWriteOnlyTarget() {
	source, target := s.server("new", 1), s.server("old", 1)
	targetFile := s.file(s.clientWithoutReads(target, http.StatusForbidden))
	s.Require().NoError(s.file(source.Client()).MoveToFile(targetFile))
	s.requireMoved(source, target)
}

func (s *sameFileTestSuite) TestFailedLookupClosesBothHandles() {
	source, target := s.server("new", 1), s.server("old", 1)
	sourceFile := s.file(source.Client())
	_, err := io.ReadAll(sourceFile)
	s.Require().NoError(err)
	_, err = sourceFile.Seek(0, io.SeekStart)
	s.Require().NoError(err)
	targetFile := s.file(s.clientWithoutReads(target, http.StatusBadRequest))
	targetFile.seekCalled = true

	err = sourceFile.MoveToFile(targetFile)
	var apiErr *googleapi.Error
	s.Require().ErrorAs(err, &apiErr)
	s.Equal(http.StatusBadRequest, apiErr.Code)
	s.False(sourceFile.seekCalled, "the source should be closed")
	s.False(targetFile.seekCalled, "the target should be closed")
	s.True(objectExists(s.T().Context(), source.Client().Bucket(sameBucket), sameObject))
}

func (s *sameFileTestSuite) TestSameServer() {
	tests := []struct {
		name     string
		a, b     Options
		expected bool
	}{
		{name: "default endpoint", a: Options{CredentialFile: "a.json"}, b: Options{APIKey: "key"}, expected: true},
		{name: "one endpoint", a: Options{Endpoint: "http://localhost"}, b: Options{Endpoint: "http://localhost"}, expected: true},
		{name: "other endpoint", a: Options{}, b: Options{Endpoint: "http://localhost"}},
		{name: "ignored endpoint", a: Options{}, b: Options{APIKey: "key", Endpoint: "http://localhost"}, expected: true},
	}
	for i := range tests {
		tt := &tests[i]
		s.Run(tt.name, func() {
			s.Equal(tt.expected, sameServer(NewFileSystem(WithOptions(tt.a)), NewFileSystem(WithOptions(tt.b))))
		})
	}

	s.Run("supplied client", func() {
		supplied := NewFileSystem(WithClient(s.server("content", 1).Client()))
		s.False(sameServer(supplied, supplied), "a supplied client doesn't reveal its endpoint")
	})
	s.Run("client created from options", func() {
		created := NewFileSystem(WithOptions(Options{Endpoint: "http://localhost"}))
		s.T().Setenv("STORAGE_EMULATOR_HOST", "localhost:1")
		_, err := created.Client()
		s.Require().NoError(err)
		s.True(sameServer(created, NewFileSystem(WithOptions(Options{Endpoint: "http://localhost"}))))
	})
}
