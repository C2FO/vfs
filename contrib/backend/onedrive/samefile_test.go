package onedrive

import (
	"errors"
	"io"
	iofs "io/fs"
	"testing"
	"time"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/suite"

	"github.com/c2fo/vfs/v7"

	"github.com/c2fo/vfs/contrib/backend/onedrive/mocks"
)

// SameFileTestSuite moves files onto themselves against the in-process fake Graph, which refuses native moves, so any
// attempt to move, copy or delete changes the result.
type SameFileTestSuite struct {
	suite.Suite
	graph *fakeGraph
	fs    *FileSystem
}

func TestSameFileTestSuite(t *testing.T) {
	suite.Run(t, new(SameFileTestSuite))
}

func (s *SameFileTestSuite) SetupTest() {
	s.graph = newFakeGraph(s.T())
	s.graph.put("dir/f.txt", []byte("content"))
	s.fs = newFakeGraphFS(s.T(), s.graph)
}

func (s *SameFileTestSuite) file(fs *FileSystem, p string) vfs.File {
	f, err := fs.NewFile("", p)
	s.Require().NoError(err)
	return f
}

func (s *SameFileTestSuite) requireKept() {
	f := s.file(s.fs, "/dir/f.txt")
	got, err := io.ReadAll(f)
	s.Require().NoError(err)
	s.Require().NoError(f.Close())
	s.Equal("content", string(got))
}

func (s *SameFileTestSuite) TestMoveOntoItself() {
	tests := map[string]func(source vfs.File) error{
		"after reading": func(source vfs.File) error {
			_, err := io.ReadAll(source)
			s.Require().NoError(err)
			_, err = source.Seek(0, io.SeekStart)
			s.Require().NoError(err)
			return source.MoveToFile(s.file(s.fs, "/dir/f.txt"))
		},
		"unsaved write on the target is discarded": func(source vfs.File) error {
			target := s.file(s.fs, "/dir/f.txt")
			_, err := target.Write([]byte("draft"))
			s.Require().NoError(err)
			return source.MoveToFile(target)
		},
		"through another file system": func(source vfs.File) error {
			return source.MoveToFile(s.file(newFakeGraphFS(s.T(), s.graph), "/dir/f.txt"))
		},
		"to its own location": func(source vfs.File) error {
			_, err := source.MoveToLocation(source.Location())
			return err
		},
		"one handle": func(source vfs.File) error { return source.MoveToFile(source) },
	}
	for name, move := range tests {
		s.Run(name, func() {
			s.Require().NoError(move(s.file(s.fs, "/dir/f.txt")))
			s.requireKept()
		})
	}

	s.Run("missing file", func() {
		err := s.file(s.fs, "/dir/none.txt").MoveToFile(s.file(s.fs, "/dir/none.txt"))
		s.Require().ErrorIs(err, ErrNotFound)
		s.Require().ErrorIs(err, iofs.ErrNotExist)
	})
	s.Run("folder", func() {
		s.Require().ErrorIs(s.file(s.fs, "/dir").MoveToFile(s.file(s.fs, "/dir")), ErrNotFound)
		s.requireKept()
	})
}

// TestMoveChangesLetterCase relies on the mock failing the test if the move falls back to copying and deleting.
func (s *FileTestSuite) TestMoveChangesLetterCase() {
	s.Run("renames", func() {
		s.client.EXPECT().Move(mock.Anything, "dir/file.txt", "dir", "FILE.txt").Return(&DriveItem{}, nil).Once()
		s.Require().NoError(s.file.MoveToFile(s.newFile("/dir/FILE.txt")))
	})
	s.Run("keeps the file when refused", func() {
		conflict := &apiError{StatusCode: 409, Code: "nameAlreadyExists"}
		s.client.EXPECT().Move(mock.Anything, "dir/file.txt", "dir", "FILE.txt").Return(nil, conflict).Once()
		s.Require().ErrorIs(s.file.MoveToFile(s.newFile("/dir/FILE.txt")), errNameConflict)
	})
}

func (s *FileTestSuite) TestMoveToSamePathOnAnotherDrive() {
	now := time.Now()
	errLookup := errors.New("lookup failed")
	otherClient := mocks.NewClient(s.T())
	target, err := NewFileSystem(WithClient(otherClient), WithTempDir(s.tempDir)).NewFile("", "/dir/file.txt")
	s.Require().NoError(err)
	s.client.EXPECT().GetItem(mock.Anything, "dir/file.txt").Return(&DriveItem{ID: "1", LastModified: now}, nil)

	s.Run("failed lookup discards the target's write", func() {
		_, err := target.Write([]byte("draft"))
		s.Require().NoError(err)
		otherClient.EXPECT().GetItem(mock.Anything, "dir/file.txt").Return(nil, errLookup).Once()
		s.Require().ErrorIs(s.file.MoveToFile(target), errLookup)
	})
	s.Run("another file", func() {
		otherClient.EXPECT().GetItem(mock.Anything, "dir/file.txt").Return(&DriveItem{ID: "2", LastModified: now}, nil).Once()
		s.expectDownload("payload")
		otherClient.EXPECT().Upload(mock.Anything, "dir/file.txt", withContent("payload")).Return(&DriveItem{}, nil).Once()
		s.client.EXPECT().Delete(mock.Anything, "dir/file.txt").Return(nil).Once()
		s.Require().NoError(s.file.MoveToFile(target))
	})
}

func (s *SameFileTestSuite) TestUnsavedNewFileOntoItself() {
	source := s.file(s.fs, "/dir/new.txt")
	_, err := source.Write([]byte("new"))
	s.Require().NoError(err)
	_, err = source.Seek(0, io.SeekStart)
	s.Require().NoError(err)
	s.Require().NoError(source.MoveToFile(s.file(newFakeGraphFS(s.T(), s.graph), "/dir/new.txt")))

	saved := s.file(s.fs, "/dir/new.txt")
	got, err := io.ReadAll(saved)
	s.Require().NoError(err)
	s.Require().NoError(saved.Close())
	s.Equal("new", string(got))
}

func (s *FileTestSuite) TestMoveChangesLetterCaseAcrossFileSystems() {
	item := &DriveItem{ID: "1", LastModified: time.Now()}
	otherClient := mocks.NewClient(s.T())
	target, err := NewFileSystem(WithClient(otherClient), WithTempDir(s.tempDir)).NewFile("", "/dir/FILE.txt")
	s.Require().NoError(err)
	s.client.EXPECT().GetItem(mock.Anything, "dir/file.txt").Return(item, nil)
	otherClient.EXPECT().GetItem(mock.Anything, "dir/FILE.txt").Return(item, nil)
	s.client.EXPECT().Move(mock.Anything, "dir/file.txt", "dir", "FILE.txt").Return(item, nil).Once()
	s.Require().NoError(s.file.MoveToFile(target))
}
