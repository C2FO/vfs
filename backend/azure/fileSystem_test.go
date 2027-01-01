package azure

import (
	"errors"
	"sync"
	"testing"

	"github.com/stretchr/testify/suite"

	"github.com/c2fo/vfs/v7"
	"github.com/c2fo/vfs/v7/backend/azure/mocks"
	"github.com/c2fo/vfs/v7/utils"
)

type FileSystemTestSuite struct {
	suite.Suite
}

func (s *FileSystemTestSuite) TestVFSFileSystemImplementor() {
	fs := FileSystem{}
	s.Implements((*vfs.FileSystem)(nil), &fs, "Does not implement the vfs.FileSystem interface")
}

func (s *FileSystemTestSuite) TestNewFile() {
	fs := NewFileSystem()
	file, err := fs.NewFile("", "")
	s.Require().ErrorIs(err, errContainerAndPathRequired)
	s.Nil(file)

	fs = NewFileSystem()
	file, err = fs.NewFile("temp", "")
	s.Require().ErrorIs(err, errContainerAndPathRequired)
	s.Nil(file)

	fs = NewFileSystem()
	file, err = fs.NewFile("", "/blah/blah.txt")
	s.Require().ErrorIs(err, errContainerAndPathRequired)
	s.Nil(file)

	fs = NewFileSystem()
	file, err = fs.NewFile("temp", "blah/blah.txt")
	s.Require().ErrorIs(err, utils.ErrBadAbsFilePath, "the path is invalid so we expect an error")
	s.Nil(file, "Since an error was returned we expect a nil file to be returned")

	fs = NewFileSystem()
	file, err = fs.NewFile("temp", "/foo/bar/test.txt")
	s.Require().NoError(err, "The file path and volume are valid so we expect no errors")
	s.NotNil(file, "No error was returned so we expect to get a non-nil file struct")
	s.Equal("az://temp/foo/bar/test.txt", file.String())
}

func (s *FileSystemTestSuite) TestNewFile_NilReceiver() {
	var fs *FileSystem
	file, err := fs.NewFile("temp", "/foo/bar/test.txt")
	s.Require().ErrorIs(err, errFileSystemRequired, "the receiver pointer is nil so we would receive an error")
	s.Nil(file, "Since there was an error we expect a nil file to be returned")
}

func (s *FileSystemTestSuite) TestNewLocation() {
	fs := NewFileSystem()
	loc, err := fs.NewLocation("", "")
	s.Require().Error(err, "volume and path are required")
	s.Nil(loc, "volume and path are required")

	fs = NewFileSystem()
	loc, err = fs.NewLocation("", "/foo/bar/")
	s.Require().Error(err, "volume and path are required")
	s.Nil(loc, "volume and path are required")

	fs = NewFileSystem()
	loc, err = fs.NewLocation("temp", "")
	s.Require().Error(err, "volume and path are required")
	s.Nil(loc, "volume and path are required")

	fs = NewFileSystem()
	loc, err = fs.NewLocation("temp", "foo/bar/")
	s.Require().ErrorIs(err, utils.ErrBadAbsLocationPath,
		"The path does not start with a slash and therefore not an absolute path so we expect an error")
	s.Nil(loc, "Since an error was returned the location is nil")

	fs = NewFileSystem()
	loc, err = fs.NewLocation("temp", "/foo/bar")
	s.Require().ErrorIs(err, utils.ErrBadAbsLocationPath,
		"The path does not end with a slash and therefore not an absolute path so we expect an error")
	s.Nil(loc, "Since an error was returned the location is nil")

	fs = NewFileSystem()
	loc, err = fs.NewLocation("temp", "/foo/bar/")
	s.Require().NoError(err, "the path is valid so we expect no error")
	s.NotNil(loc, "Since there was no error we expect a non-nil location")
	s.Equal("az://temp/foo/bar/", loc.String())

	fs = NewFileSystem()
	loc, err = fs.NewLocation("temp", "/path/../to/")
	s.Require().NoError(err, "the path is valid so we expect no error")
	s.NotNil(loc, "Since there was no error we expect a non-nil location")
	s.Equal("az://temp/to/", loc.String())

	fs = NewFileSystem()
	loc, err = fs.NewLocation("temp", "/path/./to/")
	s.Require().NoError(err, "the path is valid so we expect no error")
	s.NotNil(loc, "Since there was no error we expect a non-nil location")
	s.Equal("az://temp/path/to/", loc.String())
}

func (s *FileSystemTestSuite) TestNewLocation_NilReceiver() {
	var fs *FileSystem
	loc, err := fs.NewLocation("temp", "/foo/bar/")
	s.Require().ErrorIs(err, errFileSystemRequired, "The receiver pointer on the function call is nil so we should get an error")
	s.Nil(loc, "The call returned an error so the location should be nil")
}

func (s *FileSystemTestSuite) TestName() {
	fs := FileSystem{}
	s.Equal("azure", fs.Name())
}

func (s *FileSystemTestSuite) TestScheme() {
	fs := FileSystem{}
	s.Equal("az", fs.Scheme())
}

func (s *FileSystemTestSuite) TestRetry() {
	doNothing := func() error {
		return nil
	}

	errorRetry := func(wrapped func() error) error {
		return errors.New("i always error")
	}

	fs := NewFileSystem()
	retryFn := fs.Retry()
	s.NotNil(retryFn)
	err := retryFn(doNothing)
	s.Require().NoError(err, "The default retry function just calls the passed func")

	fs = NewFileSystem(WithOptions(Options{RetryFunc: errorRetry}))
	retryFn = fs.Retry()
	err = retryFn(doNothing)
	s.Require().EqualError(err, "i always error", "This implementation should use the retry function from the options which always errors")
}

func (s *FileSystemTestSuite) TestNewFileSystem() {
	fs := NewFileSystem()
	s.NotNil(fs, "Should return a non-nil pointer to the new file system")

	// test with options
	newFS := NewFileSystem(WithOptions(Options{AccountName: "bobby"}))
	s.NotNil(newFS, "Should return a new fileSystem for azure")
	s.Equal("bobby", newFS.options.AccountName, "Should set account name to bobby")

	// test with client
	azureMock := mocks.NewClient(s.T())
	newFS = NewFileSystem(WithClient(azureMock))
	s.NotNil(newFS, "Should return a new fileSystem for azure")
	s.Equal(azureMock, newFS.client, "Should set client to azureMock")
}

func (s *FileSystemTestSuite) TestWithOptions() {
	fs := NewFileSystem().WithOptions(Options{AccountName: "foo-account"})
	s.NotNil(fs, "Should return the modified FileSystem struct")
	s.Equal("foo-account", fs.options.AccountName)

	fs = NewFileSystem().WithOptions("Not Azure Options...")
	s.Empty(fs.options.AccountName)
}

func (s *FileSystemTestSuite) TestClient() {
	fs := NewFileSystem().WithClient(mocks.NewClient(s.T()))
	s.NotNil(fs.Client())

	fs = NewFileSystem()
	s.NotNil(fs.Client())
}

func (s *FileSystemTestSuite) TestClient_concurrentFirstUse() {
	fs := NewFileSystem()
	clients := make([]Client, 10)

	var wg sync.WaitGroup
	for i := range clients {
		wg.Go(func() {
			client, err := fs.Client()
			s.NoError(err)
			clients[i] = client
		})
	}
	wg.Wait()

	for _, client := range clients {
		s.Same(clients[0], client, "every caller should share one client")
	}
}

func TestAzureFileSystem(t *testing.T) {
	suite.Run(t, new(FileSystemTestSuite))
}
