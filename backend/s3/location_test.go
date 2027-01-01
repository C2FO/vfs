package s3

import (
	"errors"
	"path"
	"regexp"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/suite"

	"github.com/c2fo/vfs/v7/backend/s3/mocks"
	"github.com/c2fo/vfs/v7/options/delete"
	"github.com/c2fo/vfs/v7/utils"
	"github.com/c2fo/vfs/v7/utils/authority"
)

type locationTestSuite struct {
	suite.Suite
	fs        *FileSystem
	s3cliMock *mocks.Client
}

func (lt *locationTestSuite) SetupTest() {
	lt.s3cliMock = mocks.NewClient(lt.T())
	lt.fs = &FileSystem{client: lt.s3cliMock}
}

func (lt *locationTestSuite) TestList() {
	expectedFileList := []string{"file.txt", "file2.txt"}
	keyListFromAPI := []string{"dir1/file.txt", "dir1/file2.txt"}
	bucket := "bucket"
	locPath := "/dir1/"
	prefix := "dir1/"
	delimiter := "/"
	isTruncated := false
	lt.s3cliMock.EXPECT().ListObjects(matchContext, &s3.ListObjectsInput{
		Bucket:    &bucket,
		Prefix:    &prefix,
		Delimiter: &delimiter,
	}).Return(&s3.ListObjectsOutput{
		Contents:    convertKeysToS3Objects(keyListFromAPI),
		IsTruncated: &isTruncated,
		Prefix:      &prefix,
	}, nil).Once()

	loc, err := lt.fs.NewLocation(bucket, locPath)
	lt.Require().NoError(err)
	fileList, err := loc.List()
	lt.Require().NoError(err, "Shouldn't return an error when successfully returning list.")
	lt.Len(fileList, len(expectedFileList), "Should return the expected number of files.")
	for _, fileKey := range fileList {
		lt.Contains(expectedFileList, fileKey, "All returned keys should be in expected file list.")
	}
}

func (lt *locationTestSuite) TestList_pagedCall() {
	firstKeyList := []string{"dir1/file.txt", "dir1/file2.txt"}
	firstCallOutputMarker := firstKeyList[len(firstKeyList)-1]
	secondKeyList := []string{"dir1/file3.txt", "dir1/file4.txt"}
	expectedFileList := []string{"file.txt", "file2.txt", "file3.txt", "file4.txt"}
	bucket := "bucket"
	locPath := "/dir1/"
	prefix := "dir1/"
	delimiter := "/"
	isTruncatedTrue := true
	isTruncatedFalse := false
	lt.s3cliMock.EXPECT().ListObjects(matchContext, &s3.ListObjectsInput{
		Bucket:    &bucket,
		Prefix:    &prefix,
		Delimiter: &delimiter,
	}).Return(&s3.ListObjectsOutput{
		Contents:    convertKeysToS3Objects(firstKeyList),
		IsTruncated: &isTruncatedTrue,
		NextMarker:  &firstCallOutputMarker,
		Prefix:      &prefix,
	}, nil).Once()

	lt.s3cliMock.EXPECT().ListObjects(matchContext, &s3.ListObjectsInput{
		Bucket:    &bucket,
		Prefix:    &prefix,
		Delimiter: &delimiter,
		Marker:    &firstCallOutputMarker,
	}).Return(&s3.ListObjectsOutput{
		Contents:    convertKeysToS3Objects(secondKeyList),
		IsTruncated: &isTruncatedFalse,
		Prefix:      &prefix,
	}, nil).Once()

	loc, err := lt.fs.NewLocation(bucket, locPath)
	lt.Require().NoError(err)
	fileList, err := loc.List()
	lt.Require().NoError(err, "Shouldn't return an error when successfully returning list.")
	lt.Len(fileList, len(expectedFileList), "Should return the expected number of files.")
	for _, expectedKey := range expectedFileList {
		lt.Contains(fileList, expectedKey, "All returned keys should be in expected file list.")
	}
}

// TestList_nativeListObjectsV2 covers the path where the client implements ListObjectsV2 itself,
// so no adapter sits between the location and the client. The other list tests inject a Client
// without ListObjectsV2 and therefore exercise the adapter.
func (lt *locationTestSuite) TestList_nativeListObjectsV2() {
	expectedFileList := []string{"file.txt", "file2.txt"}
	keyListFromAPI := []string{"dir1/file.txt", "dir1/file2.txt"}
	bucket := "bucket"
	prefix := "dir1/"
	delimiter := "/"

	client := newSDKStyleClient(lt.T())
	client.v2.EXPECT().ListObjectsV2(matchContext, &s3.ListObjectsV2Input{
		Bucket:    &bucket,
		Prefix:    &prefix,
		Delimiter: &delimiter,
	}).Return(&s3.ListObjectsV2Output{
		Contents:    convertKeysToS3Objects(keyListFromAPI),
		IsTruncated: aws.Bool(false),
		Prefix:      &prefix,
	}, nil).Once()

	loc, err := (&FileSystem{client: client}).NewLocation(bucket, "/dir1/")
	lt.Require().NoError(err)

	fileList, err := loc.List()
	lt.Require().NoError(err, "Shouldn't return an error when successfully returning list.")
	lt.ElementsMatch(expectedFileList, fileList, "Should return the expected files.")
}

// TestList_truncatedWithoutToken guards against the pagination loop reissuing an identical request
// forever when a response claims truncation but gives nothing to resume from.
func (lt *locationTestSuite) TestList_truncatedWithoutToken() {
	bucket := "bucket"
	prefix := "dir1/"
	delimiter := "/"

	client := newSDKStyleClient(lt.T())
	client.v2.EXPECT().ListObjectsV2(matchContext, &s3.ListObjectsV2Input{
		Bucket:    &bucket,
		Prefix:    &prefix,
		Delimiter: &delimiter,
	}).Return(&s3.ListObjectsV2Output{
		Contents:    convertKeysToS3Objects([]string{"dir1/file.txt"}),
		IsTruncated: aws.Bool(true),
	}, nil).Once()

	loc, err := (&FileSystem{client: client}).NewLocation(bucket, "/dir1/")
	lt.Require().NoError(err)

	fileList, err := loc.List()
	lt.Require().ErrorIs(err, errTruncatedWithoutToken)
	lt.Empty(fileList)
}

// TestList_listObjectsV2Error guards against a lost or altered error when ListObjectsV2 itself
// fails, whether on the first page or a later one.
func (lt *locationTestSuite) TestList_listObjectsV2Error() {
	bucket := "bucket"
	prefix := "dir1/"
	delimiter := "/"
	apiErr := errors.New("some s3 error")

	lt.Run("error on the first page", func() {
		client := newSDKStyleClient(lt.T())
		client.v2.EXPECT().ListObjectsV2(matchContext, &s3.ListObjectsV2Input{
			Bucket:    &bucket,
			Prefix:    &prefix,
			Delimiter: &delimiter,
		}).Return(nil, apiErr).Once()

		loc, err := (&FileSystem{client: client}).NewLocation(bucket, "/dir1/")
		lt.Require().NoError(err)

		fileList, err := loc.List()
		lt.Require().ErrorIs(err, apiErr)
		lt.Empty(fileList)
	})

	lt.Run("error on a later page", func() {
		continuationToken := "page-2-token"

		client := newSDKStyleClient(lt.T())
		client.v2.EXPECT().ListObjectsV2(matchContext, &s3.ListObjectsV2Input{
			Bucket:    &bucket,
			Prefix:    &prefix,
			Delimiter: &delimiter,
		}).Return(&s3.ListObjectsV2Output{
			Contents:              convertKeysToS3Objects([]string{"dir1/file.txt"}),
			IsTruncated:           aws.Bool(true),
			NextContinuationToken: &continuationToken,
		}, nil).Once()
		client.v2.EXPECT().ListObjectsV2(matchContext, &s3.ListObjectsV2Input{
			Bucket:            &bucket,
			Prefix:            &prefix,
			Delimiter:         &delimiter,
			ContinuationToken: &continuationToken,
		}).Return(nil, apiErr).Once()

		loc, err := (&FileSystem{client: client}).NewLocation(bucket, "/dir1/")
		lt.Require().NoError(err)

		fileList, err := loc.List()
		lt.Require().ErrorIs(err, apiErr)
		lt.Empty(fileList, "keys gathered from the successful first page must not be returned alongside the error")
	})
}

func (lt *locationTestSuite) TestListByPrefix() {
	expectedFileList := []string{"file1.txt", "file2.txt"}
	keyListFromAPI := []string{"dir1/file1.txt", "dir1/file2.txt"}
	bucket := "bucket"
	locPath := "/dir1/"
	prefix := "fil"
	apiCallPrefix := utils.RemoveLeadingSlash(path.Join(locPath, prefix))
	delimiter := "/"
	isTruncated := false
	lt.s3cliMock.EXPECT().ListObjects(matchContext, &s3.ListObjectsInput{
		Bucket:    &bucket,
		Prefix:    &apiCallPrefix,
		Delimiter: &delimiter,
	}).Return(&s3.ListObjectsOutput{
		Contents:    convertKeysToS3Objects(keyListFromAPI),
		IsTruncated: &isTruncated,
		Prefix:      &apiCallPrefix,
	}, nil).Once()
	loc, err := lt.fs.NewLocation(bucket, locPath)
	lt.Require().NoError(err)
	fileList, err := loc.ListByPrefix(prefix)
	lt.Require().NoError(err, "Shouldn't return an error when successfully returning list.")
	lt.Len(fileList, len(expectedFileList), "Should return expected number of file keys.")
	for _, fileKey := range fileList {
		lt.Contains(expectedFileList, fileKey, "All returned keys should be in the expected list.")
	}
}

func (lt *locationTestSuite) TestListByRegex() {
	expectedFileList := []string{"file1.txt", "file2.txt"}
	keysReturnedFromAPI := []string{"file1.txt", "file2.txt", "file3.png", "file4.jpg"}
	bucket := "bucket"
	locPath := "/blah/"
	prefix := "blah/"
	delimiter := "/"
	isTruncated := false
	lt.s3cliMock.EXPECT().ListObjects(matchContext, &s3.ListObjectsInput{
		Bucket:    &bucket,
		Prefix:    &prefix,
		Delimiter: &delimiter,
	}).Return(&s3.ListObjectsOutput{
		Contents:    convertKeysToS3Objects(keysReturnedFromAPI),
		IsTruncated: &isTruncated,
		Prefix:      &prefix,
	}, nil).Once()
	loc, err := lt.fs.NewLocation(bucket, locPath)
	lt.Require().NoError(err)
	fileTypeRegex := regexp.MustCompile("txt$")

	fileList, err := loc.ListByRegex(fileTypeRegex)
	lt.Require().NoError(err, "Shouldn't return an error on successful call to ListByRegex")
	lt.Len(fileList, len(expectedFileList), "Should return expected number of file keys.")
	for _, fileKey := range fileList {
		lt.Contains(expectedFileList, fileKey, "All returned keys should be in the expected list.")
	}
}

//nolint:staticcheck // deprecated method test
func (lt *locationTestSuite) TestVolume() {
	bucket := "bucket"
	loc, err := lt.fs.NewLocation(bucket, "/")
	lt.Require().NoError(err)
	lt.Equal(bucket, loc.Volume(), "Volume() should return the bucket name on location.")
}

func (lt *locationTestSuite) TestPath() {
	loc, err := lt.fs.NewLocation("bucket", "/path/")
	lt.Require().NoError(err)
	lt.Equal("/path/", loc.Path(), "Path() should return the path on location.")

	loc2, err2 := lt.fs.NewLocation("bucket", "/path/../newpath/")
	lt.Require().NoError(err2)
	lt.Equal("/newpath/", loc2.Path(), "Path() should return the path on location.")

	loc3, err3 := lt.fs.NewLocation("bucket", "/path/./to/")
	lt.Require().NoError(err3)
	lt.Equal("/path/to/", loc3.Path(), "Path() should return the path on location.")
}

func (lt *locationTestSuite) TestNewFile() {
	loc, err := lt.fs.NewLocation("bucket", "/some/path/to/")
	lt.Require().NoError(err)
	lt.Equal("/some/path/to/", loc.Path(), "Path() should return the path on location.")

	newfile, _ := loc.NewFile("a/file.txt")
	lt.Equal("/some/path/to/a/file.txt", newfile.Path(), "NewFile relative path works")

	newrelfile, _ := loc.NewFile("../../where/file.txt")
	lt.Equal("/some/where/file.txt", newrelfile.Path(), "Newfile relative dot path works")

	// test nil pointer
	var nilLoc *Location
	_, err = nilLoc.NewFile("/path/to/file.txt")
	lt.Require().ErrorIs(err, errLocationRequired, "errors returned by NewFile")

	// test empty path error
	_, err = loc.NewFile("")
	lt.Require().ErrorIs(err, errPathRequired, "errors returned by NewFile")

	// test validation error
	_, err = loc.NewFile("/absolute/path/to/file.txt")
	lt.Require().ErrorIs(err, utils.ErrBadRelFilePath, "errors returned by NewLocation")

	// new tests for location update
	lt.Run("new file with relative path updates location", func() {
		newFile, err := loc.NewFile("../newfile.txt")
		lt.Require().NoError(err)
		lt.Equal("/some/path/newfile.txt", newFile.Path(), "NewFile with relative path should update location correctly")
		lt.Equal("/some/path/", newFile.Location().Path(), "NewFile with relative path should update location correctly")
	})

	lt.Run("new file with relative path to root", func() {
		newFile, err := loc.NewFile("../../../../newrootfile.txt")
		lt.Require().NoError(err)
		lt.Equal("/newrootfile.txt", newFile.Path(), "NewFile with relative path to root should update location correctly")
		lt.Equal("/", newFile.Location().Path(), "NewFile with relative path to root should update location correctly")
	})
}

func (lt *locationTestSuite) TestExists_true() {
	bucket := "foo"
	lt.s3cliMock.EXPECT().HeadBucket(matchContext, &s3.HeadBucketInput{
		Bucket: &bucket,
	}).Return(&s3.HeadBucketOutput{}, nil).Once()
	loc, err := lt.fs.NewLocation(bucket, "/")
	lt.Require().NoError(err)
	exists, err := loc.Exists()
	lt.Require().NoError(err, "No error expected from Exists")
	lt.True(exists, "Call to Exists expected to return true.")
}

func (lt *locationTestSuite) TestExists_false() {
	bucket := "foo"
	lt.s3cliMock.EXPECT().HeadBucket(matchContext, &s3.HeadBucketInput{
		Bucket: &bucket,
	}).Return(nil, &types.NotFound{}).Once()
	loc, err := lt.fs.NewLocation(bucket, "/")
	lt.Require().NoError(err)
	exists, err := loc.Exists()
	lt.Require().NoError(err, "No error expected from Exists")
	lt.False(exists, "Call to Exists expected to return true.")
}

func (lt *locationTestSuite) TestChangeDir() {
	// test nil Location
	var nilLoc *Location
	err := nilLoc.ChangeDir("path/to/")
	lt.Require().ErrorIsf(err, errLocationRequired, "error expected for nil location")

	auth, err := authority.NewAuthority("bucket")
	lt.Require().NoError(err)
	loc := &Location{fileSystem: lt.fs, prefix: "/", authority: auth}

	err1 := loc.ChangeDir("../")
	lt.Require().NoError(err1, "no error expected")
	lt.Equal("/", loc.Path())

	err2 := loc.ChangeDir("hello/")
	lt.Require().NoError(err2, "no error expected")
	lt.Equal("/hello/", loc.Path())

	err3 := loc.ChangeDir("../.././../")
	lt.Require().NoError(err3, "no error expected")
	lt.Equal("/", loc.Path())

	err4 := loc.ChangeDir("here/is/a/path/")
	lt.Require().NoError(err4, "no error expected")
	lt.Equal("/here/is/a/path/", loc.Path())

	err5 := loc.ChangeDir("../")
	lt.Require().NoError(err5, "no error expected")
	lt.Equal("/here/is/a/", loc.Path())
}

func (lt *locationTestSuite) TestNewLocation() {
	loc, err := lt.fs.NewLocation("bucket", "/old/")
	lt.Require().NoError(err)
	newLoc, err := loc.NewLocation("new/path/")
	lt.Require().NoError(err, "No error from successful call to NewLocation")
	lt.Equal("/old/new/path/", newLoc.Path(), "New location should have correct path set")
	lt.Equal("/old/", loc.Path(), "Ensure original path is unchanged.")

	newRelLoc, err := newLoc.NewLocation("../../some/path/")
	lt.Require().NoError(err)
	lt.Equal("/old/some/path/", newRelLoc.Path(), "NewLocation works with rel dot paths")

	// test nil pointer
	var nilLoc *Location
	_, err = nilLoc.NewLocation("/path/to/")
	lt.Require().ErrorIs(err, errLocationRequired, "errors returned by NewLocation")

	// test empty path error
	_, err = loc.NewLocation("")
	lt.Require().ErrorIs(err, errPathRequired, "errors returned by NewLocation")

	// test validation error
	_, err = loc.NewLocation("/absolute/path/to/")
	lt.Require().ErrorIs(err, utils.ErrBadRelLocationPath, "errors returned by NewLocation")
}

func (lt *locationTestSuite) TestStringURI() {
	auth, err := authority.NewAuthority("mybucket")
	lt.Require().NoError(err)
	loc := &Location{fileSystem: lt.fs, prefix: "some/path/to/location", authority: auth}
	lt.Equal("s3://mybucket/some/path/to/location/", loc.String(), "uri is returned")
}

func (lt *locationTestSuite) TestDeleteFile() {
	lt.s3cliMock.EXPECT().DeleteObject(matchContext, mock.IsType((*s3.DeleteObjectInput)(nil))).Return(&s3.DeleteObjectOutput{}, nil)
	loc, err := lt.fs.NewLocation("bucket", "/old/")
	lt.Require().NoError(err)

	err = loc.DeleteFile("filename.txt")
	lt.Require().NoError(err, "Successful delete should not return an error.")
}

func (lt *locationTestSuite) TestDeleteFileWithAllVersionsOption() {
	versOutput := s3.ListObjectVersionsOutput{
		Versions: []types.ObjectVersion{
			{Key: new("old/filename.txt"), VersionId: new("ver1")},
			{Key: new("old/filename.txt"), VersionId: new("ver2")},
		},
	}
	lt.s3cliMock.EXPECT().ListObjectVersions(matchContext, mock.IsType((*s3.ListObjectVersionsInput)(nil))).Return(&versOutput, nil)
	lt.s3cliMock.EXPECT().DeleteObject(matchContext, mock.IsType((*s3.DeleteObjectInput)(nil))).Return(&s3.DeleteObjectOutput{}, nil).Times(3)
	loc, err := lt.fs.NewLocation("bucket", "/old/")
	lt.Require().NoError(err)

	err = loc.DeleteFile("filename.txt", delete.WithAllVersions())
	lt.Require().NoError(err, "Successful delete should not return an error.")
	lt.s3cliMock.AssertExpectations(lt.T())
}

func TestLocation(t *testing.T) {
	suite.Run(t, new(locationTestSuite))
}

/*
Helpers
*/
func convertKeysToS3Objects(keys []string) []types.Object {
	objects := make([]types.Object, len(keys))
	for i, key := range keys {
		objects[i] = types.Object{Key: aws.String(key)}
	}
	return objects
}
