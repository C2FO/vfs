package samefile_test

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"testing"

	"github.com/stretchr/testify/suite"

	"github.com/c2fo/vfs/v7"
	"github.com/c2fo/vfs/v7/backend/internal/samefile"
	"github.com/c2fo/vfs/v7/backend/mem"
	"github.com/c2fo/vfs/v7/options"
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
	abortErr, closeErr, cleanupErr error
}

func (f *stagedFile) AbortWrite(err error) { f.abortErr = err }

func (f *stagedFile) Close() error {
	if f.abortErr != nil {
		return fmt.Errorf("close error: %w", errors.Join(f.abortErr, f.cleanupErr))
	}
	return errors.Join(f.closeErr, f.File.Close())
}

func (s *KeepTestSuite) TestDiscardsTargetWrite() {
	s.create()
	target := &stagedFile{File: s.file()}
	s.Require().NoError(samefile.Keep(s.file(), target))
	s.Require().Error(target.abortErr, "the write should be aborted")
}

func (s *KeepTestSuite) TestDiscardKeepsCleanupError() {
	s.create()
	errCleanup := errors.New("cleanup failed")
	err := samefile.Keep(s.file(), &stagedFile{File: s.file(), cleanupErr: errCleanup})
	s.Require().ErrorIs(err, errCleanup)
	s.NotContains(err.Error(), "discarded")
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

// trackedFile records what Move does to the source.
type trackedFile struct {
	stagedFile
	copied, deleted bool
}

func (f *trackedFile) CopyToFile(vfs.File) error {
	f.copied = true
	return nil
}

func (f *trackedFile) Delete(...options.DeleteOption) error {
	f.deleted = true
	return nil
}

func (s *KeepTestSuite) TestMove() {
	errMissing, errLookup := errors.New("missing"), errors.New("lookup failed")
	// lookup returns each id in turn, then repeats the last one. A negative id is a missing object and 0 a failed lookup.
	lookup := func(ids ...int) func() (int, error) {
		return func() (int, error) {
			s.Require().NotEmpty(ids, "no lookup should be needed")
			id := ids[0]
			if len(ids) > 1 {
				ids = ids[1:]
			}
			switch {
			case id < 0:
				return 0, errMissing
			case id == 0:
				return 0, errLookup
			}
			return id, nil
		}
	}
	tests := []struct {
		name            string
		server          samefile.Server
		source, target  func() (int, error)
		copied, deleted bool
		expectedErr     string
	}{
		{name: "same server", server: samefile.Same, source: lookup(), target: lookup()},
		{name: "different servers", server: samefile.Different, source: lookup(), target: lookup(), copied: true, deleted: true},
		{name: "one object", source: lookup(1), target: lookup(1)},
		{name: "two objects", source: lookup(1), target: lookup(2), copied: true, deleted: true},
		{name: "missing source", source: lookup(-1), target: lookup(), copied: true, deleted: true},
		{name: "unavailable target", source: lookup(1), target: lookup(-1), copied: true, deleted: true},
		{name: "unavailable target that is the source", source: lookup(1, 2), target: lookup(-1), copied: true},
		{name: "failed lookup after copying", source: lookup(1, 0), target: lookup(2), copied: true, expectedErr: "lookup failed"},
		{name: "failed source lookup", source: lookup(0), target: lookup(), expectedErr: "lookup failed"},
		{name: "failed target lookup", source: lookup(1), target: lookup(0), expectedErr: "lookup failed"},
		{name: "equal but not identifying", source: lookup(99), target: lookup(99), expectedErr: "cannot tell"},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			s.create()
			source := &trackedFile{stagedFile: stagedFile{File: s.file()}}
			target := &stagedFile{File: s.file()}
			done, err := samefile.Move(source, target, &samefile.Check[int]{
				Server:      func() samefile.Server { return tt.server },
				Source:      tt.source,
				Target:      tt.target,
				Unavailable: func(err error) bool { return errors.Is(err, errMissing) },
				Identifies:  func(id int) bool { return id != 99 },
			})
			s.Equal(tt.copied, source.copied, "copied")
			s.Equal(tt.deleted, source.deleted, "deleted")
			if !tt.copied {
				s.Require().Error(target.abortErr, "the target's own write should be discarded")
			}
			if tt.expectedErr != "" {
				s.Require().ErrorContains(err, tt.expectedErr)
				s.Equal(tt.copied, done)
				return
			}
			s.Require().NoError(err)
			s.True(done)
		})
	}

	s.Run("source that can't be committed", func() {
		errClose := errors.New("close failed")
		source := &trackedFile{stagedFile: stagedFile{File: s.file(), closeErr: errClose}}
		_, err := samefile.Move(source, s.file(), &samefile.Check[int]{Server: func() samefile.Server { return samefile.Unknown }})
		s.Require().ErrorIs(err, errClose)
		s.False(source.copied)
	})
	s.Run("cursor not at start", func() {
		s.create()
		source := &trackedFile{stagedFile: stagedFile{File: s.file()}}
		_, err := source.Seek(3, io.SeekStart)
		s.Require().NoError(err)
		_, err = samefile.Move(source, s.file(), &samefile.Check[int]{Server: func() samefile.Server { return samefile.Unknown }})
		s.Require().ErrorIs(err, vfs.ErrCopyToNotPossible)
		s.False(source.copied)
	})
	s.Run("other names", func() {
		source := &trackedFile{stagedFile: stagedFile{File: s.file()}}
		done, err := samefile.Move[int](source, s.file(), nil)
		s.Require().NoError(err)
		s.True(done && source.copied && source.deleted)
	})
}

func (s *KeepTestSuite) TestSameClient() {
	a, b := new(int), new(int)
	s.True(samefile.SameClient(a, a))
	s.False(samefile.SameClient(a, b))
	s.False(samefile.SameClient(nil, nil))
	s.False(samefile.SameClient([]int{1}, []int{1}), "a client that can't be compared")
}

func TestKeep(t *testing.T) {
	suite.Run(t, new(KeepTestSuite))
}
