package os

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/suite"

	"github.com/c2fo/vfs/v8"
)

type sameFileTestSuite struct {
	suite.Suite
	dir string
}

func TestSameFile(t *testing.T) {
	suite.Run(t, new(sameFileTestSuite))
}

func (s *sameFileTestSuite) SetupTest() {
	s.dir = s.T().TempDir()
}

func (s *sameFileTestSuite) file() *File {
	f, err := (&FileSystem{}).NewFile("", filepath.Join(s.dir, "file.txt"))
	s.Require().NoError(err)
	return f.(*File)
}

func (s *sameFileTestSuite) write(f vfs.File, content string) {
	_, err := io.WriteString(f, content)
	s.Require().NoError(err)
}

func (s *sameFileTestSuite) requireContent(name string) {
	got, err := os.ReadFile(filepath.Join(s.dir, name)) //nolint:gosec // test path
	s.Require().NoError(err)
	s.Equal("content", string(got))
}

func (s *sameFileTestSuite) TestMoveOntoItselfAfterReading() {
	source := s.file()
	s.write(source, "content")
	s.Require().NoError(source.Close())
	_, err := io.ReadAll(source)
	s.Require().NoError(err)
	s.Require().ErrorIs(source.MoveToFile(s.file()), vfs.ErrCopyToNotPossible)

	_, err = io.ReadAll(source)
	s.Require().NoError(err)
	_, err = source.Seek(0, io.SeekStart)
	s.Require().NoError(err)
	s.Require().NoError(source.MoveToFile(s.file()))
	s.Nil(source.file, "the handle should be closed")
	s.requireContent("file.txt")
}

func (s *sameFileTestSuite) TestUncommittedTargetWriteIsDiscarded() {
	source, target := s.file(), s.file()
	s.write(source, "content")
	s.Require().NoError(source.Close())
	s.write(target, "draft")
	temp := target.tempFile.Name()

	s.Require().NoError(source.MoveToFile(target))
	s.Require().NoError(target.Close())
	s.requireContent("file.txt")
	s.NoFileExists(temp)
}

func (s *sameFileTestSuite) TestMissingFile() {
	s.Require().ErrorIs(s.file().MoveToFile(s.file()), fs.ErrNotExist)
}

func (s *sameFileTestSuite) TestMoveByCopy() {
	errRename := errors.New("rename failed")
	source, target := filepath.Join(s.dir, "source.txt"), filepath.Join(s.dir, "target.txt")
	s.Require().NoError(os.WriteFile(source, []byte("content"), 0o600))

	s.Run("one file keeps its content", func() {
		s.Require().ErrorIs(moveByCopy(source, source, errRename), errRename)
		s.requireContent("source.txt")
	})
	s.Run("another name for the file keeps its content", func() {
		link := filepath.Join(s.dir, "link.txt")
		s.Require().NoError(os.Link(source, link))
		s.Require().ErrorIs(moveByCopy(source, link, errRename), errRename)
		s.requireContent("source.txt")
	})
	s.Run("missing source", func() {
		s.Require().ErrorIs(moveByCopy(filepath.Join(s.dir, "none.txt"), target, errRename), fs.ErrNotExist)
	})
	s.Run("another file is moved", func() {
		s.Require().NoError(moveByCopy(source, target, errRename))
		s.requireContent("target.txt")
		s.NoFileExists(source)
	})
}
