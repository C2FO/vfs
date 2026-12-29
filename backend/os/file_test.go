package os

import (
	"errors"
	"io"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/suite"

	"github.com/c2fo/vfs/v7"
	"github.com/c2fo/vfs/v7/mocks"
	"github.com/c2fo/vfs/v7/utils"
	"github.com/c2fo/vfs/v7/utils/authority"
)

/**********************************
 ************TESTS*****************
 **********************************/

type osFileTest struct {
	suite.Suite
	testFile   vfs.File
	fileSystem *FileSystem
	tmploc     vfs.Location
}

func (s *osFileTest) SetupSuite() {
	fs := &FileSystem{}
	s.fileSystem = fs
	dir := s.T().TempDir()
	dir = utils.EnsureTrailingSlash(dir)
	var err error
	s.tmploc, err = fs.NewLocation("", dir)
	s.Require().NoError(err)
	setupTestFiles(s.tmploc)
}

func (s *osFileTest) SetupTest() {
	file, err := s.tmploc.NewFile("test_files/test.txt")
	s.Require().NoError(err, "No file was opened")
	s.testFile = file
}

func (s *osFileTest) TearDownTest() {
	err := s.testFile.Close()
	s.Require().NoError(err, "close error not expected")
}

func (s *osFileTest) TestExists() {
	doesExist, err := s.testFile.Exists()
	s.Require().NoError(err, "Failed to check for file existence")
	s.True(doesExist)

	otherFile, err := s.tmploc.NewFile("test_files/foo.txt")
	s.Require().NoError(err, "Failed to check for file existence")

	otherFileExists, _ := otherFile.Exists()
	s.False(otherFileExists)
}

func (s *osFileTest) TestTouch() {
	// set up testfile
	testfile, err := s.tmploc.NewFile("test_files/foo.txt")
	s.Require().NoError(err)

	// testfile should NOT exist
	exists, err := testfile.Exists()
	s.Require().NoError(err)
	s.False(exists)

	// touch file
	err = testfile.Touch()
	s.Require().NoError(err)

	// testfile SHOULD exist
	exists, err = testfile.Exists()
	s.Require().NoError(err)
	s.True(exists)

	// size should be zero
	size, err := testfile.Size()
	s.Require().NoError(err)
	s.Zero(size, "size should be zero")

	// capture last_modified
	firstModTime, err := testfile.LastModified()
	s.Require().NoError(err)

	time.Sleep(time.Millisecond)

	// touch again
	err = testfile.Touch()
	s.Require().NoError(err)

	// size should still be zero
	size, err = testfile.Size()
	s.Require().NoError(err)
	s.Zero(size, "size should be zero")

	// LastModified should be later than previous LastModified
	nextModTime, err := testfile.LastModified()
	s.Require().NoError(err)
	s.Greater(*nextModTime, *firstModTime, "Last Modified was updated")
	s.Require().NoError(testfile.Close())
}

func (s *osFileTest) TestOpenFile() {
	expectedText := "hello world"
	data := make([]byte, len(expectedText))
	_, err := s.testFile.Read(data)
	s.Require().NoError(err, "read error not expected")

	s.Equal(expectedText, string(data))
}

func (s *osFileTest) TestRead() {
	// fail on nonexistent file
	noFile, err := s.tmploc.NewFile("test_files/nonexistent.txt")
	s.Require().NoError(err)
	data := make([]byte, 0)
	_, err = noFile.Read(data)
	s.Require().Error(err, "error trying to read nonexistent file")

	// setup file for reading
	f, err := s.tmploc.NewFile("test_files/readFile.txt")
	s.Require().NoError(err)
	b, err := f.Write([]byte("blah"))
	s.Require().NoError(err)
	s.Equal(4, b)
	s.Require().NoError(f.Close())

	// read from file
	data = make([]byte, 4)
	b, err = f.Read(data)
	s.Require().NoError(err)
	s.Equal(4, b)
	s.Equal("blah", string(data))
	s.Require().NoError(f.Close())

	// setup file for err out of opening
	f, err = s.tmploc.NewFile("test_files/readFileFail.txt")
	s.Require().NoError(err)
	osFile := f.(*File)

	osFile.useTempFile = true
	osFile.fileOpener = func(filePath string) (*os.File, error) { return nil, errors.New("bad opener") }
	data = make([]byte, 4)
	b, err = f.Read(data)
	s.Require().Error(err)
	s.Zero(b)

	osFile.fileOpener = nil
	b, err = f.Write([]byte("blah"))
	s.Require().NoError(err)
	s.Equal(4, b)
	s.Require().NoError(f.Close())
	osFile.fileOpener = func(filePath string) (*os.File, error) { return nil, errors.New("bad opener") }
	data = make([]byte, 4)
	b, err = f.Read(data)
	s.Require().Error(err)
	s.Zero(b)
}

func (s *osFileTest) TestSeek() {
	expectedText := "world"
	data := make([]byte, len(expectedText))
	_, serr := s.testFile.Seek(6, 0)
	s.Require().NoError(serr, "seek error not expected")
	_, rerr := s.testFile.Read(data)
	s.Require().NoError(rerr, "read error not expected")
	s.Equal(expectedText, string(data))
	s.Require().NoError(s.testFile.Close())
}

func (s *osFileTest) TestSeekThenWrite() {
	// Seek repositions the write cursor, including back to the start.
	tests := []struct {
		name     string
		fixture  string
		offset   int64
		write    string
		expected string
	}{
		{"rewind to start", "seek_then_write_rewind.txt", 0, "HELLO", "HELLO world"},
		{"seek into middle", "seek_then_write_middle.txt", 6, "there", "hello there"},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			// Use a fixture-local file per subtest rather than the suite-wide test_files/test.txt,
			// so a failed assertion mid-subtest can't leave shared state mutated for later subtests
			// or other suite tests. Built and populated entirely through vfs.File (not raw os.*
			// calls) so path handling stays correct on Windows: s.tmploc.Path() returns vfs-style
			// paths (e.g. "/C:/Temp/...") that only vfs's own os-path translation, not the stdlib
			// os package directly, knows how to convert to a native path.
			f, err := s.tmploc.NewFile(path.Join("test_files", tt.fixture))
			s.Require().NoError(err)
			defer func() { _ = f.Delete() }()

			_, err = f.Write([]byte("hello world"))
			s.Require().NoError(err)
			s.Require().NoError(f.Close())

			_, err = f.Seek(tt.offset, io.SeekStart)
			s.Require().NoError(err)
			_, err = f.Write([]byte(tt.write))
			s.Require().NoError(err)
			s.Require().NoError(f.Close())

			got, err := io.ReadAll(f)
			s.Require().NoError(err)
			s.Require().NoError(f.Close())
			s.Equal(tt.expected, string(got))
		})
	}
}

func (s *osFileTest) TestCopyToLocation() {
	expectedText := "hello world"
	otherFs := mocks.NewFileSystem(s.T())
	otherFile := mocks.NewFile(s.T())

	// Expected behavior
	otherFile.EXPECT().Write(mock.Anything).Return(len(expectedText), nil)
	otherFile.EXPECT().Close().Return(nil)
	otherFs.EXPECT().NewFile(mock.Anything, mock.Anything).Return(otherFile, nil)

	location := Location{name: "/some/path", fileSystem: otherFs}

	_, err := s.testFile.CopyToLocation(&location)
	s.Require().NoError(err)

	otherFs.AssertCalled(s.T(), "NewFile", "", "/some/path/test.txt")
	otherFile.AssertExpectations(s.T())
	otherFile.AssertCalled(s.T(), "Write", []uint8(expectedText))
}

func (s *osFileTest) TestCopyToFile() {
	expectedText := "hello world"
	otherFs := mocks.NewFileSystem(s.T())
	otherFile := mocks.NewFile(s.T())

	location := Location{name: "/some/path", fileSystem: otherFs}

	// Expected behavior
	otherFile.EXPECT().Write([]uint8(expectedText)).Return(len(expectedText), nil)
	otherFile.EXPECT().Close().Return(nil)
	otherFile.EXPECT().Name().Return("other.txt")
	otherFile.EXPECT().Location().Return(&location)

	otherFs.EXPECT().NewFile("", "/some/path/other.txt").Return(otherFile, nil)

	err := s.testFile.CopyToFile(otherFile)
	s.Require().NoError(err)
}

func (s *osFileTest) TestEmptyCopyToFile() {
	expectedText := ""
	otherFs := mocks.NewFileSystem(s.T())
	otherFile := mocks.NewFile(s.T())

	location := Location{name: "/some/path", fileSystem: otherFs}

	// Expected behavior
	otherFile.EXPECT().Write([]uint8(expectedText)).Return(len(expectedText), nil)
	otherFile.EXPECT().Close().Return(nil)
	otherFile.EXPECT().Name().Return("other.txt")
	otherFile.EXPECT().Location().Return(&location)

	otherFs.EXPECT().NewFile("", "/some/path/other.txt").Return(otherFile, nil)

	emptyFile, err := s.tmploc.NewFile("test_files/empty.txt")
	s.Require().NoError(err, "No file was opened")

	err = emptyFile.CopyToFile(otherFile)
	s.Require().NoError(err)
}

func (s *osFileTest) TestCopyToLocationIgnoreExtraSeparator() {
	expectedText := "hello world"
	otherFs := mocks.NewFileSystem(s.T())
	otherFile := mocks.NewFile(s.T())

	// Expected behavior
	otherFile.EXPECT().Write(mock.Anything).Return(len(expectedText), nil)
	otherFile.EXPECT().Close().Return(nil)
	otherFs.EXPECT().NewFile("", "/some/path/test.txt").Return(otherFile, nil)

	// Add trailing slash
	location := Location{name: "/some/path/", fileSystem: otherFs}

	_, err := s.testFile.CopyToLocation(&location)
	s.Require().NoError(err)
}

func (s *osFileTest) TestMoveToLocation() {
	expectedText := "moved file"
	dir := s.T().TempDir()

	origFileName := filepath.Join(dir, "test_files", "move.txt")
	file, nerr := s.fileSystem.NewFile("", origFileName)
	s.Require().NoError(nerr)

	_, werr := file.Write([]byte(expectedText))
	s.Require().NoError(werr, "write error not expected")

	cerr := file.Close()
	s.Require().NoError(cerr, "close error not expected")

	found, eerr := file.Exists()
	s.Require().NoError(eerr, "exists error not expected")
	s.True(found)

	// setup location
	location, err := s.fileSystem.NewLocation("", utils.EnsureTrailingSlash(dir))
	s.Require().NoError(err)

	// move the file to new location
	movedFile, err := file.MoveToLocation(location)
	s.Require().NoError(err)

	s.Equal(location.Path(), movedFile.Location().Path(), "ensure file location changed")

	// ensure the original file no longer exists
	origFile, _ := s.fileSystem.NewFile(file.Location().Authority().String(), origFileName)
	origFound, eerr := origFile.Exists()
	s.Require().NoError(eerr, "exists error not expected")
	s.False(origFound)

	// test non-scheme MoveToLocation
	mockLocation := mocks.NewLocation(s.T())
	mockfs := mocks.NewFileSystem(s.T())

	auth, err := authority.NewAuthority("")
	s.Require().NoError(err)

	// Expected behavior
	mockfs.EXPECT().Scheme().Return("mock")
	fsMockFile := mocks.NewFile(s.T())
	fsMockFile.EXPECT().Write(mock.Anything).Return(10, nil)
	fsMockFile.EXPECT().Close().Return(nil)
	mockfs.EXPECT().NewFile(mock.Anything, mock.Anything).Return(fsMockFile, nil)
	mockLocation.EXPECT().FileSystem().Return(mockfs)
	mockLocation.EXPECT().Authority().Return(auth)
	mockLocation.EXPECT().Path().Return("/some/path/to/")
	mockFile := mocks.NewFile(s.T())
	mockFile.EXPECT().Location().Return(mockLocation)
	mockFile.EXPECT().Name().Return("/some/path/to/move.txt")
	mockFile.EXPECT().Location().Return(mockLocation)
	mockLocation.EXPECT().NewFile(mock.Anything).Return(mockFile, nil)

	_, err = movedFile.MoveToLocation(mockLocation)
	s.Require().NoError(err)
}

func (s *osFileTest) TestSafeOsRename() {
	dir := s.T().TempDir()

	// TODO: I haven't figured out a way to test safeOsRename since setting up the scenario is
	//     very os-dependent so here I will actually only ensure non-"invalid cross-device link"
	//     errors are handled correctly and that normal renames work.

	// test that normal rename works
	testfile := path.Join(dir, "original.txt")
	file1, err := s.fileSystem.NewFile("", testfile)
	s.Require().NoError(err)
	testBytes := []byte("test me")
	_, err = file1.Write(testBytes)
	s.Require().NoError(err)
	s.Require().NoError(file1.Close())

	newFile := path.Join(dir, "new.txt")
	s.Require().NoError(safeOsRename(testfile, newFile))

	exists, err := file1.Exists()
	s.Require().NoError(err)
	s.False(exists)
	file2, err := s.fileSystem.NewFile("", newFile)
	s.Require().NoError(err)
	exists, err = file2.Exists()
	s.Require().NoError(err)
	s.True(exists)

	// test that a rename failure (non-"invalid cross-device link" error) is returned properly
	badfile := path.Join(dir, "this_should_not_exist.txt")

	err = safeOsRename(badfile, newFile)
	s.Require().Error(err)
	s.NotEqual(osCrossDeviceLinkError, err.Error())
}

func (s *osFileTest) TestOsCopy() {
	dir := s.T().TempDir()

	file1, err := s.fileSystem.NewFile("", path.Join(dir, "original.txt"))
	s.Require().NoError(err)
	testBytes := []byte("test me")
	_, err = file1.Write(testBytes)
	s.Require().NoError(err)
	s.Require().NoError(file1.Close())

	file2, err := s.fileSystem.NewFile("", path.Join(dir, "move.txt"))
	s.Require().NoError(err)

	s.Require().NoError(
		osCopy(osFilePath(file1), osFilePath(file2)),
		"test osCopy")

	b, err := io.ReadAll(file2)
	s.Require().NoError(err)
	s.Equal(testBytes, b, "contents match")

	s.Require().NoError(file2.Close())
}

func (s *osFileTest) TestMoveToFile() {
	dir := s.T().TempDir()

	file1, err := s.fileSystem.NewFile("", path.Join(dir, "original.txt"))
	s.Require().NoError(err)

	file2, err := s.fileSystem.NewFile("", path.Join(dir, "move.txt"))
	s.Require().NoError(err)

	text := "original file"
	_, werr := file1.Write([]byte(text))
	s.Require().NoError(werr, "write error not expected")
	cerr := file1.Close()
	s.Require().NoError(cerr, "close error not expected")

	found1, eErr1 := file1.Exists()
	s.True(found1)
	s.Require().NoError(eErr1, "exists error not expected")

	found2, eErr2 := file2.Exists()
	s.False(found2)
	s.Require().NoError(eErr2, "exists error not expected")

	merr := file1.MoveToFile(file2)
	s.Require().NoError(merr)

	f1Exists, err := file1.Exists()
	s.Require().NoError(err)
	f2Exists, err := file2.Exists()
	s.Require().NoError(err)
	s.False(f1Exists)
	s.True(f2Exists)

	data := make([]byte, len(text))
	_, rerr := file2.Read(data)
	s.Require().NoError(rerr, "read error not expected")
	cErr := file2.Close()
	s.Require().NoError(cErr, "close error not expected")
	s.Equal(text, string(data))

	// test non-scheme MoveToFile
	mockFile := mocks.NewFile(s.T())
	mockLocation := mocks.NewLocation(s.T())
	mockfs := mocks.NewFileSystem(s.T())

	auth, err := authority.NewAuthority("")
	s.Require().NoError(err)

	// Expected behavior
	mockfs.EXPECT().Scheme().Return("mock")
	fsMockFile := mocks.NewFile(s.T())
	fsMockFile.EXPECT().Write(mock.Anything).Return(13, nil)
	fsMockFile.EXPECT().Close().Return(nil)
	mockfs.EXPECT().NewFile(mock.Anything, mock.Anything).Return(fsMockFile, nil)
	mockLocation.EXPECT().FileSystem().Return(mockfs)
	mockLocation.EXPECT().Authority().Return(auth)
	mockLocation.EXPECT().Path().Return("/some/path/to/")
	mockFile.EXPECT().Location().Return(mockLocation)
	mockFile.EXPECT().Name().Return("/some/path/to/file.txt")
	mockFile.EXPECT().Location().Return(mockLocation)

	s.Require().NoError(file2.MoveToFile(mockFile))
}

func (s *osFileTest) TestWrite() {
	expectedText := "new file"
	data := make([]byte, len(expectedText))
	file, err := s.tmploc.NewFile("test_files/new.txt")
	s.Require().NoError(err)

	_, werr := file.Write([]byte(expectedText))
	s.Require().NoError(werr, "write error not expected")

	_, serr := file.Seek(0, 0)
	s.Require().NoError(serr, "seek error not expected")
	_, rerr := file.Read(data)
	s.Require().NoError(rerr, "read error not expected")
	cerr := file.Close()
	s.Require().NoError(cerr, "close error not expected")

	s.Equal(expectedText, string(data))

	found, eErr := file.Exists()
	s.Require().NoError(eErr, "exists error not expected")
	s.True(found)

	err = file.Delete()
	s.Require().NoError(err, "File was not deleted properly")

	found2, eErr2 := file.Exists()
	s.Require().NoError(eErr2, "exists error not expected")
	s.False(found2)

	// setup file for err out of opening
	f, err := s.tmploc.NewFile("test_files/writeFileFail.txt")
	s.Require().NoError(err)
	s.Require().NoError(f.Touch())
	_, err = f.Seek(0, 0)
	s.Require().NoError(err)
	f.(*File).fileOpener = func(filePath string) (*os.File, error) { return nil, errors.New("bad opener") }
	data = make([]byte, 4)
	_, err = f.Write(data)
	s.Require().Error(err)
	s.Require().NoError(f.Close())
}

func (s *osFileTest) TestCursor() {
	file, err := s.tmploc.NewFile("test_files/originalFile.txt")
	s.Require().NoError(err)

	expectedText := "mary had \na little lamb\n"
	write, werr := file.Write([]byte(expectedText))
	s.Require().NoError(werr, "write error not expected")
	s.Equal(24, write)
	s.Require().NoError(file.Close())

	osFile := file.(*File)

	_, serr := file.Seek(5, 0) // cursor 5 - opens fd to orig file
	s.Equal(int64(5), osFile.cursorPos)
	s.Require().NoError(serr)

	data := make([]byte, 3)
	sz, rerr := file.Read(data) // cursor 8 - orig file - data: "had"
	s.Require().NoError(rerr)
	s.Equal(int64(8), osFile.cursorPos)
	s.Equal("had", string(data)) // orig file contents = "had"

	negsz := int64(-sz)
	_, serr2 := file.Seek(negsz, 1) // cursor 5 - orig file
	s.Equal(int64(5), osFile.cursorPos)
	s.Require().NoError(serr2)

	// because seek and/or read were called before write, write is now in in-place edit mode (not truncate-write)
	sz, werr = file.Write([]byte("has")) // cursor 8 - tempfile copy of orig - write on tempfile has occurred
	s.Require().NoError(werr)
	s.Equal(int64(8), osFile.cursorPos)
	s.Equal(3, sz)

	_, serr = file.Seek(5, 0) // cursor 5 - in temp file
	s.Equal(int64(5), osFile.cursorPos)
	s.Require().NoError(serr)

	data = make([]byte, 3)
	sz, rerr = file.Read(data)
	s.Require().NoError(rerr)
	s.Equal(int64(8), osFile.cursorPos)
	s.Equal("has", string(data)) // tempFile contents = "has"
	s.Equal(3, sz)

	s.Require().NoError(file.Close()) // moves tempfile containing "has" over original file

	final := make([]byte, 8)
	rd, err := file.Read(final)
	s.Require().NoError(err)
	s.Equal(8, rd)
	s.Equal("mary has", string(final))
	s.Require().NoError(file.Close())

	// if a file exists and we overwrite with a smaller # of text, then it isn't completely overwritten
	//	//somefile.txt contains "the quick brown"
	file, err = s.tmploc.NewFile("test_files/someFile.txt")
	s.Require().NoError(err)

	osFile = file.(*File)

	expectedText = "the quick brown"
	write, werr = file.Write([]byte(expectedText))
	s.Require().NoError(werr, "write error not expected")
	s.Equal(15, write)

	s.Require().NoError(file.Close())

	overwrite, err := file.Write([]byte("hello")) // cursor 5 of tempfile
	s.Require().NoError(err)
	s.Equal(int64(5), osFile.cursorPos)
	s.Equal(5, overwrite)

	data = make([]byte, 5)
	_, serr = file.Seek(0, 0) // cursor 0 of tempfile
	s.Require().NoError(serr)

	_, rerr = file.Read(data) // cursor 5 of tempfile - data: "hello"
	s.Require().NoError(rerr)
	s.Equal("hello", string(data))

	data = make([]byte, 3)
	sought, serr := file.Seek(-3, 2) // cursor 3 from end of tempfile
	s.Require().NoError(serr)
	s.Equal(int64(2), sought) // seek returns position relative to beginning of file

	rd, rerr = file.Read(data) // cursor 0 from end of tempfile - data: "llo"
	s.Require().NoError(rerr)
	s.Equal(3, rd)
	s.Equal("llo", string(data))
	s.Equal(int64(5), osFile.cursorPos)

	_, serr = file.Seek(0, 0)
	s.Require().NoError(serr)
	final = make([]byte, 5)
	rd, err = file.Read(final)
	s.Require().NoError(err)
	s.Equal(5, rd)
	s.Equal("hello", string(final))
	s.Require().NoError(file.Close()) // moves tempfile containing "hello" over somefile.txt
}

func (s *osFileTest) TestCursorErrs() {
	noFile, err := s.tmploc.NewFile("test_files/nonet.txt")
	s.Require().NoError(err)
	data := make([]byte, 10)
	_, err = noFile.Read(data)
	s.Require().Error(err)
	s.Require().NoError(noFile.Close())

	_, err = noFile.Seek(10, 10)
	s.Require().Error(err)

	_, err = noFile.Seek(-10, 2)
	s.Require().Error(err)
	s.Require().NoError(noFile.Close())

	osFile := noFile.(*File)
	osFile.fileOpener = nil
	osFile.useTempFile = false
	b, err := noFile.Write([]byte("blah"))
	s.Require().NoError(err)
	s.Equal(4, b)
	osFile.fileOpener = func(filePath string) (*os.File, error) { return nil, errors.New("bad opener") }
	s.Require().Error(noFile.Close())
}

func (s *osFileTest) TestLastModified() {
	file, err := s.tmploc.NewFile("test_files/test.txt")
	s.Require().NoError(err)

	lastModified, err := file.LastModified()
	s.Require().NoError(err)
	osStats, err := os.Stat(filepath.Join(osLocationPath(s.tmploc), "test_files", "test.txt"))
	s.Require().NoError(err)
	s.NotNil(lastModified)
	s.Equal(osStats.ModTime(), *lastModified)

	noFile, err := s.tmploc.NewFile("test_files/nonexistent.txt")
	s.Require().NoError(err)
	lastModified, err = noFile.LastModified()
	s.Require().Error(err)
	s.Nil(lastModified)
}

func (s *osFileTest) TestName() {
	file, err := s.tmploc.NewFile("test_files/test.txt")
	s.Require().NoError(err)
	s.Equal("test.txt", file.Name())
}

func (s *osFileTest) TestSize() {
	file, err := s.tmploc.NewFile("test_files/test.txt")
	s.Require().NoError(err)

	size, err := file.Size()
	s.Require().NoError(err)

	osStats, err := os.Stat(filepath.Join(osLocationPath(s.tmploc), "test_files", "test.txt"))
	s.Require().NoError(err)
	s.NotNil(size)
	s.Equal(osStats.Size(), int64(size))

	noFile, err := s.tmploc.NewFile("test_files/nonexistent.txt")
	s.Require().NoError(err)
	size, err = noFile.Size()
	s.Require().Error(err)
	s.Zero(size)
}

func (s *osFileTest) TestPath() {
	file, err := s.tmploc.NewFile("test_files/test.txt")
	s.Require().NoError(err)
	s.Equal(path.Join(file.Location().Path(), file.Name()), file.Path())
}

func (s *osFileTest) TestURI() {
	file, err := s.tmploc.NewFile("some/file/test.txt")
	s.Require().NoError(err)
	// path.Join (not filepath.Join) is intentional: URIs always use forward slashes,
	// and VFS Path() returns forward-slash paths on all platforms.
	expected := "file://" + path.Join(s.tmploc.Path(), "some/file/test.txt")
	s.Equal(expected, file.URI(), "%s does not match %s", file.URI(), expected)
}

func (s *osFileTest) TestStringer() {
	file, err := s.tmploc.NewFile("some/file/test.txt")
	s.Require().NoError(err)
	expected := "file://" + path.Join(s.tmploc.Path(), "some/file/test.txt")
	s.Equal(expected, file.String())
}

func (s *osFileTest) TestNewLocationDoesNotModifyFileLocation() {
	file, err := s.tmploc.NewFile("chdTest.txt")
	s.Require().NoError(err)
	loc := file.Location()
	original := loc.Path()

	newLoc, err := loc.NewLocation("someDir/")
	s.Require().NoError(err)
	s.Equal(original+"someDir/", newLoc.Path())
	s.Equal(original, loc.Path(), "the original location should be unchanged")
	s.Equal(original, file.Location().Path(), "the file's location should be unchanged")
}

func (s *osFileTest) TestWithTempDir() {
	customTempDir := filepath.Join(s.T().TempDir(), "custom_temp")

	fs := NewFileSystem(WithTempDir{TempDir: customTempDir})
	dir := s.T().TempDir()
	dir = utils.EnsureTrailingSlash(dir)

	file, err := fs.NewFile("", filepath.Join(dir, "tempdir_test.txt"))
	s.Require().NoError(err)

	_, err = file.Write([]byte("test content"))
	s.Require().NoError(err)

	// Verify temp file was created in the custom directory
	osFile := file.(*File)
	s.Require().NotNil(osFile.tempFile, "temp file should exist during write")
	s.Equal(customTempDir, filepath.Dir(osFile.tempFile.Name()),
		"temp file should be in the custom temp directory")

	s.Require().NoError(file.Close())

	data := make([]byte, 12)
	_, err = file.Read(data)
	s.Require().NoError(err)
	s.Equal("test content", string(data))
	s.Require().NoError(file.Close())
}

func (s *osFileTest) TestSelectTempDir_DefaultSameDevice() {
	dir := s.T().TempDir()
	file, err := s.fileSystem.NewFile("", filepath.Join(dir, "test.txt"))
	s.Require().NoError(err)

	osFile := file.(*File)
	tempDir, err := osFile.selectTempDir(osFilePath(file))
	s.Require().NoError(err)

	// Should pick os.TempDir() since it's on the same device as the test dir
	same, err := areSameVolumeOrDevice(tempDir, dir)
	s.Require().NoError(err)
	s.True(same, "selected temp dir should be on the same device as the target")
}

func (s *osFileTest) TestSelectTempDir_CustomOverridesDefault() {
	customDir := filepath.Join(s.T().TempDir(), "override")

	file, err := s.fileSystem.NewFile("", filepath.Join(s.T().TempDir(), "test.txt"))
	s.Require().NoError(err)

	osFile := file.(*File)
	osFile.tempDir = customDir

	tempDir, err := osFile.selectTempDir(osFilePath(file))
	s.Require().NoError(err)
	s.Equal(customDir, tempDir)

	info, err := os.Stat(customDir)
	s.Require().NoError(err)
	s.True(info.IsDir(), "custom temp dir should have been created")
}

func (s *osFileTest) TestAreSameVolumeOrDevice() {
	dir1 := s.T().TempDir()
	dir2 := s.T().TempDir()

	same, err := areSameVolumeOrDevice(dir1, dir2)
	s.Require().NoError(err)
	s.True(same, "two temp dirs should be on the same device")

	same, err = areSameVolumeOrDevice(dir1, dir1)
	s.Require().NoError(err)
	s.True(same, "same path should be same device")
}

const readOnlyContent = "hello world"

// newReadOnlyFile creates a 0400 file under readonly/ in the test location and returns it.
func (s *osFileTest) newReadOnlyFile(name string) vfs.File {
	f, err := s.tmploc.NewFile(path.Join("readonly", name))
	s.Require().NoError(err)
	s.Require().NoError(os.MkdirAll(filepath.Dir(osFilePath(f.(*File))), 0750))
	s.Require().NoError(os.WriteFile(osFilePath(f.(*File)), []byte(readOnlyContent), 0400))
	return f
}

func (s *osFileTest) TestReadOnlyFile() {
	if os.Geteuid() == 0 {
		s.T().Skip("permission checks are bypassed when running as root")
	}

	const original = readOnlyContent
	tests := []struct {
		name          string
		fileName      string
		run           func(f vfs.File) (string, error)
		expected      string
		skipOnWindows bool
	}{
		{
			name:     "Read",
			fileName: "read.txt",
			run: func(f vfs.File) (string, error) {
				b, err := io.ReadAll(f)
				return string(b), err
			},
			expected: original,
		},
		{
			name:     "Seek then read",
			fileName: "seek.txt",
			run: func(f vfs.File) (string, error) {
				if _, err := f.Seek(6, io.SeekStart); err != nil {
					return "", err
				}
				b, err := io.ReadAll(f)
				return string(b), err
			},
			expected: "world",
		},
		{
			name:     "Copy to another file",
			fileName: "copy.txt",
			run: func(f vfs.File) (string, error) {
				dst, err := s.tmploc.NewFile("readonly/copy_dst.txt")
				if err != nil {
					return "", err
				}
				if err := f.CopyToFile(dst); err != nil {
					return "", err
				}
				b, err := os.ReadFile(osFilePath(dst.(*File)))
				return string(b), err
			},
			expected: original,
		},
		{
			name:     "Copy to location",
			fileName: "copyloc.txt",
			run: func(f vfs.File) (string, error) {
				loc, err := s.tmploc.NewLocation("readonly/copyloc_dst/")
				if err != nil {
					return "", err
				}
				dst, err := f.CopyToLocation(loc)
				if err != nil {
					return "", err
				}
				b, err := os.ReadFile(osFilePath(dst.(*File)))
				return string(b), err
			},
			expected: original,
		},
		{
			name:     "Write, close replaces the file without a prior read or seek",
			fileName: "overwrite.txt",
			run: func(f vfs.File) (string, error) {
				if _, err := f.Write([]byte("replaced")); err != nil {
					return "", err
				}
				if err := f.Close(); err != nil {
					return "", err
				}
				b, err := os.ReadFile(osFilePath(f.(*File)))
				return string(b), err
			},
			expected: "replaced",
			// Windows refuses to rename over a file carrying the read-only attribute.
			skipOnWindows: true,
		},
		{
			name:     "Seek, write, close replaces the file via temp file and rename",
			fileName: "edit.txt",
			run: func(f vfs.File) (string, error) {
				if _, err := f.Seek(6, io.SeekStart); err != nil {
					return "", err
				}
				if _, err := f.Write([]byte("there")); err != nil {
					return "", err
				}
				if err := f.Close(); err != nil {
					return "", err
				}
				b, err := os.ReadFile(osFilePath(f.(*File)))
				return string(b), err
			},
			expected: "hello there",
			// Windows refuses to rename over a file carrying the read-only attribute.
			skipOnWindows: true,
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			if tt.skipOnWindows && runtime.GOOS == "windows" {
				s.T().Skip("read-only attribute blocks replacing the file on Windows")
			}
			f := s.newReadOnlyFile(tt.fileName)
			got, err := tt.run(f)
			s.Require().NoError(err)
			s.Equal(tt.expected, got)
			s.Require().NoError(f.Close())
		})
	}
}

func (s *osFileTest) TestReadOnlyFileEdgeCases() {
	if os.Geteuid() == 0 {
		s.T().Skip("permission checks are bypassed when running as root")
	}

	s.Run("Reading a missing file still errors and does not create it", func() {
		f, err := s.tmploc.NewFile("readonly/missing.txt")
		s.Require().NoError(err)
		_, err = io.ReadAll(f)
		s.Require().Error(err)
		exists, err := f.Exists()
		s.Require().NoError(err)
		s.False(exists)
		s.Require().NoError(f.Close())
	})

	s.Run("Read does not change the file mode or contents", func() {
		f := s.newReadOnlyFile("unchanged.txt")
		// Windows reports read-only files as 0444 rather than 0400, so compare against the actual mode.
		before, err := os.Stat(osFilePath(f.(*File)))
		s.Require().NoError(err)

		_, err = io.ReadAll(f)
		s.Require().NoError(err)
		s.Require().NoError(f.Close())

		after, err := os.Stat(osFilePath(f.(*File)))
		s.Require().NoError(err)
		s.Equal(before.Mode().Perm(), after.Mode().Perm())
		s.Zero(after.Mode().Perm()&0o222, "file must remain non-writable")
		b, err := os.ReadFile(osFilePath(f.(*File)))
		s.Require().NoError(err)
		s.Equal(readOnlyContent, string(b))
	})

	s.Run("Replacing a read-only file leaves no temp file behind", func() {
		if runtime.GOOS == "windows" {
			s.T().Skip("read-only attribute blocks replacing the file on Windows")
		}
		tempDir := s.T().TempDir()
		f := s.newReadOnlyFile("notemp.txt")
		f.(*File).tempDir = tempDir
		_, err := f.Write([]byte("replaced"))
		s.Require().NoError(err)
		s.Require().NoError(f.Close())
		entries, err := os.ReadDir(tempDir)
		s.Require().NoError(err)
		s.Empty(entries)
	})
}

func TestOSFile(t *testing.T) {
	suite.Run(t, new(osFileTest))
	_ = os.Remove("test_files/new.txt")
}

/*
Setup TEST FILES
*/
func setupTestFiles(baseLoc vfs.Location) {
	// setup "test_files" dir
	createDir(baseLoc, "test_files")

	// setup "test_files/test.txt"
	writeStringFile(baseLoc, "test_files/empty.txt", ``)

	// setup "test_files/test.txt"
	writeStringFile(baseLoc, "test_files/prefix-file.txt", `hello, Dave`)

	// setup "test_files/test.txt"
	writeStringFile(baseLoc, "test_files/test.txt", `hello world`)

	// setup "test_files/subdir" dir
	createDir(baseLoc, "test_files/subdir")

	// setup "test_files/subdir/test.txt"
	writeStringFile(baseLoc, "test_files/subdir/test.txt", `hello world too`)
}

func createDir(baseLoc vfs.Location, dirname string) {
	dir := filepath.Join(osLocationPath(baseLoc), filepath.FromSlash(dirname))
	perm := os.FileMode(0755)
	err := os.Mkdir(dir, perm)
	if err != nil {
		panic(err)
	}
}

func writeStringFile(baseLoc vfs.Location, filename, data string) {
	file := filepath.Join(osLocationPath(baseLoc), filepath.FromSlash(filename))
	f, err := os.Create(file) //nolint:gosec
	if err != nil {
		panic(err)
	}
	_, err = f.WriteString(data)
	if err != nil {
		panic(err)
	}
	err = f.Close()
	if err != nil {
		panic(err)
	}
}
