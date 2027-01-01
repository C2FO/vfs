package gs

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"testing"
	"testing/iotest"

	"cloud.google.com/go/storage"
	"github.com/fsouza/fake-gcs-server/fakestorage"
	"github.com/stretchr/testify/suite"
	"google.golang.org/api/iterator"

	"github.com/c2fo/vfs/v7/options/delete"
	"github.com/c2fo/vfs/v7/options/newfile"
	"github.com/c2fo/vfs/v7/utils"
)

type fileTestSuite struct {
	suite.Suite
}

func objectExists(ctx context.Context, bucket *storage.BucketHandle, objectName string) bool {
	objectHandle := bucket.Object(objectName)
	_, err := objectHandle.Attrs(ctx)
	if err != nil {
		if errors.Is(err, storage.ErrObjectNotExist) {
			return false
		}
		panic(err)
	}
	return true
}

func mustReadObject(ctx context.Context, bucket *storage.BucketHandle, objectName string) []byte {
	objectHandle := bucket.Object(objectName)
	reader, err := objectHandle.NewReader(ctx)
	if err != nil {
		panic(err)
	}
	defer func(reader *storage.Reader) {
		err := reader.Close()
		if err != nil {
			panic(err)
		}
	}(reader)
	data, err := io.ReadAll(reader)
	if err != nil {
		panic(err)
	}
	return data
}

func fsFileNameExists(fs *FileSystem, bucketName, objectName string) bool {
	file, err := fs.NewFile(bucketName, "/"+objectName)
	if err != nil {
		panic(err)
	}
	exists, err := file.Exists()
	if err != nil {
		panic(err)
	}
	return exists
}

func fsMustReadFileName(fs *FileSystem, bucketName, objectName string) []byte {
	file, err := fs.NewFile(bucketName, "/"+objectName)
	if err != nil {
		panic(err)
	}
	data, err := io.ReadAll(file)
	if err != nil {
		panic(err)
	}
	return data
}

func (ts *fileTestSuite) TestRead() {
	contents := "hello world!"
	bucketName := "bucki"
	objectName := "some/path/file.txt"
	server := fakestorage.NewServer(
		Objects{
			fakestorage.Object{
				ObjectAttrs: fakestorage.ObjectAttrs{
					BucketName:      bucketName,
					Name:            objectName,
					ContentType:     "text/plain",
					ContentEncoding: "utf8",
				},
				Content: []byte(contents),
			},
		},
	)
	defer server.Stop()
	fs := NewFileSystem(WithClient(server.Client()))

	file, err := fs.NewFile(bucketName, "/"+objectName)
	ts.Require().NoError(err, "Shouldn't fail creating new file")

	localFile := bytes.NewBuffer([]byte{})

	buffer := make([]byte, utils.TouchCopyMinBufferSize)
	_, copyErr := io.CopyBuffer(localFile, file, buffer)
	ts.Require().NoError(copyErr, "no error expected")
	closeErr := file.Close()
	ts.Require().NoError(closeErr, "no error expected")

	ts.Equal(localFile.String(), contents, "Copying an gs file to a buffer should fill buffer with file's contents")
}

// newFileWithEOFReader returns a File for an existing object whose reader returns the final bytes together
// with io.EOF in the same Read call, which io.Reader allows.
func (ts *fileTestSuite) newFileWithEOFReader(contents string) (*FileSystem, *File, func()) {
	bucketName := "bucki"
	objectName := "a.txt"
	server := fakestorage.NewServer(
		Objects{
			fakestorage.Object{
				ObjectAttrs: fakestorage.ObjectAttrs{
					BucketName: bucketName,
					Name:       objectName,
				},
				Content: []byte(contents),
			},
		},
	)
	fs := NewFileSystem(WithClient(server.Client()))

	file, err := fs.NewFile(bucketName, "/"+objectName)
	ts.Require().NoError(err, "Shouldn't fail creating new file")
	gsFile, ok := file.(*File)
	ts.Require().True(ok)
	gsFile.reader = io.NopCloser(iotest.DataErrReader(bytes.NewReader([]byte(contents))))

	return fs, gsFile, server.Stop
}

func (ts *fileTestSuite) TestReadAdvancesCursorWithEOF() {
	tests := []struct {
		name     string
		contents string
	}{
		{name: "short file", contents: "hello"},
		{name: "larger than a single read", contents: string(bytes.Repeat([]byte("0123456789"), 1000))},
		{name: "empty file", contents: ""},
	}

	for _, tt := range tests {
		ts.Run(tt.name, func() {
			_, file, stop := ts.newFileWithEOFReader(tt.contents)
			defer stop()

			got, err := io.ReadAll(file)
			ts.Require().NoError(err)
			ts.Equal(tt.contents, string(got))

			pos, err := file.Seek(0, io.SeekCurrent)
			ts.Require().NoError(err)
			ts.Equal(int64(len(tt.contents)), pos, "position should include bytes returned with io.EOF")
		})
	}
}

func (ts *fileTestSuite) TestWriteAfterReadToEOFAppends() {
	fs, file, stop := ts.newFileWithEOFReader("hello")
	defer stop()

	_, err := io.ReadAll(file)
	ts.Require().NoError(err)

	_, err = file.Write([]byte(" world"))
	ts.Require().NoError(err)
	ts.Require().NoError(file.Close())

	ts.Equal("hello world", string(fsMustReadFileName(fs, "bucki", "a.txt")),
		"a write after reading to EOF should continue at the end of the object")
}

func (ts *fileTestSuite) TestDelete() {
	contents := "hello world!"
	bucketName := "bucki"
	objectName := "some/path/file.txt"
	server := fakestorage.NewServer(
		Objects{
			fakestorage.Object{
				ObjectAttrs: fakestorage.ObjectAttrs{
					BucketName:      bucketName,
					Name:            objectName,
					ContentType:     "text/plain",
					ContentEncoding: "utf8",
				},
				Content: []byte(contents),
			},
		},
	)
	defer server.Stop()
	client := server.Client()
	fs := NewFileSystem(WithClient(client))

	file, err := fs.NewFile(bucketName, "/"+objectName)
	ts.Require().NoError(err, "Shouldn't fail creating new file")

	err = file.Delete()
	ts.Require().NoError(err, "Shouldn't fail deleting the file")

	bucket := client.Bucket(bucketName)
	ts.False(objectExists(ts.T().Context(), bucket, objectName))
}

func (ts *fileTestSuite) TestDeleteError() {
	contents := "hello world!"
	bucketName := "bucki"
	objectName := "some/path/file.txt"
	server := fakestorage.NewServer(
		Objects{
			fakestorage.Object{
				ObjectAttrs: fakestorage.ObjectAttrs{
					BucketName:      bucketName,
					Name:            objectName,
					ContentType:     "text/plain",
					ContentEncoding: "utf8",
				},
				Content: []byte(contents),
			},
		},
	)
	defer server.Stop()
	client := server.Client()
	fs := NewFileSystem(WithClient(client))

	file, err := fs.NewFile(bucketName, "/invalidObject")
	ts.Require().NoError(err, "Shouldn't fail creating new file")

	err = file.Delete()
	ts.Require().Error(err, "Should return an error if gs client had error")
}

func (ts *fileTestSuite) TestDeleteRemoveAllVersions() {
	contents := "hello world!"
	bucketName := "bucki"
	objectName := "some/path/file.txt"
	server := fakestorage.NewServer(
		Objects{
			fakestorage.Object{
				ObjectAttrs: fakestorage.ObjectAttrs{
					BucketName:      bucketName,
					Name:            objectName,
					ContentType:     "text/plain",
					ContentEncoding: "utf8",
				},
				Content: []byte(contents),
			},
		},
	)
	defer server.Stop()
	client := server.Client()
	fs := NewFileSystem(WithClient(client))

	file, err := fs.NewFile(bucketName, "/"+objectName)
	ts.Require().NoError(err, "Shouldn't fail creating new file")

	f := file.(*File)
	handles, err := f.getObjectGenerationHandles()
	ts.Require().NoError(err, "Shouldn't fail getting object generation handles")
	ts.Len(handles, 1)

	err = file.Delete(delete.WithAllVersions())
	ts.Require().NoError(err, "Shouldn't fail deleting the file")

	bucket := client.Bucket(bucketName)
	ts.False(objectExists(ts.T().Context(), bucket, objectName))
	handles, err = f.getObjectGenerationHandles()
	ts.Require().NoError(err, "Shouldn't fail getting object generation handles")
	ts.Nil(handles)
}

func (ts *fileTestSuite) TestDeleteRemoveAllVersionsKeepsPrefixSiblings() {
	bucketName := "bucki"
	objectName := "some/path/a.txt"
	siblings := []string{objectName + ".bak", objectName + "2", objectName + "/child"}

	for _, versioned := range []bool{true, false} {
		ts.Run(fmt.Sprintf("versioned=%t", versioned), func() {
			server := fakestorage.NewServer(Objects{})
			defer server.Stop()
			server.CreateBucketWithOpts(fakestorage.CreateBucketOpts{Name: bucketName, VersioningEnabled: versioned})
			for _, name := range append([]string{objectName}, siblings...) {
				for _, content := range []string{"first", "second"} {
					server.CreateObject(fakestorage.Object{
						ObjectAttrs: fakestorage.ObjectAttrs{BucketName: bucketName, Name: name},
						Content:     []byte(content),
					})
				}
			}

			fs := NewFileSystem(WithClient(server.Client()))
			file, err := fs.NewFile(bucketName, "/"+objectName)
			ts.Require().NoError(err)

			// generations returns every generation per object name under the file's key.
			generations := func() map[string][]int64 {
				found := map[string][]int64{}
				it := server.Client().Bucket(bucketName).
					Objects(ts.T().Context(), &storage.Query{Versions: true, Prefix: objectName})
				for {
					attrs, err := it.Next()
					if errors.Is(err, iterator.Done) {
						return found
					}
					ts.Require().NoError(err)
					found[attrs.Name] = append(found[attrs.Name], attrs.Generation)
				}
			}
			expected := generations()
			ts.Require().NotEmpty(expected[objectName])
			maps.DeleteFunc(expected, func(name string, _ []int64) bool { return name == objectName })

			ts.Require().NoError(file.Delete(delete.WithAllVersions()))

			ts.Equal(expected, generations())
		})
	}
}

func (ts *fileTestSuite) TestDeleteRemoveAllVersionsWithoutLiveObject() {
	bucketName := "bucki"
	objectName := "some/path/file.txt"
	server := fakestorage.NewServer(Objects{})
	defer server.Stop()
	server.CreateBucketWithOpts(fakestorage.CreateBucketOpts{Name: bucketName, VersioningEnabled: true})
	for _, content := range []string{"first", "second"} {
		server.CreateObject(fakestorage.Object{
			ObjectAttrs: fakestorage.ObjectAttrs{BucketName: bucketName, Name: objectName},
			Content:     []byte(content),
		})
	}
	fs := NewFileSystem(WithClient(server.Client()))
	file, err := fs.NewFile(bucketName, "/"+objectName)
	ts.Require().NoError(err)

	ts.Require().NoError(file.Delete())
	handles, err := file.(*File).getObjectGenerationHandles()
	ts.Require().NoError(err)
	ts.Require().NotEmpty(handles, "deleting the live object should leave noncurrent versions behind")

	ts.Require().NoError(file.Delete(delete.WithAllVersions()), "noncurrent versions should be deleted without a live object")
	handles, err = file.(*File).getObjectGenerationHandles()
	ts.Require().NoError(err)
	ts.Empty(handles)

	ts.Require().ErrorIs(file.Delete(delete.WithAllVersions()), storage.ErrObjectNotExist,
		"a file with no live object and no versions is still an error")
}

func (ts *fileTestSuite) TestWrite() {
	contents := "hello world!"
	bucketName := "bucki"
	objectName := "some/path/file.txt"
	server := fakestorage.NewServer(Objects{})
	defer server.Stop()
	fs := NewFileSystem(WithClient(server.Client()))

	file, err := fs.NewFile(bucketName, "/"+objectName)
	ts.Require().NoError(err, "Shouldn't fail creating new file")

	count, err := file.Write([]byte(contents))

	ts.Len(contents, count, "Returned count of bytes written should match number of bytes passed to Write.")
	ts.Require().NoError(err, "Error should be nil when calling Write")
}

func (ts *fileTestSuite) TestSeekThenWrite() {
	// Seek repositions the write cursor, including back to the start. Regression test for
	// https://github.com/C2FO/vfs/issues/365: initWriters used to only copy the existing object into
	// the temp writer when cursorPos != 0, so Seek(0, io.SeekStart) followed by Write replaced the
	// whole object instead of overwriting from the start.
	tests := []struct {
		name     string
		offset   int64
		write    string
		expected string
	}{
		{"rewind to start", 0, "HELLO", "HELLO world"},
		{"seek into middle", 6, "there", "hello there"},
	}

	for _, tt := range tests {
		ts.Run(tt.name, func() {
			bucketName := "bucki"
			objectName := "some/path/file.txt"
			server := fakestorage.NewServer(
				Objects{
					fakestorage.Object{
						ObjectAttrs: fakestorage.ObjectAttrs{
							BucketName: bucketName,
							Name:       objectName,
						},
						Content: []byte("hello world"),
					},
				},
			)
			defer server.Stop()
			fs := NewFileSystem(WithClient(server.Client()))

			file, err := fs.NewFile(bucketName, "/"+objectName)
			ts.Require().NoError(err)

			_, err = file.Seek(tt.offset, io.SeekStart)
			ts.Require().NoError(err)
			_, err = file.Write([]byte(tt.write))
			ts.Require().NoError(err)
			ts.Require().NoError(file.Close())

			ts.Equal(tt.expected, string(fsMustReadFileName(fs, bucketName, objectName)))
		})
	}
}

func (ts *fileTestSuite) TestWriteWithContentType() {
	contents := "hello world!"
	bucketName := "bucki"
	objectName := "some/path/file.txt"
	server := fakestorage.NewServer(Objects{})
	defer server.Stop()
	client := server.Client()
	bucket := client.Bucket(bucketName)
	ctx := ts.T().Context()
	err := bucket.Create(ctx, "", nil)
	ts.Require().NoError(err)
	fs := NewFileSystem(WithClient(client))

	file, err := fs.NewFile(bucketName, "/"+objectName, newfile.WithContentType("text/plain"))
	ts.Require().NoError(err, "Shouldn't fail creating new file")

	_, err = file.Write([]byte(contents))
	ts.Require().NoError(err, "Error should be nil when calling Write")

	err = file.Close()
	ts.Require().NoError(err, "Error should be nil when calling Close")

	attrs, err := bucket.Object(objectName).Attrs(ctx)
	ts.Require().NoError(err)
	ts.Equal("text/plain", attrs.ContentType)
}

func (ts *fileTestSuite) TestTouchWithContentType() {
	bucketName := "bucki"
	objectName := "some/path/file.txt"
	server := fakestorage.NewServer(Objects{})
	defer server.Stop()
	client := server.Client()
	bucket := client.Bucket(bucketName)
	ctx := ts.T().Context()
	err := bucket.Create(ctx, "", nil)
	ts.Require().NoError(err)
	fs := NewFileSystem(WithClient(client))

	file, err := fs.NewFile(bucketName, "/"+objectName, newfile.WithContentType("text/plain"))
	ts.Require().NoError(err, "Shouldn't fail creating new file")

	err = file.Touch()
	ts.Require().NoError(err, "Error should be nil when calling Touch")

	attrs, err := bucket.Object(objectName).Attrs(ctx)
	ts.Require().NoError(err)
	ts.Equal("text/plain", attrs.ContentType)
}

func (ts *fileTestSuite) TestGetLocation() {
	server := fakestorage.NewServer(Objects{})
	defer server.Stop()
	fs := NewFileSystem(WithClient(server.Client()))

	file, err := fs.NewFile("bucket", "/path/hello.txt")
	ts.Require().NoError(err, "Shouldn't fail creating new file.")

	location := file.Location()
	ts.Equal("gs", location.FileSystem().Scheme(), "Should initialize location with FS underlying file.")
	ts.Equal("/path/", location.Path(), "Should initialize path with the location of the file.")
	ts.Equal("bucket", location.Authority().String(), "Should initialize bucket with the bucket containing the file.")
}

func (ts *fileTestSuite) TestExists() {
	bucketName := "bucki"
	objectName := "some/path/file.txt"

	server := fakestorage.NewServer(Objects{
		fakestorage.Object{
			ObjectAttrs: fakestorage.ObjectAttrs{
				BucketName:      bucketName,
				Name:            objectName,
				ContentType:     "text/plain",
				ContentEncoding: "utf8",
			},
			Content: []byte("content"),
		}})
	defer server.Stop()
	fs := NewFileSystem(WithClient(server.Client()))

	file, err := fs.NewFile(bucketName, "/"+objectName)
	ts.Require().NoError(err, "Shouldn't fail creating new file.")

	exists, err := file.Exists()
	ts.True(exists, "Should return true for exists based on this setup")
	ts.Require().NoError(err, "Shouldn't return an error when exists is true")
}

func (ts *fileTestSuite) TestNotExists() {
	server := fakestorage.NewServer(Objects{})
	defer server.Stop()
	fs := NewFileSystem(WithClient(server.Client()))

	file, err := fs.NewFile("bucket", "/path/hello.txt")
	ts.Require().NoError(err, "Shouldn't fail creating new file.")

	exists, err := file.Exists()
	ts.False(exists, "Should return false for exists based on setup")
	ts.Require().NoError(err, "Error from key not existing should be hidden since it just confirms it doesn't")
}

func (ts *fileTestSuite) TestMoveAndCopy() {
	testCases := make([]struct {
		move       bool
		readFirst  bool
		sameBucket bool
	}, 1<<3)

	for idx := range testCases {
		testCases[idx].move = (idx & (1 << 0)) != 0
		testCases[idx].readFirst = (idx & (1 << 1)) != 0
		testCases[idx].sameBucket = (idx & (1 << 2)) != 0
	}

	for _, testCase := range testCases {
		ts.Run(fmt.Sprintf("%#v", testCase), func() {
			sourceName := "source.txt"
			targetName := "target.txt"
			sourceBucketName := "bucket-source"
			var targetBucketName string
			if testCase.sameBucket {
				targetBucketName = sourceBucketName
			} else {
				targetBucketName = "bucket-target"
			}

			content := []byte("content")
			fakeObjects := Objects{
				fakestorage.Object{
					ObjectAttrs: fakestorage.ObjectAttrs{
						BucketName:      sourceBucketName,
						Name:            sourceName,
						ContentType:     "text/plain",
						ContentEncoding: "utf8",
					},
					Content: content,
				},
				fakestorage.Object{
					ObjectAttrs: fakestorage.ObjectAttrs{
						BucketName:      targetBucketName,
						Name:            "place.holder",
						ContentType:     "text/plain",
						ContentEncoding: "utf8",
					},
					Content: []byte{},
				},
			}
			server := fakestorage.NewServer(fakeObjects)
			defer server.Stop()
			client := server.Client()
			fs := NewFileSystem(WithClient(client))
			sourceBucket := client.Bucket(sourceBucketName)
			targetBucket := client.Bucket(targetBucketName)

			ctx := ts.T().Context()

			ts.True(objectExists(ctx, sourceBucket, sourceName), "source should exist")
			ts.True(fsFileNameExists(fs, sourceBucketName, sourceName), "source should exist")
			ts.Equal(content, mustReadObject(ctx, sourceBucket, sourceName))
			ts.Equal(content, fsMustReadFileName(fs, sourceBucketName, sourceName))

			ts.False(objectExists(ctx, targetBucket, targetName), "target should not exist")
			ts.False(fsFileNameExists(fs, sourceBucketName, targetName), "target should not exist")

			sourceFile, err := fs.NewFile(sourceBucketName, "/"+sourceName)
			ts.Require().NoError(err)
			targetFile, err := fs.NewFile(targetBucketName, "/"+targetName)
			ts.Require().NoError(err)

			if testCase.readFirst {
				_, err := io.ReadAll(sourceFile)
				ts.Require().NoError(err)
			}

			if testCase.move {
				err = sourceFile.MoveToFile(targetFile)
			} else {
				err = sourceFile.CopyToFile(targetFile)
			}

			if testCase.readFirst {
				ts.Require().Error(err, "Error should be returned for operation on file that has been read (i.e. has non 0 cursor position)")
			} else {
				ts.Require().NoError(err, "Error shouldn't be returned from successful operation")

				if testCase.move {
					ts.False(objectExists(ctx, sourceBucket, sourceName), "source should not exist")
					ts.False(fsFileNameExists(fs, sourceBucketName, sourceName), "source should not exist")
				} else {
					ts.True(objectExists(ctx, sourceBucket, sourceName), "source should exist")
					ts.True(fsFileNameExists(fs, sourceBucketName, sourceName), "source should exist")
					ts.Equal(content, mustReadObject(ctx, sourceBucket, sourceName))
					ts.Equal(content, fsMustReadFileName(fs, sourceBucketName, sourceName))
				}

				ts.True(objectExists(ctx, targetBucket, targetName), "target should exist")
				ts.True(fsFileNameExists(fs, targetBucketName, targetName), "target should exist")
				ts.Equal(content, mustReadObject(ctx, targetBucket, targetName))
				ts.Equal(content, fsMustReadFileName(fs, targetBucketName, targetName))
			}
		})
	}
}

func (ts *fileTestSuite) TestMoveAndCopyBuffered() {
	testCases := make([]struct {
		move       bool
		readFirst  bool
		sameBucket bool
	}, 1<<3)

	for idx := range testCases {
		testCases[idx].move = (idx & (1 << 0)) != 0
		testCases[idx].readFirst = (idx & (1 << 1)) != 0
		testCases[idx].sameBucket = (idx & (1 << 2)) != 0
	}

	for _, testCase := range testCases {
		ts.Run(fmt.Sprintf("%#v", testCase), func() {
			sourceName := "source.txt"
			targetName := "target.txt"
			sourceBucketName := "bucket-source"
			var targetBucketName string
			if testCase.sameBucket {
				targetBucketName = sourceBucketName
			} else {
				targetBucketName = "bucket-target"
			}

			content := []byte("content")
			fakeObjects := Objects{
				fakestorage.Object{
					ObjectAttrs: fakestorage.ObjectAttrs{
						BucketName:      sourceBucketName,
						Name:            sourceName,
						ContentType:     "text/plain",
						ContentEncoding: "utf8",
					},
					Content: content,
				},
				fakestorage.Object{
					ObjectAttrs: fakestorage.ObjectAttrs{
						BucketName:      targetBucketName,
						Name:            "place.holder",
						ContentType:     "text/plain",
						ContentEncoding: "utf8",
					},
					Content: []byte{},
				},
			}
			server := fakestorage.NewServer(fakeObjects)
			defer server.Stop()
			client := server.Client()
			opts := Options{FileBufferSize: 2 * utils.TouchCopyMinBufferSize}
			fs := NewFileSystem(WithOptions(opts), WithClient(client))
			sourceBucket := client.Bucket(sourceBucketName)
			targetBucket := client.Bucket(targetBucketName)

			ctx := ts.T().Context()

			ts.True(objectExists(ctx, sourceBucket, sourceName), "source should exist")
			ts.True(fsFileNameExists(fs, sourceBucketName, sourceName), "source should exist")
			ts.Equal(content, mustReadObject(ctx, sourceBucket, sourceName))
			ts.Equal(content, fsMustReadFileName(fs, sourceBucketName, sourceName))

			ts.False(objectExists(ctx, targetBucket, targetName), "target should not exist")
			ts.False(fsFileNameExists(fs, sourceBucketName, targetName), "target should not exist")

			sourceFile, err := fs.NewFile(sourceBucketName, "/"+sourceName)
			ts.Require().NoError(err)
			targetFile, err := fs.NewFile(targetBucketName, "/"+targetName)
			ts.Require().NoError(err)

			if testCase.readFirst {
				_, err := io.ReadAll(sourceFile)
				ts.Require().NoError(err)
			}

			if testCase.move {
				err = sourceFile.MoveToFile(targetFile)
			} else {
				err = sourceFile.CopyToFile(targetFile)
			}

			if testCase.readFirst {
				ts.Require().Error(err, "Error should be returned for operation on file that has been read (i.e. has non 0 cursor position)")
			} else {
				ts.Require().NoError(err, "Error shouldn't be returned from successful operation")

				if testCase.move {
					ts.False(objectExists(ctx, sourceBucket, sourceName), "source should not exist")
					ts.False(fsFileNameExists(fs, sourceBucketName, sourceName), "source should not exist")
				} else {
					ts.True(objectExists(ctx, sourceBucket, sourceName), "source should exist")
					ts.True(fsFileNameExists(fs, sourceBucketName, sourceName), "source should exist")
					ts.Equal(content, mustReadObject(ctx, sourceBucket, sourceName))
					ts.Equal(content, fsMustReadFileName(fs, sourceBucketName, sourceName))
				}

				ts.True(objectExists(ctx, targetBucket, targetName), "target should exist")
				ts.True(fsFileNameExists(fs, targetBucketName, targetName), "target should exist")
				ts.Equal(content, mustReadObject(ctx, targetBucket, targetName))
				ts.Equal(content, fsMustReadFileName(fs, targetBucketName, targetName))
			}
		})
	}
}

func (ts *fileTestSuite) TestIsSameAuth() {
	const otherServiceAccount = "other@test-project.iam.gserviceaccount.com"

	tests := []struct {
		name          string
		sourceOptions Options
		targetOptions Options
		expected      bool
	}{
		{
			name:          "Same service account, both without a credential file",
			sourceOptions: Options{ImpersonateServiceAccount: testServiceAccount},
			targetOptions: Options{ImpersonateServiceAccount: testServiceAccount},
			expected:      true,
		},
		{
			name:          "Same service account, same credential file",
			sourceOptions: Options{ImpersonateServiceAccount: testServiceAccount, CredentialFile: "/path/to/creds.json"},
			targetOptions: Options{ImpersonateServiceAccount: testServiceAccount, CredentialFile: "/path/to/creds.json"},
			expected:      true,
		},
		{
			name:          "Different service accounts",
			sourceOptions: Options{ImpersonateServiceAccount: testServiceAccount},
			targetOptions: Options{ImpersonateServiceAccount: otherServiceAccount},
			expected:      false,
		},
		{
			name:          "Same service account, different credential files",
			sourceOptions: Options{ImpersonateServiceAccount: testServiceAccount, CredentialFile: "/path/to/source-creds.json"},
			targetOptions: Options{ImpersonateServiceAccount: testServiceAccount, CredentialFile: "/path/to/target-creds.json"},
			expected:      false,
		},
		{
			name:          "Same service account, only one side has a credential file",
			sourceOptions: Options{ImpersonateServiceAccount: testServiceAccount, CredentialFile: "/path/to/creds.json"},
			targetOptions: Options{ImpersonateServiceAccount: testServiceAccount},
			expected:      false,
		},
		{
			name:          "Only the source impersonates, same credential file",
			sourceOptions: Options{ImpersonateServiceAccount: testServiceAccount, CredentialFile: "/path/to/creds.json"},
			targetOptions: Options{CredentialFile: "/path/to/creds.json"},
			expected:      false,
		},
		{
			name:          "Only the target impersonates, same credential file",
			sourceOptions: Options{CredentialFile: "/path/to/creds.json"},
			targetOptions: Options{ImpersonateServiceAccount: testServiceAccount, CredentialFile: "/path/to/creds.json"},
			expected:      false,
		},
		{
			name:          "Same credential file, no impersonation",
			sourceOptions: Options{CredentialFile: "/path/to/creds.json"},
			targetOptions: Options{CredentialFile: "/path/to/creds.json"},
			expected:      true,
		},
		{
			name:          "Different credential files, no impersonation",
			sourceOptions: Options{CredentialFile: "/path/to/source-creds.json"},
			targetOptions: Options{CredentialFile: "/path/to/target-creds.json"},
			expected:      false,
		},
		{
			name:          "Same APIKey",
			sourceOptions: Options{APIKey: "test-api-key"},
			targetOptions: Options{APIKey: "test-api-key"},
			expected:      true,
		},
	}

	for _, tt := range tests { //nolint:gocritic // rangeValCopy
		ts.Run(tt.name, func() {
			src, err := NewFileSystem(WithOptions(tt.sourceOptions)).NewFile("bucket-a", "/source.txt")
			ts.Require().NoError(err)
			tgt, err := NewFileSystem(WithOptions(tt.targetOptions)).NewFile("bucket-b", "/target.txt")
			ts.Require().NoError(err)

			ts.Equal(tt.expected, src.(*File).isSameAuth(&tgt.(*File).location.fileSystem.options))
		})
	}
}

func (ts *fileTestSuite) TestCopyToFileDifferentAuth() {
	sourceName := "source.txt"
	targetName := "target.txt"
	sourceBucketName := "bucket-source"
	targetBucketName := "bucket-target"
	content := []byte("cross-account copy content")

	// Use separate fake GCS servers so a mistaken server-side copy cannot read the
	// source object from the destination backend. Buffered copy reads via the source
	// client and writes via the target client, which is the only path that can succeed.
	sourceServer := fakestorage.NewServer(Objects{
		fakestorage.Object{
			ObjectAttrs: fakestorage.ObjectAttrs{
				BucketName:  sourceBucketName,
				Name:        sourceName,
				ContentType: "text/plain",
			},
			Content: content,
		},
	})
	defer sourceServer.Stop()

	targetServer := fakestorage.NewServer(Objects{
		fakestorage.Object{
			ObjectAttrs: fakestorage.ObjectAttrs{
				BucketName:  targetBucketName,
				Name:        "place.holder",
				ContentType: "text/plain",
			},
			Content: []byte{},
		},
	})
	defer targetServer.Stop()

	sourceClient := sourceServer.Client()
	targetClient := targetServer.Client()

	sourceFs := NewFileSystem(
		WithOptions(Options{CredentialFile: "/path/to/source-creds.json"}),
		WithClient(sourceClient),
	)
	targetFs := NewFileSystem(
		WithOptions(Options{CredentialFile: "/path/to/target-creds.json"}),
		WithClient(targetClient),
	)

	ctx := ts.T().Context()
	sourceBucket := sourceClient.Bucket(sourceBucketName)
	targetBucket := targetClient.Bucket(targetBucketName)

	sourceFile, err := sourceFs.NewFile(sourceBucketName, "/"+sourceName)
	ts.Require().NoError(err)
	targetFile, err := targetFs.NewFile(targetBucketName, "/"+targetName)
	ts.Require().NoError(err)

	ts.Require().NoError(sourceFile.CopyToFile(targetFile))
	ts.True(objectExists(ctx, targetBucket, targetName))
	ts.Equal(content, mustReadObject(ctx, targetBucket, targetName))
	ts.True(objectExists(ctx, sourceBucket, sourceName))
}

// TestMoveToFileSameNameAcrossFileSystems checks that a move between two file systems keeps an object moved onto itself,
// but still moves one to an object of the same name on another server.
func (ts *fileTestSuite) TestMoveToFileSameNameAcrossFileSystems() {
	const bucketName, objectName = "bucket", "file.txt"
	newServer := func(content string) *fakestorage.Server {
		server := fakestorage.NewServer(Objects{{
			ObjectAttrs: fakestorage.ObjectAttrs{BucketName: bucketName, Name: objectName},
			Content:     []byte(content),
		}})
		ts.T().Cleanup(server.Stop)
		return server
	}
	move := func(source, target *fakestorage.Server) {
		sourceFile, err := NewFileSystem(WithClient(source.Client())).NewFile(bucketName, "/"+objectName)
		ts.Require().NoError(err)
		targetFile, err := NewFileSystem(WithClient(target.Client())).NewFile(bucketName, "/"+objectName)
		ts.Require().NoError(err)
		ts.Require().NoError(sourceFile.MoveToFile(targetFile))
	}
	ctx := ts.T().Context()

	ts.Run("same server", func() {
		server := newServer("content")
		move(server, server)
		ts.Equal("content", string(mustReadObject(ctx, server.Client().Bucket(bucketName), objectName)))
	})

	ts.Run("different servers", func() {
		source, target := newServer("new"), newServer("old")
		move(source, target)
		ts.Equal("new", string(mustReadObject(ctx, target.Client().Bucket(bucketName), objectName)))
		ts.False(objectExists(ctx, source.Client().Bucket(bucketName), objectName))
	})
}

func TestFile(t *testing.T) {
	suite.Run(t, new(fileTestSuite))
}
