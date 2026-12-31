package mem

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/suite"

	"github.com/c2fo/vfs/v8"
	"github.com/c2fo/vfs/v8/backend"
	_os "github.com/c2fo/vfs/v8/backend/os"
)

/**********************************
 ************TESTS*****************
 **********************************/

type memFileTest struct {
	suite.Suite
	testFile   *File
	fileSystem *FileSystem
}

func (s *memFileTest) SetupTest() {
	memfs := NewFileSystem()
	file, nerr := memfs.NewFile("C", "/test_files/test.txt")
	s.Require().NoError(nerr, "unexpected error creating file")

	// initializing our test file. casting it, and bringing it into existence by calling Touch() on it
	s.testFile = file.(*File)
	s.fileSystem = memfs
	s.Require().NoError(s.testFile.Touch(), "unexpected error touching file")
}

func (s *memFileTest) TearDownTest() {
	err := s.testFile.Close()
	s.Require().NoError(err, "close error not expected")
	_ = s.testFile.Delete()
}

// TestZBR ensures that we can always read zero bytes
func (s *memFileTest) TestZBR() {
	byteSlice := make([]byte, 0)
	_, err := s.testFile.Read(byteSlice)
	s.Require().ErrorIs(err, io.EOF, "read of 0 bytes failed")
}

// TestRARO ensures that read after read w/file still open (and without a seek) will incur an error
func (s *memFileTest) TestRARO() {
	sliceToWrite := "hello world!"
	byteSlice := make([]byte, len(sliceToWrite))
	byteSlice2 := make([]byte, len(sliceToWrite))

	_, err := s.testFile.Write([]byte(sliceToWrite)) // writing our bytes to the buffer so we have something to read
	s.Require().NoError(err, "unexpected write error")
	s.Require().NoError(s.testFile.Close(), "unexpected error closing file") // close the file so the buffer is stored into "contents"

	_, err = s.testFile.Read(byteSlice) // initial read
	s.Require().NoError(err, "unexpected read error")
	_, err = s.testFile.Read(byteSlice2)
	// an error should occur here since the first read
	// moved the cursor all the way through and we did
	// not close the file before reading again
	s.Require().Error(err, "read was expected to fail")
}

// TestRARC tests a read after read w/file closed between reads to see ensure an error occurs
func (s *memFileTest) TestRARC() {
	sliceToWrite := "hello world!"
	byteSlice := make([]byte, len(sliceToWrite))
	byteSlice2 := make([]byte, len(sliceToWrite))

	_, err := s.testFile.Write([]byte(sliceToWrite)) // Writing our bytes to the buffer so we have something to read.
	s.Require().NoError(err, "unexpected write error")
	s.Require().NoError(s.testFile.Close(), "unexpected error closing file") // Close the file so the buffer is stored into "contents"

	// This is the initial read.
	_, err = s.testFile.Read(byteSlice)
	s.Require().NoError(err, "unexpected read error")
	s.Require().NoError(s.testFile.Close(), "unexpected error closing file")
	_, err = s.testFile.Read(byteSlice2)
	s.Require().NoError(err, "unexpected read error")

	// No error should occur here since the first read
	// moved the cursor all the way through but we closed
	// the file before reading again, so it should reset it.
	s.Require().NoError(err, "read after read failed!")
	s.Equal(byteSlice, byteSlice2)
}

// TestNewFileSameName creates two files with the same name and ensures
// that the second creation returns a reference to the first
func (s *memFileTest) TestNewFileSameName() {
	sharedPath := "/path/to/file.txt"
	firstFile, err := s.fileSystem.NewFile("", sharedPath)
	s.Require().NoError(err, "unexpected error creating a file")
	expectedText := "hey y'all!"
	_, err = firstFile.Write([]byte(expectedText))
	s.Require().NoError(err, "unexpected error writing to file")
	secondFile, err := s.fileSystem.NewFile("", sharedPath)
	s.Require().NoError(err, "unexpected error creating a file")
	expectedSlice := make([]byte, len(expectedText))
	// since secondFile references firstFile, reading will throw an error as we never closed or seeked firstFile
	_, err = secondFile.Read(expectedSlice)
	s.Require().Error(err, "expected read error since firstFile was never closed")
	// after this call, we can expect to be able to read from secondFile since its reference, firstFile, was closed
	s.Require().NoError(firstFile.Close(), "unexpected error closing file")
	_, err = secondFile.Read(expectedSlice)
	s.Require().NoError(err, "unexpected read error")
	s.Equal(expectedText, string(expectedSlice))
}

// TestDelete deletes the receiver file, then creates another file and deletes it.
// Succeeds only on both successful deletions
func (s *memFileTest) TestDelete() {
	newFile, err := s.fileSystem.NewFile("", "/home/bar.txt")
	s.Require().NoError(err, "unexpected creation error")
	s.Require().NoError(newFile.Touch(), "unexpected error touching file")
	otherFile, err := s.fileSystem.NewFile("", "/foo.txt")
	s.Require().NoError(err, "unexpected creation error")
	s.Require().NoError(otherFile.Touch(), "unexpected error touching file")
	existence, err := otherFile.Exists()
	s.True(existence)
	s.Require().NoError(err, "unexpected existence error")

	// deleting otherFile and ensuring it no longer exists
	s.Require().NoError(otherFile.Delete(), "Delete unexpectedly failed")
	existence1, err := otherFile.Exists()
	s.False(existence1)
	s.Require().NoError(err, "unexpected existence error")
}

// TestExists1 uses "Exists()" to check for existence of our receiver's file then creates a file and does the same thing.
func (s *memFileTest) TestExists1() {
	doesExist, err := s.testFile.Exists()
	s.Require().NoError(err, "unexpected existence error")
	s.True(doesExist) // double check that the error message was right

	otherFile, err := s.fileSystem.NewFile("", "/foo.txt")
	s.Require().NoError(err, "unexpected error creating file")
	s.Require().NoError(otherFile.Touch(), "unexpected error touching file")
	doesExist1, err := otherFile.Exists()
	s.Require().NoError(err, "unexpected existence error")
	s.True(doesExist1)
}

// TestExists2 ensures that "Exists()" detects a non-existent file
func (s *memFileTest) TestExists2() {
	otherFile, err := s.fileSystem.NewFile("", "/test_file/foo.txt")
	s.Require().NoError(err, "unexpected error creating file")
	s.Require().NoError(otherFile.Touch(), "unexpected error touching file")
	// deleting otherFile and asserting non-existence
	s.Require().NoError(otherFile.Delete(), "delete unexpectedly failed")
	existence, err := otherFile.Exists()
	s.Require().NoError(err, "unexpected existence error")
	s.False(existence)
}

// TestNewFile creates a file and then checks that it exists in our system at the path expected
func (s *memFileTest) TestNewFile() {
	file, err := s.fileSystem.NewFile("", "/test_file/foo.txt")
	s.Require().NoError(err, "unexpected error creating file")
	s.Require().NoError(file.Touch(), "unexpected error touching file")
	filePath := file.Path()
	returnedFile, err := s.fileSystem.NewFile(
		file.Location().Authority().String(), filePath) // checking our system map for a match to the given fileName
	s.Require().NoError(err, "unexpected error retrieving file")
	s.Equal("foo.txt", returnedFile.Name()) // casting the object to a file so we can call "Name()"
}

// TestSeek2 tests to ensure that we can seek to any part of the file, if it exists
func (s *memFileTest) TestSeek2() {
	newFile, err := s.fileSystem.NewFile("", "/home/test_files/subdir/seekTest.txt")
	s.Require().NoError(err, "unexpected error creating a new file")
	initText := "Hello world!"

	_, err = newFile.Write([]byte(initText))
	s.Require().NoError(err, "unexpected write error")

	// without closing, the cursor should be at the end of the file.
	// calling Seek with a whence of '1' and asking to move cursor forward should now succeed (seeking beyond EOF is allowed)
	_, err = newFile.Seek(1, 1)
	s.Require().NoError(err, "seeking beyond EOF should be allowed")
	// trying to read should return EOF since we're beyond the data
	_, err = newFile.Read(make([]byte, 1))
	s.Require().ErrorIs(err, io.EOF, "expected EOF when reading beyond data")
	s.Require().NoError(newFile.Close(), "unexpected close error")

	_, err = newFile.Seek(0, 0)
	s.Require().NoError(err, "unexpected seek error")
	testByte := make([]byte, 1)

	num, err := newFile.Read(testByte)
	s.Require().NoError(err, "unexpected read error")
	s.Equal("H", string(testByte))
	s.Equal(1, num)

	_, err = newFile.Seek(-2, 1)
	s.Require().Error(err, "seek error expected for seeking into negative bounds")

	_, err = newFile.Seek(1, 1)
	s.Require().NoError(err, "unexpected seek error")

	// test for seek with whence of '2'
	pos, err := newFile.Seek(-2, 2)
	s.Require().NoError(err, "unexpected seek error")
	s.Equal(int64(len(initText)-2), pos)

	// test for invalid whence
	_, err = newFile.Seek(0, 3)
	s.Require().ErrorIs(err, vfs.ErrSeekInvalidWhence, "expected Seek error")

	// test for seeking on non-existent file
	f, err := s.fileSystem.NewFile("", "/some/non-existent/file.txt")
	s.Require().NoError(err, "unexpected error creating a new file")
	_, err = f.Seek(0, 0)
	s.Require().ErrorIs(err, fs.ErrNotExist, "expected Seek error")
}

// TestNameToURI creates a file then pulls it out of the fsMap using its name and ensures its file and location URIs are correct
func (s *memFileTest) TestNameToURI() {
	name := "/test_files/examples/foo.txt"
	file, err := s.fileSystem.NewFile("C", name)
	s.Require().NoError(err, "unexpected error creating file")
	s.Require().NoError(file.Touch(), "unexpected error touching file")
	// fsMap returns an "fsObject" so to get a file we need to cast its member interface to a file
	returnedFile, err := s.fileSystem.NewFile("C", "/test_files/examples/foo.txt")
	s.Require().NoError(err, "unexpected error retrieving file")

	s.Require().NoError(returnedFile.Touch(), "unexpected error touching file")
	// checking existence in the fsMap using "retFile's" path
	existence, err := returnedFile.Exists()
	s.Require().NoError(err, "unexpected existence error")
	s.True(existence)
	s.Equal("mem://C/test_files/examples/", returnedFile.Location().URI())
	s.Equal("mem://C/test_files/examples/foo.txt", returnedFile.URI())
}

// TestOpenFile ensures that reading after a write without seeking or closing a file throws an error
func (s *memFileTest) TestOpenFile() {
	expectedText := "hello world"

	_, err := s.testFile.Write([]byte(expectedText))
	data := make([]byte, len(expectedText))
	s.Require().NoError(err, "write error not expected")

	_, err = s.testFile.Read(data)
	s.Require().Error(err, "read error expected")
	s.NotEqual(expectedText, string(data))
}

// TestSeek writes to a file and seeks to the beginning of it to read what it wrote
func (s *memFileTest) TestSeek() {
	expectedText := "new file"
	data := make([]byte, len(expectedText))
	file, err := s.fileSystem.NewFile("", "/test_files/new.txt")
	s.Require().NoError(err, "unexpected error creating a file")
	_, err = file.Write([]byte(expectedText))
	s.Require().NoError(err, "write error not expected")

	_, err = file.Seek(0, 0)
	s.Require().NoError(err, "seek error not expected")
	s.Require().NoError(file.Close(), "unexpected close error")
	_, err = file.Read(data)
	s.Require().NoError(err, "read error not expected")
	s.Require().NoError(file.Close(), "close error not expected")

	s.Equal(expectedText, string(data))

	found, err := file.Exists()
	s.Require().NoError(err, "exists error not expected")
	s.True(found)

	s.Require().NoError(file.Delete(), "file was not deleted properly")

	found2, err := file.Exists()
	s.Require().NoError(err, "exists error not expected")
	s.False(found2)
}

// TestCopyToLocation copies a file to a location that has
// been passed in. Succeeds on existence of original file and its
// contents in new location
func (s *memFileTest) TestCopyToLocation() {
	newFile, err := s.fileSystem.NewFile("", "/home/foo.txt")
	s.Require().NoError(err, "unexpected error creating file")
	expectedText := "hello world!"
	_, err = s.testFile.Write([]byte(expectedText))
	s.Require().NoError(err, "unexpected write error")

	s.Require().NoError(s.testFile.Close(), "unexpected close error")

	readSlice1 := make([]byte, len(expectedText))
	readSlice2 := make([]byte, len(expectedText))

	copiedFile, cerr := s.testFile.CopyToLocation(newFile.Location())
	s.Require().NoError(cerr, "CopyToLocation unexpectedly failed")

	s.Require().NoError(copiedFile.Touch(), "unexpected error touching file")
	s.NotNil(copiedFile)
	// making sure the path was correctly updated
	s.Equal("/home/test.txt", copiedFile.Path())

	_, err = copiedFile.Read(readSlice1)
	s.Require().NoError(err, "unexpected read error")

	_, err = s.testFile.Read(readSlice2)
	s.Require().NoError(err, "unexpected read error")
	s.Equal(readSlice2, readSlice1)
}

// TestCopyToLocationOW copies a file to a location that has
// a file with the same name. Succeeds only on overwrite of file
// in specified location
func (s *memFileTest) TestCopyToLocationOW() {
	newFile, err := s.fileSystem.NewFile("C", "/home/test.txt")
	s.Require().NoError(err, "unexpected error creating a file")
	s.Require().NoError(newFile.Touch(), "unexpected error touching file")
	originalText := "goodbye world!"
	_, err = newFile.Write([]byte(originalText))
	s.Require().NoError(err, "unexpected write error")
	s.Require().NoError(newFile.Close(), "unexpected Close error")

	expectedText := "hello world!"
	_, err = s.testFile.Write([]byte(expectedText))
	s.Require().NoError(err, "unexpected write error")
	s.Require().NoError(s.testFile.Close(), "unexpected Close error")

	readSlice := make([]byte, len(expectedText))
	copiedFile, err := s.testFile.CopyToLocation(newFile.Location())
	s.Require().NoError(err, "CopyToLocation unexpectedly failed")
	s.NotNil(copiedFile)
	s.Require().NoError(copiedFile.Close(), "unexpected close error")

	s.Equal("/home/test.txt", copiedFile.Path())
	_, err = copiedFile.Read(readSlice)
	s.Require().NoError(err, "unexpected read error")
	s.Equal("hello world!", string(readSlice))
}

// TestCopyToNilFile ensures that an error is thrown for trying to copy to a nil file
func (s *memFileTest) TestCopyToNilFile() {
	newFile, err := s.fileSystem.NewFile("", "nilFile.txt")
	s.Require().Error(err, "expected error creating file (bad path)")
	err = s.testFile.CopyToFile(newFile)
	s.Require().Error(err, "expected error for copying to nil file")
}

// TestCopyToLocationOS copies a file from the in-memory FileSystem over
// to a location on the  OS FileSystem and checks for success
func (s *memFileTest) TestCopyToLocationOS() {
	expectedText := "hello world!"
	_, err := s.testFile.Write([]byte(expectedText))
	s.Require().NoError(err, "unexpected write error")
	s.Require().NoError(s.testFile.Close(), "unexpected error closing file")

	var osFile vfs.File
	dir := s.T().TempDir()
	osFileName := filepath.Join(dir, "osFile.txt")

	osFile, err = backend.Backend(_os.Scheme).NewFile("", osFileName)
	s.Require().NoError(err, "unexpected error creating osFile")
	_, err = osFile.Write(make([]byte, 0))
	s.Require().NoError(err, "unexpected error writing zero bytes to osFile")
	s.Require().NoError(osFile.Close())

	exists, err := osFile.Exists()
	s.Require().NoError(err, "unexpected existence error")
	s.True(exists)

	readSlice := make([]byte, len(expectedText))
	readSlice2 := make([]byte, len(expectedText))

	copiedFile, err := s.testFile.CopyToLocation(osFile.Location())
	s.Require().NoError(err, "CopyToLocation unexpectedly failed")
	s.Require().NoError(copiedFile.Close(), "unexpected Close error")

	s.NotNil(copiedFile)
	s.Equal("/test_files/test.txt", s.testFile.Path())                          // testFile's path should be unchanged
	s.Equal(path.Join(osFile.Location().Path(), "test.txt"), copiedFile.Path()) // new path should be that

	_, err = copiedFile.Read(readSlice)
	s.Require().NoError(err, "unexpected read error")

	_, err = s.testFile.Read(readSlice2)
	s.Require().NoError(err, "unexpected read error")
	s.Equal(readSlice2, readSlice) // both reads should be the same
	s.Require().NoError(copiedFile.Close())
}

// TestCopyToLocationSamePath verifies CopyToLocation writes to the target location even when its path matches the
// source file's path in mem, across different backends, different mem filesystems, different volumes, and self-copies.
func (s *memFileTest) TestCopyToLocationSamePath() {
	const payload = "hello same path"

	writeAndClose := func(f vfs.File, data string) {
		_, err := f.Write([]byte(data))
		s.Require().NoError(err)
		s.Require().NoError(f.Close())
	}
	readAndClose := func(f vfs.File) string {
		data, err := io.ReadAll(f)
		s.Require().NoError(err)
		s.Require().NoError(f.Close())
		return string(data)
	}

	tests := []struct {
		name  string
		setup func() (src vfs.File, dstLoc vfs.Location, wantScheme string, wantAuth string)
	}{
		{
			name: "non-mem os target at matching path",
			setup: func() (vfs.File, vfs.Location, string, string) {
				osLoc, err := backend.Backend(_os.Scheme).NewLocation("", s.T().TempDir()+"/")
				s.Require().NoError(err)
				srcFS := NewFileSystem()
				srcLoc, err := srcFS.NewLocation("", osLoc.Path())
				s.Require().NoError(err)
				srcFile, err := srcLoc.NewFile("a.txt")
				s.Require().NoError(err)
				writeAndClose(srcFile, payload)
				return srcFile, osLoc, _os.Scheme, osLoc.Authority().String()
			},
		},
		{
			name: "non-mem os target at matching path overwrites existing file",
			setup: func() (vfs.File, vfs.Location, string, string) {
				osLoc, err := backend.Backend(_os.Scheme).NewLocation("", s.T().TempDir()+"/")
				s.Require().NoError(err)
				existing, err := osLoc.NewFile("a.txt")
				s.Require().NoError(err)
				writeAndClose(existing, "stale")

				srcFS := NewFileSystem()
				srcLoc, err := srcFS.NewLocation("", osLoc.Path())
				s.Require().NoError(err)
				srcFile, err := srcLoc.NewFile("a.txt")
				s.Require().NoError(err)
				writeAndClose(srcFile, payload)
				return srcFile, osLoc, _os.Scheme, osLoc.Authority().String()
			},
		},
		{
			name: "different mem FileSystem at same volume and root path",
			setup: func() (vfs.File, vfs.Location, string, string) {
				srcFS := NewFileSystem()
				dstFS := NewFileSystem()
				srcFile, err := srcFS.NewFile("", "/a.txt")
				s.Require().NoError(err)
				writeAndClose(srcFile, payload)
				dstLoc, err := dstFS.NewLocation("", "/")
				s.Require().NoError(err)
				return srcFile, dstLoc, Scheme, ""
			},
		},
		{
			name: "different mem FileSystem at same volume and root path overwrites existing file",
			setup: func() (vfs.File, vfs.Location, string, string) {
				srcFS := NewFileSystem()
				dstFS := NewFileSystem()
				srcFile, err := srcFS.NewFile("", "/a.txt")
				s.Require().NoError(err)
				writeAndClose(srcFile, payload)
				existing, err := dstFS.NewFile("", "/a.txt")
				s.Require().NoError(err)
				writeAndClose(existing, "old contents")
				dstLoc, err := dstFS.NewLocation("", "/")
				s.Require().NoError(err)
				return srcFile, dstLoc, Scheme, ""
			},
		},
		{
			name: "same mem FileSystem different volume at root path",
			setup: func() (vfs.File, vfs.Location, string, string) {
				memFS := NewFileSystem()
				srcFile, err := memFS.NewFile("volA", "/a.txt")
				s.Require().NoError(err)
				writeAndClose(srcFile, payload)
				dstLoc, err := memFS.NewLocation("volB", "/")
				s.Require().NoError(err)
				return srcFile, dstLoc, Scheme, "volB"
			},
		},
		{
			name: "same mem FileSystem same volume and path preserves contents",
			setup: func() (vfs.File, vfs.Location, string, string) {
				memFS := NewFileSystem()
				srcFile, err := memFS.NewFile("volA", "/a.txt")
				s.Require().NoError(err)
				writeAndClose(srcFile, payload)
				return srcFile, srcFile.Location(), Scheme, "volA"
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			src, dstLoc, wantScheme, wantAuth := tt.setup()

			copied, err := src.CopyToLocation(dstLoc)
			s.Require().NoError(err)
			s.Require().NotNil(copied)
			s.Same(dstLoc.FileSystem(), copied.Location().FileSystem())
			s.Equal(wantScheme, copied.Location().FileSystem().Scheme())
			s.Equal(wantAuth, copied.Location().Authority().String())
			s.Equal(payload, readAndClose(copied))
			s.Equal(payload, readAndClose(src))

			reopened, err := dstLoc.NewFile("a.txt")
			s.Require().NoError(err)
			exists, err := reopened.Exists()
			s.Require().NoError(err)
			s.True(exists, "destination file should exist at dstLoc")
			s.Equal(payload, readAndClose(reopened))
		})
	}

	s.Run("nil location returns error", func() {
		_, err := s.testFile.CopyToLocation(nil)
		s.Require().ErrorIs(err, errNilReference)
	})
}

// TestCopyToFileMemTargetOverwriteAndErrorAtomicity verifies CopyToFile overwrites a previously seeked/read mem target
// cleanly and does not truncate an existing mem target if the write fails before Close.
func (s *memFileTest) TestCopyToFileMemTargetOverwriteAndErrorAtomicity() {
	s.Run("overwrites mem target that had prior Read/Seek cursor state", func() {
		memFS := NewFileSystem()
		src, err := memFS.NewFile("", "/src.txt")
		s.Require().NoError(err)
		_, err = src.Write([]byte("short"))
		s.Require().NoError(err)
		s.Require().NoError(src.Close())

		dst, err := memFS.NewFile("", "/dst.txt")
		s.Require().NoError(err)
		_, err = dst.Write([]byte("much longer existing content"))
		s.Require().NoError(err)
		s.Require().NoError(dst.Close())

		// Advance cursor on dst without closing before passing dst to CopyToFile.
		_, err = dst.Seek(5, io.SeekStart)
		s.Require().NoError(err)
		buf := make([]byte, 4)
		_, err = dst.Read(buf)
		s.Require().NoError(err)

		s.Require().NoError(src.CopyToFile(dst))

		got, err := io.ReadAll(dst)
		s.Require().NoError(err)
		s.Require().NoError(dst.Close())
		s.Equal("short", string(got))
	})

	s.Run("failed write leaves existing mem target contents intact", func() {
		memFS := NewFileSystem()
		src, err := memFS.NewFile("", "/src.txt")
		s.Require().NoError(err)
		_, err = src.Write([]byte("replacement"))
		s.Require().NoError(err)
		s.Require().NoError(src.Close())

		dst, err := memFS.NewFile("", "/dst.txt")
		s.Require().NoError(err)
		_, err = dst.Write([]byte("keep me"))
		s.Require().NoError(err)
		s.Require().NoError(dst.Close())

		boom := errors.New("simulated target write failure")
		failingTarget := &streamTrackingFile{File: dst, writeErr: boom}
		err = src.CopyToFile(failingTarget)
		s.Require().ErrorIs(err, boom)

		reopened, err := memFS.NewFile("", "/dst.txt")
		s.Require().NoError(err)
		got, err := io.ReadAll(reopened)
		s.Require().NoError(err)
		s.Require().NoError(reopened.Close())
		s.Equal("keep me", string(got))
	})
}

// TestMoveToLocationCrossFileSystemSamePath verifies MoveToLocation moves across distinct mem FileSystems and to os
// locations even when source and destination share the same path.
func (s *memFileTest) TestMoveToLocationCrossFileSystemSamePath() {
	const payload = "moved across fs"

	s.Run("different mem FileSystem overwrites existing file at root", func() {
		srcFS := NewFileSystem()
		dstFS := NewFileSystem()

		srcFile, err := srcFS.NewFile("", "/a.txt")
		s.Require().NoError(err)
		_, err = srcFile.Write([]byte(payload))
		s.Require().NoError(err)
		s.Require().NoError(srcFile.Close())

		existing, err := dstFS.NewFile("", "/a.txt")
		s.Require().NoError(err)
		_, err = existing.Write([]byte("stale"))
		s.Require().NoError(err)
		s.Require().NoError(existing.Close())

		dstLoc, err := dstFS.NewLocation("", "/")
		s.Require().NoError(err)

		moved, err := srcFile.MoveToLocation(dstLoc)
		s.Require().NoError(err)
		s.Equal(dstFS, moved.Location().FileSystem())

		srcExists, err := srcFile.Exists()
		s.Require().NoError(err)
		s.False(srcExists)

		got, err := io.ReadAll(moved)
		s.Require().NoError(err)
		s.Require().NoError(moved.Close())
		s.Equal(payload, string(got))
	})

	s.Run("non-mem os target at matching path", func() {
		osLoc, err := backend.Backend(_os.Scheme).NewLocation("", s.T().TempDir()+"/")
		s.Require().NoError(err)

		srcFS := NewFileSystem()
		srcLoc, err := srcFS.NewLocation("", osLoc.Path())
		s.Require().NoError(err)
		srcFile, err := srcLoc.NewFile("a.txt")
		s.Require().NoError(err)
		_, err = srcFile.Write([]byte(payload))
		s.Require().NoError(err)
		s.Require().NoError(srcFile.Close())

		moved, err := srcFile.MoveToLocation(osLoc)
		s.Require().NoError(err)
		s.Equal(_os.Scheme, moved.Location().FileSystem().Scheme())

		srcExists, err := srcFile.Exists()
		s.Require().NoError(err)
		s.False(srcExists)

		got, err := io.ReadAll(moved)
		s.Require().NoError(err)
		s.Require().NoError(moved.Close())
		s.Equal(payload, string(got))
	})
}

// TestCopyToFile tests "CopyToFile()" between two files both in the in-memory FileSystem
func (s *memFileTest) TestCopyToFile() {
	expectedText := "hello world"
	otherFile, err := s.fileSystem.NewFile("", "/test.txt")
	s.Require().NoError(err, "unexpected error creating file")
	readSlice1 := make([]byte, len(expectedText))
	readSlice2 := make([]byte, len(expectedText))
	num, err := s.testFile.Write([]byte(expectedText))
	s.NotZero(num)
	s.Require().NoError(err, "no error expected from Write but got one")
	s.Require().NoError(s.testFile.Close(), "unexpected error closing a file")

	s.Require().NoError(otherFile.Touch(), "unexpected error touching file")
	err = s.testFile.CopyToFile(otherFile)
	s.Require().NoError(err, "copy to file failed unexpectedly")

	_, err = s.testFile.Read(readSlice1)
	s.Require().NoError(err, "unexpected read error")
	otherFile, err = s.fileSystem.NewFile("", "/test.txt")
	s.Require().NoError(err, "unexpected creation error")
	_, err = otherFile.Read(readSlice2)
	s.Require().NoError(err, "unexpected read error")
	s.Equal(readSlice1, readSlice2)
}

// streamTrackingFile wraps a vfs.File to observe the sequential write hint during CopyToFile.
type streamTrackingFile struct {
	vfs.File
	enabled            bool
	enabledDuringWrite bool
	resets             int
	writeErr           error
	abortErr           error
}

func (f *streamTrackingFile) Write(p []byte) (int, error) {
	f.enabledDuringWrite = f.enabled
	if f.writeErr != nil {
		return 0, f.writeErr
	}
	return f.File.Write(p)
}

func (f *streamTrackingFile) BeginSequentialWrite() func() {
	f.enabled = true
	return func() {
		f.enabled = false
		f.resets++
	}
}

func (f *streamTrackingFile) AbortWrite(err error) {
	f.abortErr = err
}

func (s *memFileTest) TestMoveOntoItselfDiscardsTargetWrite() {
	_, err := s.testFile.Write([]byte("content"))
	s.Require().NoError(err)
	s.Require().NoError(s.testFile.Close())
	target, err := s.testFile.Location().NewFile(s.testFile.Name())
	s.Require().NoError(err)
	_, err = target.Write([]byte("draft"))
	s.Require().NoError(err)

	s.Require().NoError(s.testFile.MoveToFile(target))
	got, err := io.ReadAll(s.testFile)
	s.Require().NoError(err)
	s.Equal("content", string(got))
}

func (s *memFileTest) TestCopyToFileBeginsSequentialWrite() {
	_, err := s.testFile.Write([]byte("hello world"))
	s.Require().NoError(err)
	s.Require().NoError(s.testFile.Close())

	boom := errors.New("write failed")
	tests := []struct {
		name     string
		writeErr error
	}{
		{name: "successful copy does not abort"},
		{name: "failed write aborts target", writeErr: boom},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			osFile, err := backend.Backend(_os.Scheme).NewFile("", filepath.Join(s.T().TempDir(), "target.txt"))
			s.Require().NoError(err)
			target := &streamTrackingFile{File: osFile, writeErr: tt.writeErr}

			err = s.testFile.CopyToFile(target)
			if tt.writeErr != nil {
				s.Require().ErrorIs(err, tt.writeErr)
				s.Require().ErrorIs(target.abortErr, tt.writeErr)
			} else {
				s.Require().NoError(err)
				s.Require().NoError(target.abortErr)
			}
			s.True(target.enabledDuringWrite, "write buffer hook should be active during the write")
			s.False(target.enabled)
			s.Equal(1, target.resets)
		})
	}
}

// TestCopyToFileOS tests "CopyToFile()" between one file in the in-memory FileSystem and the other in the os FileSystem
func (s *memFileTest) TestCopyToFileOS() {
	expectedText := "Hello World!"
	var osFile vfs.File
	var err error
	dir := s.T().TempDir()
	osFileName := filepath.Join(dir, "osFile.txt")

	osFile, err = backend.Backend(_os.Scheme).NewFile("", osFileName)
	s.Require().NoError(err, "unexpected error creating osFile")
	_, err = osFile.Write(make([]byte, 0))
	s.Require().NoError(err, "unexpected error writing zero bytes to osFile")
	num, err := s.testFile.Write([]byte(expectedText))
	s.NotZero(num)
	s.Require().NoError(err, "no error expected from Write but got one")
	s.Require().NoError(s.testFile.Close(), "unexpected error closing a file")

	err = s.testFile.CopyToFile(osFile)
	s.Require().NoError(err, "copy to file failed unexpectedly")
	s.Require().NoError(osFile.Close(), "unexpected error closing a file")

	size1, err := s.testFile.Size()
	s.Require().NoError(err, "unexpected error retrieving size")
	size2, err := osFile.Size()
	s.Require().NoError(err, "unexpected error retrieving size")
	s.Equal(size1, size2)
}

// TestEmptyCopy to file creates two files,
// one is empty the other is not. Calls
// CopyToFile using the empty one on the
// non-empty one. Succeeds on the non-empty
// file becoming empty
func (s *memFileTest) TestEmptyCopyToFile() {
	expectedText := ""
	expectedSlice := make([]byte, 0)
	otherFile, err := s.fileSystem.NewFile("", "/some/path/otherfile.txt")

	s.Require().NoError(err, "unexpected error creating a file")

	_, err = otherFile.Write([]byte("yooooooooooo"))
	s.Require().NoError(err, "unexpected Write error")
	s.Require().NoError(otherFile.Close(), "unexpected close error")

	emptyFile, nerr := s.fileSystem.NewFile("C", "/test_files/empty.txt")
	s.Require().NoError(nerr, "file creation was not successful so it does not exist")
	_, err = emptyFile.Write([]byte(""))
	s.Require().NoError(err, "unexpected Write error")

	s.Require().NoError(emptyFile.Close(), "unexpected close error")
	// call to CopyToFile
	s.Require().NoError(emptyFile.CopyToFile(otherFile), "CopyToFile failed unexpectedly")

	_, err = otherFile.Read(expectedSlice)
	s.Require().ErrorIs(err, io.EOF, "expected EOF error")
	s.Equal(expectedText, string(expectedSlice))
}

// TestMoveToLocation ensures that we can move files to specified locations
func (s *memFileTest) TestMoveToLocation() {
	newFile, err := s.fileSystem.NewFile("", "/otherDir/foo.txt")
	s.Require().NoError(err, "unexpected error creating file")
	s.Require().NoError(newFile.Touch(), "unexpected error touching file")
	str1 := newFile.Path()
	file, err := newFile.MoveToLocation(s.testFile.Location())
	s.Require().NoError(err, "unexpected move to location error")

	exists, err := newFile.Exists() // newFile shouldn't exist since MovetoLocation deletes the calling object
	s.Require().NoError(err, "unexpected existence error")
	s.False(exists)

	s.Require().NoError(newFile.Touch(), "unexpected error touching file")
	str2 := file.Path()
	s.Equal(path.Base(str1), path.Base(str2))
	s.Equal("/test_files/", file.Location().Path())
}

// TestMoveToLocation2 creates two files with the same name in different places and moves one to the other
func (s *memFileTest) TestMoveToLocation2() {
	expectedText := "Who ya calling pinhead?"
	newFile, err := s.fileSystem.NewFile("", "/otherDir/foo.txt")
	s.Require().NoError(err, "unexpected error creating file")
	s.Require().NoError(newFile.Touch(), "unexpected error touching file")

	otherFile, err := s.fileSystem.NewFile("", "/thisDir/foo.txt")
	s.Require().NoError(err, "unexpected error creating file")
	_, err = otherFile.Write([]byte(expectedText))
	s.Require().NoError(err, "unexpected write error")
	s.Require().NoError(otherFile.Close(), "unexpected close error")
	str1 := newFile.Path()
	file, _ := otherFile.MoveToLocation(newFile.Location())
	str2 := file.Path()
	s.Equal(path.Base(str1), path.Base(str2))

	exists, _ := otherFile.Exists()
	s.False(exists)
	readSlice := make([]byte, len(expectedText))

	_, err = file.Read(readSlice)
	s.Require().NoError(err, "unexpected read error")
	s.Equal(expectedText, string(readSlice))
}

// TestMoveToFile creates a newFile and moves the testFile to it.
// Test succeeds if the moved file has the correct data.  They share the same name, so this is effectively a "CopyToFile" call
func (s *memFileTest) TestMoveToFile() {
	expectedSlice := []byte("Hello World!")
	newFile, err := s.fileSystem.NewFile("", "/samples/test.txt")
	s.Require().NoError(err, "unexpected error creating file")
	s.Require().NoError(newFile.Touch(), "unexpected error touching file")

	_, err = s.testFile.Write(expectedSlice)
	s.Require().NoError(err, "Write failed unexpectedly")
	s.Require().NoError(s.testFile.Close(), "unexpected close error")

	// after this call, newFile and "s.testFile" will be deleted.
	// we re-obtain the newFile pointer by calling it from our fsMap by giving it the (new) path and volume
	err = s.testFile.MoveToFile(newFile)
	s.Require().NoError(err, "move to file failed")
	newFileSlice := make([]byte, len("Hello World!"))
	newFile, err = s.fileSystem.NewFile("", "/samples/test.txt")
	s.Require().NoError(err, "unexpected creation error")

	s.False(s.testFile.Exists())

	_, err = newFile.Read(newFileSlice)
	s.Require().NoError(err, "read unexpectedly failed")

	s.Equal(expectedSlice, newFileSlice)
	s.Equal("/samples/test.txt", newFile.Path())
}

// TestMoveToFile2 ensures that if a call is made on a files who don't share the same name, a new file is produced with the caller's name
func (s *memFileTest) TestMoveToFile2() {
	expectedSlice := []byte("Hello World!")
	newFile, err := s.fileSystem.NewFile("", "/samples/diffName.txt")
	s.Require().NoError(err, "file creation was not successful so it does not exist")
	s.Require().NoError(newFile.Touch(), "unexpected error touching file")
	_, err = s.testFile.Write(expectedSlice)
	s.Require().NoError(err, "write failed unexpectedly")
	s.Require().NoError(s.testFile.Close(), "unexpected close error")

	// after this call, newFile and "s.testFile" will be deleted.
	// we re-obtain the newFile by calling it from our fsMap by giving it the (new) path and volume
	err = s.testFile.MoveToFile(newFile)
	s.Require().NoError(err, "move to file failed")
	newFileSlice := make([]byte, len("Hello World!"))
	s.False(s.testFile.Exists())

	_, err = newFile.Read(newFileSlice)
	s.Require().NoError(err, "read unexpectedly failed")
	s.Equal(expectedSlice, newFileSlice)
	s.Equal("/samples/diffName.txt", newFile.Path())
}

// TestWrite writes a string to a file and checks for success by comparing the number of bytes
// written by "Write()" to the length of the slice it wrote from
func (s *memFileTest) TestWrite() {
	expectedText := "I'm fed up with this world" // -Tommy Wiseau
	bSlice := []byte(expectedText)
	length := len(bSlice)
	num, err := s.testFile.Write(bSlice)
	s.Require().NoError(err, "unexpected write error")
	s.Equal(length, num)
	s.Require().NoError(s.testFile.Close(), "unexpected close error")

	// test write after Seek (edit mode)
	_, err = s.testFile.Seek(0, 0)
	s.Require().NoError(err, "unexpected seek error")
	_, err = s.testFile.Write([]byte("Hello World!"))
	s.Require().NoError(err, "unexpected write error")
	s.Require().NoError(s.testFile.Close(), "unexpected close error")
	actualText, err := io.ReadAll(s.testFile)
	s.Require().NoError(err, "unexpected read error")
	s.Equal("Hello World!ith this world", string(actualText))
}

// TestRead ensures read can be called successively to get an entire file's contents in chunks
func (s *memFileTest) TestRead() {
	expectedSlice := []byte("Hello World!")
	length := len(expectedSlice)
	fileToRead, err := s.fileSystem.NewFile("", "/fileToRead.txt")
	s.Require().NoError(err, "unexpected new file error")
	num, err := fileToRead.Write(expectedSlice)
	s.Require().NoError(err, "unexpected write error")
	s.Equal(length, num)
	s.Require().NoError(fileToRead.Close(), "close error not expected")

	b, err := io.ReadAll(fileToRead)
	s.Require().NoError(err, "read error not expected")
	s.Len(b, 12)
	s.Equal(expectedSlice, b)

	// test for reading from a non-existent file
	f, err := s.fileSystem.NewFile("", "/some/non-existent/file.txt")
	s.Require().NoError(err, "unexpected error creating a new file")
	_, err = f.Read(make([]byte, 1))
	s.Require().ErrorIs(err, fs.ErrNotExist, "expected Read error")
}

// TestWriteThenReadNoClose writes to a file, and reads from it without closing it by seeking to the start
func (s *memFileTest) TestWriteThenReadNoClose() {
	expectedText := "new file"
	data := make([]byte, len(expectedText))
	file, err := s.fileSystem.NewFile("", "/test_files/new.txt")
	s.Require().NoError(err, "unexpected error creating a new file")

	_, err = file.Write([]byte(expectedText))
	s.Require().NoError(err, "write error not expected")

	_, err = file.Seek(0, 0)
	s.Require().NoError(err, "seek error not expected")
	_, err = file.Read(data)
	s.Require().NoError(err, "no error expected")

	s.Require().NoError(file.Close(), "close error not expected")
	_, err = file.Read(data)
	s.Require().NoError(err, "read error not expected")

	s.Equal(expectedText, string(data))

	found, err := file.Exists()
	s.Require().NoError(err, "exists error not expected")
	s.True(found)

	// deleting file and asserting non-existence
	s.Require().NoError(file.Delete(), "unexpected error deleting file")
	found2, err := file.Exists()
	s.Require().NoError(err, "exists error not expected")
	s.False(found2)
}

// TestLastModified Writes to a file then retrieves the value that LastModified() returns and the lastModified value
// stored in the File struct and compares them against each other.  Successful if they are equal.
func (s *memFileTest) TestLastModified() {
	_, err := s.testFile.Write([]byte("Hello World!"))
	s.Require().NoError(err, "write did not work as expected!")
	s.Require().NoError(s.testFile.Close(), "close error not expected")

	t, _ := s.testFile.LastModified()
	firstTime := *t
	time.Sleep(1 * time.Second)
	_, err = s.testFile.Write([]byte("hey!"))
	s.Require().NoError(err, "unexpected write error")
	s.Require().NoError(s.testFile.Close(), "close error not expected")

	secondTime := *t

	s.Greater(secondTime, firstTime)
}

// TestName creates a file and names it and then asserts that the given name and the return of Name() match.
func (s *memFileTest) TestName() {
	newFile, err := s.fileSystem.NewFile("", "/test_files/lots/of/directories/here/we/go/test.txt")
	s.Require().NoError(err, "unexpected error creating file")
	s.Require().NoError(newFile.Touch(), "unexpected error touching file")
	s.Equal("test.txt", newFile.Name())
}

// TestSize allocates 64 bytes in one file and 32 in the other.  It makes sure that Size() returns the correct sizes.
func (s *memFileTest) TestSize() {
	otherFile, err := s.fileSystem.NewFile("", "/test.txt")
	s.Require().NoError(err, "unexpected error creating file")
	_, err = s.testFile.Write(make([]byte, 64))
	s.Require().NoError(err, "unexpected write error")
	_, err = otherFile.Write(make([]byte, 32))
	s.Require().NoError(err, "unexpected write error")

	s.Require().NoError(s.testFile.Close(), "unexpected close error")
	s.Require().NoError(otherFile.Close(), "unexpected close error")

	size1, err := s.testFile.Size()
	s.Require().NoError(err, "unexpected error retrieving size")
	size2, err := otherFile.Size()
	s.Require().NoError(err, "unexpected error retrieving size")
	s.Greater(size1, size2)
}

// TestPath makes sure that locations return the correct paths, along with leading and trailing slashes
func (s *memFileTest) TestPath() {
	str1 := "/home/some/directory/test_files/test.txt"
	_, err := s.fileSystem.NewFile("", str1)
	s.Require().NoError(err, "unexpected error creating a new file")

	_, err = s.fileSystem.NewFile("", "/test_files/bar.txt")
	s.Require().NoError(err, "unexpected error creating a new file")

	file1, err := s.fileSystem.NewFile("", "/directory/bar.txt")
	s.Require().NoError(err, "unexpected error creating a new file")
	s.Require().NoError(file1.Touch(), "unexpected error touching file")

	str := "/directory/test_files/test.txt"
	_, err = s.fileSystem.NewFile("", str)
	s.Require().NoError(err, "unexpected error creating a new file")
	s.Equal("/directory/bar.txt", file1.Path())
}

// TestURI ensures that URI's for locations come out in the correct format
func (s *memFileTest) TestURI() {
	file, err := s.fileSystem.NewFile("C", "/test_files/lots/of/directories/here/we/go/test.txt")
	s.Require().NoError(err, "unexpected error creating file")
	s.Require().NoError(file.Touch(), "unexpected error touching file")
	uri := file.URI()
	s.Equal("mem://C/test_files/lots/of/directories/here/we/go/test.txt", uri)
}

// TestStringer tests the implementation of io.Stringer
func (s *memFileTest) TestStringer() {
	file, err := s.fileSystem.NewFile("", "/test_files/lots/of/directories/here/we/go/test.txt")
	s.Require().NoError(err, "unexpected error creating file")
	s.Require().NoError(file.Touch(), "unexpected error touching file")
	str := file.String()
	s.Equal("mem:///test_files/lots/of/directories/here/we/go/test.txt", str)
}

func (s *memFileTest) TestFileNewWrite() {
	file, err := s.fileSystem.NewFile("", "/test_files/lots/of/directories/here/we/go/test.txt")
	s.Require().NoError(err)
	_, err = file.Write([]byte("hello world"))
	s.Require().NoError(err)
	s.Require().NoError(file.Close())

	data, err := io.ReadAll(file)
	s.Require().NoError(err)
	s.Equal("hello world", string(data))
	s.Require().NoError(file.Close())

	// Re-write the same data should not append
	_, err = file.Write([]byte("hello world"))
	s.Require().NoError(err)
	s.Require().NoError(file.Close())

	data, err = io.ReadAll(file)
	s.Require().NoError(err)
	s.Equal("hello world", string(data))
}

// TestCloseAfterReadOnlyUseDoesNotWrite checks that a handle that was only read or seeked leaves the file alone when closed.
func (s *memFileTest) TestCloseAfterReadOnlyUseDoesNotWrite() {
	const filePath = "/readonly/file.txt"
	seed, err := s.fileSystem.NewFile("", filePath)
	s.Require().NoError(err)
	_, err = seed.Write([]byte("original"))
	s.Require().NoError(err)
	s.Require().NoError(seed.Close())

	tests := []struct {
		name string
		use  func(f vfs.File) error
	}{
		{name: "read", use: func(f vfs.File) error { _, err := f.Read(make([]byte, 1)); return err }},
		{name: "seek", use: func(f vfs.File) error { _, err := f.Seek(1, io.SeekStart); return err }},
	}
	for _, tt := range tests {
		s.Run(tt.name+" keeps an intervening write", func() {
			reader, err := s.fileSystem.NewFile("", filePath)
			s.Require().NoError(err)
			s.Require().NoError(tt.use(reader))

			writer, err := s.fileSystem.NewFile("", filePath)
			s.Require().NoError(err)
			_, err = writer.Write([]byte("replaced"))
			s.Require().NoError(err)
			s.Require().NoError(writer.Close())

			s.Require().NoError(reader.Close())
			check, err := s.fileSystem.NewFile("", filePath)
			s.Require().NoError(err)
			data, err := io.ReadAll(check)
			s.Require().NoError(err)
			s.Equal("replaced", string(data))
			s.Require().NoError(check.Close())
			// restore for the next case
			_, err = writer.Write([]byte("original"))
			s.Require().NoError(err)
			s.Require().NoError(writer.Close())
		})
		s.Run(tt.name+" keeps LastModified", func() {
			f, err := s.fileSystem.NewFile("", filePath)
			s.Require().NoError(err)
			before, err := f.LastModified()
			s.Require().NoError(err)
			want := *before

			s.Require().NoError(tt.use(f))
			s.Require().NoError(f.Close())

			after, err := f.LastModified()
			s.Require().NoError(err)
			s.True(want.Equal(*after))
		})
		s.Run(tt.name+" does not resurrect a deleted file", func() {
			reader, err := s.fileSystem.NewFile("", filePath)
			s.Require().NoError(err)
			s.Require().NoError(tt.use(reader))

			deleter, err := s.fileSystem.NewFile("", filePath)
			s.Require().NoError(err)
			s.Require().NoError(deleter.Delete())

			s.Require().NoError(reader.Close())
			exists, err := deleter.Exists()
			s.Require().NoError(err)
			s.False(exists)

			// recreate for the next case
			again, err := s.fileSystem.NewFile("", filePath)
			s.Require().NoError(err)
			_, err = again.Write([]byte("original"))
			s.Require().NoError(err)
			s.Require().NoError(again.Close())
		})
	}
}

// TestSeekBeyondEOF tests that seeking beyond the end of file is allowed and creates zero-filled gaps
func (s *memFileTest) TestSeekBeyondEOF() {
	file, err := s.fileSystem.NewFile("", "/test_files/seek_beyond_eof.txt")
	s.Require().NoError(err, "unexpected error creating file")

	// Write initial data
	initialData := "hello world"
	_, err = file.Write([]byte(initialData))
	s.Require().NoError(err, "unexpected write error")
	s.Require().NoError(file.Close(), "unexpected close error")

	// Seek beyond the end of file
	pos, err := file.Seek(100, 0) // io.SeekStart
	s.Require().NoError(err, "seeking beyond EOF should be allowed")
	s.Equal(int64(100), pos, "seek position should be 100")

	// Write at the new position
	additionalData := "hello world 2"
	_, err = file.Write([]byte(additionalData))
	s.Require().NoError(err, "writing after seeking beyond EOF should work")
	s.Require().NoError(file.Close(), "unexpected close error")

	// Verify file size
	size, err := file.Size()
	s.Require().NoError(err, "unexpected size error")
	expectedSize := uint64(100 + len(additionalData))
	s.Equal(expectedSize, size, "file size should include gap and new data")

	// Read entire file and verify content
	_, err = file.Seek(0, 0)
	s.Require().NoError(err, "unexpected seek error")

	content := make([]byte, size)
	n, err := file.Read(content)
	s.Require().NoError(err, "unexpected read error")
	s.Equal(int(size), n, "should read entire file")

	// Verify initial data is intact
	s.Equal(initialData, string(content[:len(initialData)]), "initial data should be preserved")

	// Verify gap is filled with zeros
	gap := content[len(initialData):100]
	for i, b := range gap {
		s.Zerof(b, "gap should be filled with zeros at position %d", i)
	}

	// Verify additional data is at the correct position
	s.Equal(additionalData, string(content[100:]), "additional data should be at position 100")
}

func TestMemFile(t *testing.T) {
	suite.Run(t, new(memFileTest))
	_ = os.Remove("test_files/new.txt")
}
