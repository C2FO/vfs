package dropbox

import (
	"errors"
	"io"
	iofs "io/fs"

	"github.com/dropbox/dropbox-sdk-go-unofficial/v6/dropbox/files"

	"github.com/c2fo/vfs/v8"
)

var errUpload = errors.New("upload failed")

// failingUploads refuses every upload.
type failingUploads struct{ Client }

func (failingUploads) Upload(*files.UploadArg, io.Reader) (*files.FileMetadata, error) {
	return nil, errUpload
}

func (s *FakeServerTestSuite) file(client Client, p string) *File {
	f, err := NewFileSystem(WithClient(client), WithTempDir(s.T().TempDir())).NewFile("", p)
	s.Require().NoError(err)
	return f.(*File)
}

func (s *FakeServerTestSuite) sibling(f *File, p string) *File {
	target, err := f.location.fileSystem.NewFile("", p)
	s.Require().NoError(err)
	return target.(*File)
}

func (s *FakeServerTestSuite) requireContent(p, expected string) {
	_, body, err := s.client.Download(files.NewDownloadArg(p))
	s.Require().NoError(err)
	defer func() { _ = body.Close() }()
	got, err := io.ReadAll(body)
	s.Require().NoError(err)
	s.Equal(expected, string(got))
}

func (s *FakeServerTestSuite) TestOntoItself() {
	operations := map[string]func(source, target vfs.File) error{
		"copy": func(source, target vfs.File) error { return source.CopyToFile(target) },
		"move": func(source, target vfs.File) error { return source.MoveToFile(target) },
	}
	for name, operation := range operations {
		s.Run(name, func() {
			s.SetupTest()
			s.upload("/base/a.txt", "content")

			s.Run("different letter case", func() {
				source := s.file(s.client, "/base/a.txt")
				s.Require().NoError(operation(source, s.sibling(source, "/Base/A.txt")))
			})
			s.Run("unsaved write on the target is discarded", func() {
				source := s.file(s.client, "/base/a.txt")
				target := s.sibling(source, "/base/a.txt")
				_, err := target.Write([]byte("draft"))
				s.Require().NoError(err)
				s.Require().NoError(operation(source, target))
			})
			s.Run("two file systems on one account", func() {
				s.Require().NoError(operation(s.file(s.client, "/base/a.txt"), s.file(s.client, "/base/a.txt")))
			})
			s.Run("failed upload", func() {
				source := s.file(failingUploads{s.client}, "/base/a.txt")
				_, err := source.Write([]byte("new content"))
				s.Require().NoError(err)
				_, err = source.Seek(0, io.SeekStart)
				s.Require().NoError(err)
				s.Require().ErrorIs(operation(source, s.sibling(source, "/base/a.txt")), errUpload)
			})
			s.Run("missing file", func() {
				source := s.file(s.client, "/base/none.txt")
				s.Require().ErrorIs(operation(source, s.sibling(source, "/base/none.txt")), iofs.ErrNotExist)
			})
			s.Run("folder", func() {
				source := s.file(s.client, "/base")
				s.Require().ErrorIs(operation(source, s.sibling(source, "/base")), errIsFolder)
			})

			s.requireContent("/base/a.txt", "content")
			s.Zero(s.fake.calls("delete_v2"), "nothing may be deleted")
		})
	}
}

func (s *FakeServerTestSuite) TestMoveToSamePathOnAnotherAccount() {
	s.upload("/base/a.txt", "content")
	other, otherClient := newFakeClient(s.T())

	s.Run("failed upload keeps the source", func() {
		err := s.file(s.client, "/base/a.txt").MoveToFile(s.file(failingUploads{otherClient}, "/base/a.txt"))
		s.Require().ErrorIs(err, errUpload)
		s.requireContent("/base/a.txt", "content")
	})
	s.Run("missing target", func() {
		s.Require().NoError(s.file(s.client, "/base/a.txt").MoveToFile(s.file(otherClient, "/base/a.txt")))
		s.Equal(1, other.calls("upload"))
		exists, err := s.file(s.client, "/base/a.txt").Exists()
		s.Require().NoError(err)
		s.False(exists)
	})
}

// failingMetadata refuses every metadata request.
type failingMetadata struct{ Client }

func (failingMetadata) GetMetadata(*files.GetMetadataArg) (files.IsMetadata, error) {
	return nil, errUpload
}

func (s *FakeServerTestSuite) TestFailedLookupKeepsTheFile() {
	s.upload("/base/a.txt", "content")
	source := s.file(s.client, "/base/a.txt")
	target := s.file(failingMetadata{s.client}, "/base/a.txt")

	_, err := target.Write([]byte("draft"))
	s.Require().NoError(err)
	s.Require().ErrorIs(source.MoveToFile(target), errUpload)
	_, err = source.MoveToLocation(target.Location())
	s.Require().ErrorIs(err, errUpload)
	s.requireContent("/base/a.txt", "content")
}

// wrappedLocation hides the backend's own type, as a caller's decorator would.
type wrappedLocation struct{ vfs.Location }

func (s *FakeServerTestSuite) TestMoveToOwnLocation() {
	s.upload("/base/a.txt", "content")

	s.Run("wrapped location", func() {
		source := s.file(s.client, "/base/a.txt")
		_, err := source.MoveToLocation(wrappedLocation{source.Location()})
		s.Require().NoError(err)
	})
	s.Run("partly read, through another file system", func() {
		source := s.file(s.client, "/base/a.txt")
		_, err := io.ReadFull(source, make([]byte, 3))
		s.Require().NoError(err)
		_, err = source.MoveToLocation(s.file(s.client, "/base/a.txt").Location())
		s.Require().ErrorIs(err, vfs.ErrCopyToNotPossible)
		s.Require().NoError(source.Close())
	})

	s.requireContent("/base/a.txt", "content")
}

// TestUnsavedNewFileOntoItself moves a file that exists only in its handle until the move saves it.
func (s *FakeServerTestSuite) TestUnsavedNewFileOntoItself() {
	unsaved := func(client Client) *File {
		source := s.file(client, "/base/new.txt")
		_, err := source.Write([]byte("new"))
		s.Require().NoError(err)
		_, err = source.Seek(0, io.SeekStart)
		s.Require().NoError(err)
		return source
	}
	target := func() *File { return s.file(s.client, "/base/new.txt") }

	s.Require().ErrorIs(unsaved(failingUploads{s.client}).MoveToFile(target()), errUpload)
	s.Require().NoError(unsaved(s.client).MoveToFile(target()))
	s.requireContent("/base/new.txt", "new")
	_, err := unsaved(s.client).MoveToLocation(target().Location())
	s.Require().NoError(err)
	s.requireContent("/base/new.txt", "new")
}
