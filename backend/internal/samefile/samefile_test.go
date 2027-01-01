package samefile_test

import (
	"io"
	"io/fs"
	"testing"

	"github.com/stretchr/testify/suite"

	"github.com/c2fo/vfs/v7"
	"github.com/c2fo/vfs/v7/backend/internal/samefile"
	"github.com/c2fo/vfs/v7/backend/mem"
)

type KeepTestSuite struct {
	suite.Suite
	fs *mem.FileSystem
}

func (s *KeepTestSuite) SetupTest() {
	s.fs = mem.NewFileSystem()
}

func (s *KeepTestSuite) file() vfs.File {
	f, err := s.fs.NewFile("", "/file.txt")
	s.Require().NoError(err)
	return f
}

func (s *KeepTestSuite) create(content string) {
	f := s.file()
	_, err := io.WriteString(f, content)
	s.Require().NoError(err)
	s.Require().NoError(f.Close())
}

func (s *KeepTestSuite) TestKeepsFile() {
	s.create("content")
	s.Require().NoError(samefile.Keep(s.file(), s.file()))

	got, err := io.ReadAll(s.file())
	s.Require().NoError(err)
	s.Equal("content", string(got))
}

func (s *KeepTestSuite) TestCursorNotAtStart() {
	s.create("content")
	f := s.file()
	_, err := f.Seek(3, io.SeekStart)
	s.Require().NoError(err)
	s.Require().ErrorIs(samefile.Keep(f, s.file()), vfs.ErrCopyToNotPossible)

	pos, err := f.Seek(0, io.SeekCurrent)
	s.Require().NoError(err)
	s.Zero(pos, "the handle should be closed even when the cursor check fails")
}

func (s *KeepTestSuite) TestMissingFile() {
	s.Require().ErrorIs(samefile.Keep(s.file(), s.file()), fs.ErrNotExist)
}

func TestKeep(t *testing.T) {
	suite.Run(t, new(KeepTestSuite))
}
