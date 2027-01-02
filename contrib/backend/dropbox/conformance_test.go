package dropbox

import (
	"bytes"
	"fmt"
	"io"
	iofs "io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/dropbox/dropbox-sdk-go-unofficial/v6/dropbox"
	"github.com/dropbox/dropbox-sdk-go-unofficial/v6/dropbox/files"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"

	"github.com/c2fo/vfs/v8"
	"github.com/c2fo/vfs/v8/backend/testsuite"
	"github.com/c2fo/vfs/v8/options"
)

// testBasePath mirrors the pre-existing folder the credentialed integration test runs in.
const testBasePath = "/vfs-test/"

// conformanceModes are the upload strategies the shared suites are run against.
var conformanceModes = []struct {
	name string
	opts []options.NewFileSystemOption[FileSystem]
	// chunked is true when every write must go through upload_session/*.
	chunked bool
}{
	{name: "SimpleUpload"},
	{
		name: "ChunkedUpload",
		opts: []options.NewFileSystemOption[FileSystem]{
			// A zero threshold sends every non-empty write through upload_session/*, however small
			// the suites' fixtures are. The chunk size does not divide them, so final chunks are short.
			WithMaxSimpleUploadSize(0),
			WithChunkSize(2),
		},
		chunked: true,
	},
}

// TestFakeConformance runs the shared conformance suite against an in-process fake Dropbox API.
func TestFakeConformance(t *testing.T) {
	for _, mode := range conformanceModes {
		t.Run(mode.name, func(t *testing.T) {
			fake, client := newFakeClient(t)
			fs := NewFileSystem(append([]options.NewFileSystemOption[FileSystem]{WithClient(client)}, mode.opts...)...)
			fake.seedFolder(testBasePath)
			loc, err := fs.NewLocation("", testBasePath)
			if err != nil {
				t.Fatalf("failed to create test location: %v", err)
			}

			// Matches the credentialed integration test.
			testsuite.RunConformanceTests(t, loc, testsuite.ConformanceOptions{SkipTouchTimestampTest: true})

			t.Run("UploadRoutes", func(t *testing.T) { verifyUploadRoutes(t, fake, loc, mode.chunked) })
		})
	}
}

// TestFakeIOConformance runs the shared IO suite against an in-process fake Dropbox API.
func TestFakeIOConformance(t *testing.T) {
	for _, mode := range conformanceModes {
		t.Run(mode.name, func(t *testing.T) {
			fake, client := newFakeClient(t)
			fs := NewFileSystem(append([]options.NewFileSystemOption[FileSystem]{WithClient(client)}, mode.opts...)...)
			fake.seedFolder(testBasePath)
			loc, err := fs.NewLocation("", testBasePath)
			if err != nil {
				t.Fatalf("failed to create test location: %v", err)
			}

			testsuite.RunIOTests(t, loc)

			t.Run("UploadRoutes", func(t *testing.T) { verifyUploadRoutes(t, fake, loc, mode.chunked) })
		})
	}
}

// verifyUploadRoutes performs its own write so it is independent of which suite cases ran, then
// asserts which upload routes that write used.
func verifyUploadRoutes(t *testing.T, fake *fakeDropbox, loc vfs.Location, chunked bool) {
	t.Helper()
	routes := []string{"upload", "upload_session/start", "upload_session/append_v2", "upload_session/finish"}
	before := map[string]int{}
	for _, r := range routes {
		before[r] = fake.calls(r)
	}

	f, err := loc.NewFile("route-check.txt")
	require.NoError(t, err)
	_, err = f.Write([]byte("route check payload"))
	require.NoError(t, err)
	require.NoError(t, f.Close())
	t.Cleanup(func() { _ = f.Delete() })

	delta := func(r string) int { return fake.calls(r) - before[r] }
	if chunked {
		assert.Zero(t, delta("upload"), "chunked mode must not use the simple route")
		assert.Positive(t, delta("upload_session/start"))
		assert.Positive(t, delta("upload_session/append_v2"), "payload spans several chunks")
		assert.Positive(t, delta("upload_session/finish"))
		return
	}
	assert.Positive(t, delta("upload"))
	assert.Zero(t, delta("upload_session/start"), "simple mode must not start upload sessions")
}

// FakeServerTestSuite verifies the fake rejects what the real API would reject, so that
// drift between the fake and the backend shows up as a failure rather than a silent pass.
type FakeServerTestSuite struct {
	suite.Suite
	fake   *fakeDropbox
	srv    *httptest.Server
	client files.Client
}

func TestFakeServerTestSuite(t *testing.T) {
	suite.Run(t, new(FakeServerTestSuite))
}

func (s *FakeServerTestSuite) SetupTest() {
	s.fake, s.srv, s.client = newFakeServer(s.T())
}

func (s *FakeServerTestSuite) post(path, token, argHeader, contentType string, body []byte) int {
	req, err := http.NewRequest(http.MethodPost, s.srv.URL+path, bytes.NewReader(body))
	s.Require().NoError(err)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if argHeader != "" {
		req.Header.Set("Dropbox-API-Arg", argHeader)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	resp, err := s.srv.Client().Do(req)
	s.Require().NoError(err)
	defer func() { _ = resp.Body.Close() }()
	return resp.StatusCode
}

func (s *FakeServerTestSuite) TestRequestValidation() {
	tests := []struct {
		name        string
		path        string
		token       string
		argHeader   string
		contentType string
		body        []byte
		expected    int
	}{
		{
			name:        "valid rpc request",
			path:        "/api/2/files/get_metadata",
			token:       fakeToken,
			contentType: "application/json",
			body:        []byte(`{"path":"/nope"}`),
			expected:    http.StatusConflict,
		},
		{
			name:        "missing authorization",
			path:        "/api/2/files/get_metadata",
			contentType: "application/json",
			body:        []byte(`{"path":"/nope"}`),
			expected:    http.StatusUnauthorized,
		},
		{
			name:        "wrong token",
			path:        "/api/2/files/get_metadata",
			token:       "other",
			contentType: "application/json",
			body:        []byte(`{"path":"/nope"}`),
			expected:    http.StatusUnauthorized,
		},
		{
			name:        "unknown route",
			path:        "/api/2/files/no_such_route",
			token:       fakeToken,
			contentType: "application/json",
			body:        []byte(`{}`),
			expected:    http.StatusNotFound,
		},
		{
			name:        "rpc route sent to content host",
			path:        "/content/2/files/get_metadata",
			token:       fakeToken,
			contentType: "application/json",
			body:        []byte(`{"path":"/nope"}`),
			expected:    http.StatusBadRequest,
		},
		{
			name:      "content route sent to api host",
			path:      "/api/2/files/upload",
			token:     fakeToken,
			argHeader: `{"path":"/x"}`,
			expected:  http.StatusBadRequest,
		},
		{
			name:        "rpc route with arg in header",
			path:        "/api/2/files/get_metadata",
			token:       fakeToken,
			argHeader:   `{"path":"/nope"}`,
			contentType: "application/json",
			expected:    http.StatusBadRequest,
		},
		{
			name:        "rpc route without json content type",
			path:        "/api/2/files/get_metadata",
			token:       fakeToken,
			contentType: "text/plain",
			body:        []byte(`{"path":"/nope"}`),
			expected:    http.StatusBadRequest,
		},
		{
			name:     "upload route without arg header",
			path:     "/content/2/files/upload",
			token:    fakeToken,
			expected: http.StatusBadRequest,
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			s.Equal(tt.expected, s.post(tt.path, tt.token, tt.argHeader, tt.contentType, tt.body))
		})
	}
}

func (s *FakeServerTestSuite) TestRootMetadataRefused() {
	_, err := s.client.GetMetadata(files.NewGetMetadataArg(""))
	s.Require().Error(err)
	s.Contains(err.Error(), "malformed_path")
}

func (s *FakeServerTestSuite) TestAddModeConflicts() {
	arg := files.NewUploadArg("/a.txt")
	arg.Mode = &files.WriteMode{}
	arg.Mode.Tag = fakeWriteModeAdd

	_, err := s.client.Upload(arg, bytes.NewReader([]byte("one")))
	s.Require().NoError(err)

	_, err = s.client.Upload(arg, bytes.NewReader([]byte("two")))
	s.Require().Error(err)

	var apiErr files.UploadAPIError
	s.Require().ErrorAs(err, &apiErr)
	s.Require().NotNil(apiErr.EndpointError)
	s.Require().NotNil(apiErr.EndpointError.Path)
	s.Require().NotNil(apiErr.EndpointError.Path.Reason)
	s.Equal(files.WriteErrorConflict, apiErr.EndpointError.Path.Reason.Tag)
}

func (s *FakeServerTestSuite) TestSessionFinishAddModeConflictIsTyped() {
	arg := files.NewUploadArg("/exists.txt")
	arg.Mode = &files.WriteMode{}
	arg.Mode.Tag = fakeWriteModeOvwr
	_, err := s.client.Upload(arg, bytes.NewReader([]byte("one")))
	s.Require().NoError(err)

	start, err := s.client.UploadSessionStart(files.NewUploadSessionStartArg(), bytes.NewReader([]byte("two")))
	s.Require().NoError(err)

	commit := files.NewCommitInfo("/exists.txt")
	commit.Mode = &files.WriteMode{}
	commit.Mode.Tag = fakeWriteModeAdd
	_, err = s.client.UploadSessionFinish(
		files.NewUploadSessionFinishArg(files.NewUploadSessionCursor(start.SessionId, 3), commit), nil)
	s.Require().Error(err)

	var apiErr files.UploadSessionFinishAPIError
	s.Require().ErrorAs(err, &apiErr)
	s.Require().NotNil(apiErr.EndpointError)
	s.Require().NotNil(apiErr.EndpointError.Path, "finish nests the WriteError directly under path")
	s.Equal(files.WriteErrorConflict, apiErr.EndpointError.Path.Tag)
}

func (s *FakeServerTestSuite) TestChunkedTouch() {
	fs := NewFileSystem(WithClient(s.client), WithMaxSimpleUploadSize(1024), WithChunkSize(256))
	payload := bytes.Repeat([]byte("touch me "), 400)

	f, err := fs.NewFile("", "/touch/payload.bin")
	s.Require().NoError(err)
	_, err = f.Write(payload)
	s.Require().NoError(err)
	s.Require().NoError(f.Close())

	starts := s.fake.calls("upload_session/start")
	s.Require().NoError(f.Touch())
	s.Require().NoError(f.Close())
	s.Equal(starts+1, s.fake.calls("upload_session/start"), "touching a large file re-uploads it through a session")

	cm, ok := s.fake.clientModified("/touch/payload.bin")
	s.Require().True(ok)
	s.WithinDuration(time.Now(), cm, time.Minute, "Touch sets client_modified")

	got, err := fs.NewFile("", "/touch/payload.bin")
	s.Require().NoError(err)
	read, err := io.ReadAll(got)
	s.Require().NoError(err)
	s.Require().NoError(got.Close())
	s.Equal(payload, read, "content is unchanged by Touch")
}

func (s *FakeServerTestSuite) TestListPagination() {
	fs := NewFileSystem(WithClient(s.client))
	loc, err := fs.NewLocation("", "/paged/")
	s.Require().NoError(err)

	expected := make([]string, 0, 8)
	for i := range 8 {
		name := fmt.Sprintf("file%d.txt", i)
		f, err := loc.NewFile(name)
		s.Require().NoError(err)
		_, err = f.Write([]byte("x"))
		s.Require().NoError(err)
		s.Require().NoError(f.Close())
		expected = append(expected, name)
	}
	// A subfolder must be skipped by List.
	sub, err := loc.NewFile("sub/inner.txt")
	s.Require().NoError(err)
	_, err = sub.Write([]byte("x"))
	s.Require().NoError(err)
	s.Require().NoError(sub.Close())

	got, err := loc.List()
	s.Require().NoError(err)
	s.ElementsMatch(expected, got, "every file exactly once across pages")
	s.Positive(s.fake.calls("list_folder/continue"))
}

// racingClient runs afterMetadata between the metadata request and whatever the backend sends next.
type racingClient struct {
	Client
	afterMetadata func()
}

func (c racingClient) GetMetadata(arg *files.GetMetadataArg) (files.IsMetadata, error) {
	metadata, err := c.Client.GetMetadata(arg)
	c.afterMetadata()
	return metadata, err
}

func (s *FakeServerTestSuite) upload(path, content string) {
	arg := files.NewUploadArg(path)
	arg.Mode = &files.WriteMode{Tagged: dropbox.Tagged{Tag: files.WriteModeOverwrite}}
	_, err := s.client.Upload(arg, strings.NewReader(content))
	s.Require().NoError(err)
}

func (s *FakeServerTestSuite) requireExists(path string) {
	_, err := s.client.GetMetadata(files.NewGetMetadataArg(path))
	s.Require().NoError(err, "%s must still exist", path)
}

func (s *FakeServerTestSuite) TestDeleteNeverRemovesFolder() {
	fs := NewFileSystem(WithClient(s.client))
	loc, err := fs.NewLocation("", "/base/")
	s.Require().NoError(err)
	s.upload("/base/reports/a.txt", "a")
	s.upload("/base/plain.txt", "b")

	s.Run("DeleteFile", func() {
		s.Require().ErrorIs(loc.DeleteFile("reports"), errIsFolder)
		s.requireExists("/base/reports/a.txt")
	})

	s.Run("copying a file onto the folder", func() {
		src, err := loc.NewFile("plain.txt")
		s.Require().NoError(err)
		target, err := loc.NewFile("reports")
		s.Require().NoError(err)
		s.Require().ErrorIs(src.CopyToFile(target), errIsFolder)
		s.requireExists("/base/reports/a.txt")
	})

	s.Run("moving the folder to a location", func() {
		src, err := loc.NewFile("reports")
		s.Require().NoError(err)
		target, err := fs.NewLocation("", "/archive/")
		s.Require().NoError(err)

		_, err = src.MoveToLocation(target)
		s.Require().ErrorIs(err, errIsFolder)
		s.requireExists("/base/reports/a.txt")
		_, err = s.client.GetMetadata(files.NewGetMetadataArg("/archive/reports"))
		s.Require().Error(err, "nothing may be left at the destination")
	})

	s.Run("a missing file", func() {
		s.Require().ErrorIs(loc.DeleteFile("missing.txt"), iofs.ErrNotExist)
	})

	s.Run("a file is still deleted", func() {
		s.Require().NoError(loc.DeleteFile("plain.txt"))
		_, err := s.client.GetMetadata(files.NewGetMetadataArg("/base/plain.txt"))
		s.Require().Error(err)
	})
}

func (s *FakeServerTestSuite) TestDeleteRefusedWhenPathChanges() {
	tests := []struct {
		name     string
		change   func()
		survivor string
	}{
		{
			name:     "file is overwritten",
			change:   func() { s.upload("/base/a.txt", "new") },
			survivor: "/base/a.txt",
		},
		{
			name: "file is replaced by a folder",
			change: func() {
				_, err := s.client.DeleteV2(files.NewDeleteArg("/base/a.txt"))
				s.Require().NoError(err)
				s.upload("/base/a.txt/inner.txt", "new")
			},
			survivor: "/base/a.txt/inner.txt",
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			s.upload("/base/a.txt", "old")
			fs := NewFileSystem(WithClient(racingClient{Client: s.client, afterMetadata: tt.change}))
			f, err := fs.NewFile("", "/base/a.txt")
			s.Require().NoError(err)

			s.Require().Error(f.Delete())
			s.requireExists(tt.survivor)
		})
	}
}

func (s *FakeServerTestSuite) TestCopyKeepsFiles() {
	tests := []struct {
		name        string
		operation   func(fs *FileSystem) error
		expectError bool
	}{
		{
			name: "copy onto itself",
			operation: func(fs *FileSystem) error {
				return copyFile(fs, "/base/a.txt", "/base/a.txt")
			},
		},
		{
			name: "copy onto itself with different letter case",
			operation: func(fs *FileSystem) error {
				return copyFile(fs, "/base/a.txt", "/Base/A.txt")
			},
		},
		{
			name: "move to the location it is already in",
			operation: func(fs *FileSystem) error {
				src, err := fs.NewFile("", "/base/a.txt")
				if err != nil {
					return err
				}
				_, err = src.MoveToLocation(src.Location())
				return err
			},
		},
		{
			name: "move onto itself",
			operation: func(fs *FileSystem) error {
				src, err := fs.NewFile("", "/base/a.txt")
				if err != nil {
					return err
				}
				dst, err := fs.NewFile("", "/base/a.txt")
				if err != nil {
					return err
				}
				return src.MoveToFile(dst)
			},
		},
		{
			name: "copy a missing file onto an existing one",
			operation: func(fs *FileSystem) error {
				return copyFile(fs, "/base/missing.txt", "/base/a.txt")
			},
			expectError: true,
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			fake, client := newFakeClient(s.T())
			_, err := client.Upload(files.NewUploadArg("/base/a.txt"), strings.NewReader("content"))
			s.Require().NoError(err)

			err = tt.operation(NewFileSystem(WithClient(client)))
			if tt.expectError {
				s.Require().ErrorIs(err, iofs.ErrNotExist)
			} else {
				s.Require().NoError(err)
			}
			s.Zero(fake.calls("delete_v2"), "nothing may be deleted")

			_, body, err := client.Download(files.NewDownloadArg("/base/a.txt"))
			s.Require().NoError(err)
			defer func() { _ = body.Close() }()
			content, err := io.ReadAll(body)
			s.Require().NoError(err)
			s.Equal("content", string(content))
		})
	}
}

func copyFile(fs *FileSystem, from, to string) error {
	src, err := fs.NewFile("", from)
	if err != nil {
		return err
	}
	dst, err := fs.NewFile("", to)
	if err != nil {
		return err
	}
	return src.CopyToFile(dst)
}

func (s *FakeServerTestSuite) TestRelocationIntoItselfRefused() {
	up := files.NewUploadArg("/dir/a.txt")
	_, err := s.client.Upload(up, bytes.NewReader([]byte("a")))
	s.Require().NoError(err)

	_, err = s.client.MoveV2(files.NewRelocationArg("/dir", "/dir/sub"))
	s.Require().Error(err)
	s.Contains(err.Error(), "cant_move_folder_into_itself")
}

func (s *FakeServerTestSuite) TestNonASCIIArgHeaderRefused() {
	const route = "/content/2/files/upload"
	raw := "{\"path\":\"/caf\u00e9.txt\"}"
	escaped := `{"path":"/caf\u00e9.txt"}`

	s.Equal(http.StatusBadRequest, s.post(route, fakeToken, raw, "application/octet-stream", []byte("a")))
	s.Equal(http.StatusOK, s.post(route, fakeToken, escaped, "application/octet-stream", []byte("a")))
}

func (s *FakeServerTestSuite) TestSessionOffsetValidated() {
	start, err := s.client.UploadSessionStart(files.NewUploadSessionStartArg(), bytes.NewReader([]byte("abcd")))
	s.Require().NoError(err)

	err = s.client.UploadSessionAppendV2(
		files.NewUploadSessionAppendArg(files.NewUploadSessionCursor(start.SessionId, 99)),
		bytes.NewReader([]byte("ef")),
	)
	s.Require().Error(err)
	s.Contains(err.Error(), "incorrect_offset")
}

func (s *FakeServerTestSuite) TestChunkedRoundTrip() {
	fs := NewFileSystem(WithClient(s.client), WithMaxSimpleUploadSize(1024), WithChunkSize(256))

	payload := make([]byte, 10*1024+7)
	for i := range payload {
		payload[i] = byte(i % 251)
	}

	f, err := fs.NewFile("", "/big/payload.bin")
	s.Require().NoError(err)
	_, err = f.Write(payload)
	s.Require().NoError(err)
	s.Require().NoError(f.Close())

	s.Positive(s.fake.calls("upload_session/append_v2"), "multiple chunks should be appended")
	s.Equal(0, s.fake.calls("upload"))

	got, err := fs.NewFile("", "/big/payload.bin")
	s.Require().NoError(err)
	read, err := io.ReadAll(got)
	s.Require().NoError(err)
	s.Require().NoError(got.Close())
	s.Equal(payload, read)
}
