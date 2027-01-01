package samefile_test

import (
	"errors"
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

func (s *KeepTestSuite) create() {
	f := s.file()
	_, err := io.WriteString(f, "content")
	s.Require().NoError(err)
	s.Require().NoError(f.Close())
}

func (s *KeepTestSuite) TestKeepsFile() {
	s.create()
	s.Require().NoError(samefile.Keep(s.file(), s.file()))

	got, err := io.ReadAll(s.file())
	s.Require().NoError(err)
	s.Equal("content", string(got))
}

func (s *KeepTestSuite) TestCursorNotAtStart() {
	s.create()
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

// stagedFile commits a write on Close unless it is aborted, like the object store backends.
type stagedFile struct {
	vfs.File
	abortErr, closeErr error
}

func (f *stagedFile) AbortWrite(err error) { f.abortErr = err }

func (f *stagedFile) Close() error {
	if f.abortErr != nil {
		return f.abortErr
	}
	return errors.Join(f.closeErr, f.File.Close())
}

func (s *KeepTestSuite) TestDiscardsTargetWrite() {
	s.create()
	target := &stagedFile{File: s.file()}
	s.Require().NoError(samefile.Keep(s.file(), target))
	s.Require().Error(target.abortErr, "the write should be aborted")
}

func (s *KeepTestSuite) TestOneHandle() {
	s.create()
	f := &stagedFile{File: s.file()}
	s.Require().NoError(samefile.Keep(f, f))
	s.Require().NoError(f.abortErr, "the source's own write should not be aborted")
}

func (s *KeepTestSuite) TestCloseError() {
	s.create()
	errClose := errors.New("close failed")
	s.Require().ErrorIs(samefile.Keep(&stagedFile{File: s.file(), closeErr: errClose}, s.file()), errClose)
}

func (s *KeepTestSuite) TestKeepIfSame() {
	errMissing, errLookup, errClose := errors.New("missing"), errors.New("lookup failed"), errors.New("close failed")
	lookup := func(id int, err error) func() (int, error) {
		return func() (int, error) { return id, err }
	}
	tests := []struct {
		name           string
		sameServer     bool
		source, target func() (int, error)
		expected       bool
		expectedErr    error
	}{
		{name: "same server needs no lookup", sameServer: true, expected: true},
		{name: "one object", source: lookup(1, nil), target: lookup(1, nil), expected: true},
		{name: "two objects", source: lookup(1, nil), target: lookup(2, nil)},
		{name: "unavailable source", source: lookup(0, errMissing), target: lookup(0, nil)},
		{name: "unavailable target needs no source lookup", target: lookup(0, errMissing)},
		{name: "failed lookup", source: lookup(0, errLookup), target: lookup(0, nil), expectedErr: errLookup},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			s.create()
			source := &stagedFile{File: s.file()}
			if tt.expectedErr != nil {
				source.closeErr = errClose
			}
			kept, err := samefile.KeepIfSame(source, s.file(), samefile.Check[int]{
				SameServer:  func() bool { return tt.sameServer },
				Source:      tt.source,
				Target:      tt.target,
				Unavailable: func(err error) bool { return errors.Is(err, errMissing) },
			})
			s.Equal(tt.expected, kept)
			if tt.expectedErr == nil {
				s.Require().NoError(err)
				return
			}
			s.Require().ErrorIs(err, tt.expectedErr)
			s.Require().ErrorIs(err, errClose, "both handles should be closed and their errors kept")
		})
	}
}

func TestKeep(t *testing.T) {
	suite.Run(t, new(KeepTestSuite))
}
