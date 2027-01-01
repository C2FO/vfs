package gdrive

import (
	"io"
	iofs "io/fs"
	"time"

	"github.com/stretchr/testify/mock"

	"github.com/c2fo/vfs/v7"

	"github.com/c2fo/vfs/contrib/backend/gdrive/mocks"
	"github.com/c2fo/vfs/contrib/backend/gdrive/types"
)

func (s *FileFakeDriveTestSuite) requireContent(fs *FileSystem, p, expected string) {
	f := s.file(fs, p)
	got, err := io.ReadAll(f)
	s.Require().NoError(err)
	s.Require().NoError(f.Close())
	s.Equal(expected, string(got))
}

func (s *FileFakeDriveTestSuite) TestMoveOntoItself() {
	fs := newTestFS(s.T(), s.drive)
	s.write(s.file(fs, "/dir/f.txt"), "content")

	tests := map[string]func(source vfs.File) error{
		"after reading": func(source vfs.File) error {
			_, err := io.ReadAll(source)
			s.Require().NoError(err)
			_, err = source.Seek(0, io.SeekStart)
			s.Require().NoError(err)
			return source.MoveToFile(s.file(fs, "/dir/f.txt"))
		},
		"unsaved write on the target is discarded": func(source vfs.File) error {
			target := s.file(fs, "/dir/f.txt")
			_, err := target.Write([]byte("draft"))
			s.Require().NoError(err)
			return source.MoveToFile(target)
		},
		"through another file system": func(source vfs.File) error {
			return source.MoveToFile(s.file(newTestFS(s.T(), s.drive), "/dir/f.txt"))
		},
		"to its own location": func(source vfs.File) error {
			_, err := source.MoveToLocation(source.Location())
			return err
		},
		"one handle": func(source vfs.File) error { return source.MoveToFile(source) },
	}
	for name, move := range tests {
		s.Run(name, func() {
			s.Require().NoError(move(s.file(fs, "/dir/f.txt")))
			s.requireContent(fs, "/dir/f.txt", "content")
			s.Equal(1, s.drive.liveFiles())
		})
	}

	s.Run("missing file", func() {
		err := s.file(fs, "/dir/none.txt").MoveToFile(s.file(fs, "/dir/none.txt"))
		s.Require().ErrorIs(err, ErrNotFound)
		s.Require().ErrorIs(err, iofs.ErrNotExist)
	})
	s.Run("folder", func() {
		s.Require().ErrorIs(s.file(fs, "/dir").MoveToFile(s.file(fs, "/dir")), ErrNotFound)
		s.requireContent(fs, "/dir/f.txt", "content")
	})
}

func (s *FileTestSuite) TestMoveToSamePathOnAnotherAccount() {
	now := time.Now()
	otherClient := mocks.NewClient(s.T())
	target, err := NewFileSystem(WithClient(otherClient), WithTempDir(s.tempDir)).NewFile("", "/a")
	s.Require().NoError(err)
	s.client.EXPECT().GetItem(mock.Anything, "a").Return(&types.Item{ID: "1", ModTime: now}, nil)

	s.Run("failed lookup discards the target's write", func() {
		_, err := target.Write([]byte("draft"))
		s.Require().NoError(err)
		otherClient.EXPECT().GetItem(mock.Anything, "a").Return(nil, errBoom).Once()
		s.Require().ErrorIs(s.newFile("/a").MoveToFile(target), errBoom)
	})
	s.Run("another file", func() {
		otherClient.EXPECT().GetItem(mock.Anything, "a").Return(&types.Item{ID: "2", ModTime: now}, nil).Once()
		s.client.EXPECT().Download(mock.Anything, "a").Return(download("data"), nil).Once()
		otherClient.EXPECT().Upload(mock.Anything, "a", mock.Anything).Return(&types.Item{}, nil).Once()
		s.client.EXPECT().Delete(mock.Anything, "a").Return(nil).Once()
		s.Require().NoError(s.newFile("/a").MoveToFile(target))
	})
}

func (s *FileFakeDriveTestSuite) TestUnsavedNewFileOntoItself() {
	source := s.file(newTestFS(s.T(), s.drive), "/dir/new.txt")
	_, err := source.Write([]byte("new"))
	s.Require().NoError(err)
	_, err = source.Seek(0, io.SeekStart)
	s.Require().NoError(err)
	s.Require().NoError(source.MoveToFile(s.file(newTestFS(s.T(), s.drive), "/dir/new.txt")))

	got, err := io.ReadAll(s.file(newTestFS(s.T(), s.drive), "/dir/new.txt"))
	s.Require().NoError(err)
	s.Equal("new", string(got))
}
