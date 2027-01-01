package s3

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/feature/s3/transfermanager"
	tmtypes "github.com/aws/aws-sdk-go-v2/feature/s3/transfermanager/types"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"

	"github.com/c2fo/vfs/v7"
	"github.com/c2fo/vfs/v7/backend/internal/samefile"
	"github.com/c2fo/vfs/v7/options"
	"github.com/c2fo/vfs/v7/options/delete"
	"github.com/c2fo/vfs/v7/options/newfile"
	"github.com/c2fo/vfs/v7/utils"
)

const defaultPartitionSize = int64(32 * 1024 * 1024)

// minUploadPartSize mirrors the 5MB minimum feature/s3/manager.Uploader enforced locally.
// transfermanager.Options.PartSizeBytes carries no such floor, so a value below this would
// only be caught remotely by S3 as an EntityTooSmall error on all but the last part.
const minUploadPartSize = int64(5 * 1024 * 1024)

// File implements vfs.File interface for S3 fs.
type File struct {
	location *Location
	key      string
	opts     []options.NewFileOption

	// seek-related fields
	cursorPos  int64
	seekCalled bool

	// read-related fields
	reader      io.ReadCloser
	readCalled  bool
	readEOFSeen bool

	// write-related fields
	tempFileWriter     *os.File
	s3Writer           *io.PipeWriter
	cancelFunc         context.CancelFunc
	writeCalled        bool
	s3WriterCompleteCh chan error

	// streaming is true once a write began without a local temp file; Seek and Read are rejected until Close.
	streaming bool
	// ephemeralStream is set by internal copy helpers to stream a single sequential write without a temp file.
	ephemeralStream bool
	// writeErr latches a local write buffer failure; the upload was aborted and Close reports it without committing.
	writeErr error
}

// Info Functions

// LastModified returns the LastModified property of a HEAD request to the s3 object.
func (f *File) LastModified() (*time.Time, error) {
	head, err := f.getHeadObject()
	if err != nil {
		return nil, utils.WrapLastModifiedError(err)
	}
	return head.LastModified, nil
}

// Name returns the name portion of the file's key property. IE: "file.txt" of "s3://some/path/to/file.txt
func (f *File) Name() string {
	return path.Base(f.key)
}

// Path return the directory portion of the file's key. IE: "path/to" of "s3://some/path/to/file.txt
func (f *File) Path() string {
	return utils.EnsureLeadingSlash(f.key)
}

// Exists returns whether (boolean) the object exists on s3, based on a call for
// the object's HEAD through the s3 API.
func (f *File) Exists() (bool, error) {
	_, err := f.getHeadObject()
	if err != nil {
		if errors.Is(err, vfs.ErrNotExist) {
			return false, nil
		}
		return false, utils.WrapExistsError(err)
	}

	return true, nil
}

// Size returns the ContentLength value from an S3 HEAD request on the file's object.
func (f *File) Size() (uint64, error) {
	head, err := f.getHeadObject()
	if err != nil {
		return 0, utils.WrapSizeError(err)
	}
	return uint64(*head.ContentLength), nil
}

// Location returns a vfs.Location at the location of the object. IE: if file is at
// s3://bucket/here/is/the/file.txt the location points to s3://bucket/here/is/the/
func (f *File) Location() vfs.Location {
	return f.location
}

// Move/Copy Operations

// CopyToFile puts the contents of File into the targetFile passed. Uses the S3 CopyObject
// method if the target file is also on S3, otherwise uses io.CopyBuffer.
func (f *File) CopyToFile(file vfs.File) (err error) {
	// Close file (f) reader regardless of an error
	defer func() {
		// close writer
		wErr := file.Close()
		// close reader
		rErr := f.Close()
		//
		if err == nil {
			if wErr != nil {
				err = utils.WrapCopyToFileError(wErr)
			} else if rErr != nil {
				err = utils.WrapCopyToFileError(rErr)
			}
		}
	}()
	// validate seek is at 0,0 before doing copy
	if f.cursorPos != 0 {
		return vfs.ErrCopyToNotPossible
	}

	// if target is S3
	if tf, ok := file.(*File); ok {
		input := f.getCopyObjectInput(tf)
		// if input is not nil, use it to natively copy object
		if input != nil {
			client, err := f.location.fileSystem.Client()
			if err != nil {
				return utils.WrapCopyToFileError(err)
			}
			_, err = client.CopyObject(context.Background(), input)
			if err != nil {
				return utils.WrapCopyToFileError(err)
			}
			return nil
		}
	}

	// Otherwise, use TouchCopyBuffered using io.CopyBuffer
	fileBufferSize := f.location.fileSystem.options.FileBufferSize

	if err := utils.TouchCopyBuffered(file, f, fileBufferSize); err != nil {
		return utils.WrapCopyToFileError(err)
	}
	// Close target to flush and ensure that cursor isn't at the end of the file when the caller reopens for read
	if err := file.Close(); err != nil {
		return utils.WrapCopyToFileError(err)
	}

	return nil
}

// MoveToFile puts the contents of File into the targetFile passed using File.CopyToFile.
// If the copy succeeds, the source file is deleted. Any errors from the copy or delete are
// returned.
// Moving a file onto itself leaves it as it is.
func (f *File) MoveToFile(file vfs.File) error {
	if target, ok := file.(*File); ok && f.isSameFile(target) {
		if err := samefile.Keep(f, target); err != nil {
			return utils.WrapMoveToFileError(err)
		}
		return nil
	}

	if err := f.CopyToFile(file); err != nil {
		return utils.WrapMoveToFileError(err)
	}

	return f.Delete()
}

// isSameFile reports whether both handles name the same object. Bucket names are unique within an endpoint, so the
// credentials and region used to reach the bucket don't matter.
func (f *File) isSameFile(target *File) bool {
	return f.key == target.key &&
		f.location.Authority().String() == target.location.Authority().String() &&
		(f.location.fileSystem == target.location.fileSystem ||
			f.location.fileSystem.options.Endpoint == target.location.fileSystem.options.Endpoint)
}

// MoveToLocation works by first calling File.CopyToLocation(vfs.Location) then, if that
// succeeds, it deletes the original file, returning the new file. If the copy process fails
// the error is returned, and the Delete isn't called. If the call to Delete fails, the error
// and the file generated by the copy are both returned.
// Moving a file to the location it is already in leaves it as it is.
func (f *File) MoveToLocation(location vfs.Location) (vfs.File, error) {
	if loc, ok := location.(*Location); ok {
		target, err := loc.NewFile(f.Name())
		if err != nil {
			return nil, utils.WrapMoveToLocationError(err)
		}
		if f.isSameFile(target.(*File)) {
			if err := samefile.Keep(f, target); err != nil {
				return nil, utils.WrapMoveToLocationError(err)
			}
			return target, nil
		}
	}

	newFile, err := f.CopyToLocation(location)
	if err != nil {
		return nil, utils.WrapMoveToLocationError(err)
	}
	if delErr := f.Delete(); delErr != nil {
		return newFile, utils.WrapMoveToLocationError(delErr)
	}
	return newFile, nil
}

// CopyToLocation creates a copy of *File, using the file's current name as the new file's
// name at the given location. If the given location is also s3, the AWS API for copying
// files will be utilized, otherwise, standard io.Copy will be done to the new file.
func (f *File) CopyToLocation(location vfs.Location) (vfs.File, error) {
	newFile, err := location.NewFile(f.Name())
	if err != nil {
		return nil, utils.WrapCopyToLocationError(err)
	}

	return newFile, f.CopyToFile(newFile)
}

// CRUD Operations

// Delete clears any local temp file, or write buffer from read/writes to the file, then makes
// a DeleteObject call to s3 for the file. If delete.AllVersions option is provided,
// DeleteObject call is made to s3 for each version of the file. Returns any error returned by the API.
func (f *File) Delete(opts ...options.DeleteOption) error {
	if err := f.Close(); err != nil {
		return utils.WrapDeleteError(err)
	}

	client, err := f.location.fileSystem.Client()
	if err != nil {
		return utils.WrapDeleteError(err)
	}

	var allVersions bool
	for _, o := range opts {
		switch o.(type) {
		case delete.AllVersions, delete.DeleteAllVersions: //nolint:staticcheck // TODO: remove when delete.DeleteAllVersions is removed
			allVersions = true
		default:
		}
	}

	bucket := f.Location().Authority().String()
	_, err = client.DeleteObject(context.Background(), &s3.DeleteObjectInput{
		Key:    &f.key,
		Bucket: &bucket,
	})
	if err != nil {
		return utils.WrapDeleteError(err)
	}

	if allVersions {
		versionIDs, err := f.getAllObjectVersionIDs(client)
		if err != nil {
			return utils.WrapDeleteError(err)
		}

		for _, versionID := range versionIDs {
			if _, err = client.DeleteObject(context.Background(), &s3.DeleteObjectInput{
				Key:       &f.key,
				Bucket:    &bucket,
				VersionId: versionID,
			}); err != nil {
				return utils.WrapDeleteError(err)
			}
		}
	}

	return nil
}

// Close cleans up underlying mechanisms for reading from and writing to the file. Closes and removes the
// local temp file, and triggers a Write to S3 of anything in the f.writeBuffer if it has been created.
func (f *File) Close() error { //nolint:gocyclo
	defer func() {
		f.reader = nil
		f.cancelFunc = nil
		f.s3Writer = nil

		// reset state
		f.cursorPos = 0
		f.seekCalled = false
		f.readCalled = false
		f.writeCalled = false
		f.readEOFSeen = false
		f.streaming = false
		f.ephemeralStream = false
		f.writeErr = nil
	}()

	// a failed local write already aborted the upload and removed the temp file; never commit a partial object
	if f.writeErr != nil {
		return utils.WrapCloseError(f.writeErr)
	}

	// cleanup reader (unless reader is also the writer tempfile)
	if f.reader != nil && !f.writeCalled {
		// close reader
		if err := f.reader.Close(); err != nil {
			return utils.WrapCloseError(err)
		}
	}

	// finalize writer
	wroteFile := false
	if f.s3Writer != nil {
		// close s3Writer
		if err := f.s3Writer.Close(); err != nil {
			return utils.WrapCloseError(err)
		}
		wroteFile = true
	} else if f.tempFileWriter != nil { // s3Writer is nil but tempFileWriter is not nil (seek after write, write after seek)
		// write tempFileWriter to s3
		if err := f.tempToS3(); err != nil {
			return utils.WrapCloseError(f.cleanupTempFileOnErr(err))
		}
		wroteFile = true
	}

	// cleanup tempFileWriter
	if f.tempFileWriter != nil {
		if err := f.cleanupTempFile(); err != nil {
			return utils.WrapCloseError(err)
		}
	}

	// wait for file to exist
	if wroteFile {
		// read s3WriterCompleteCh if it exists
		// (even if no Write succeeded: the upload may have failed first, and that error is the real cause)
		if f.s3Writer != nil && f.s3WriterCompleteCh != nil {
			// wait for s3Writer to complete
			err := <-f.s3WriterCompleteCh
			// close s3WriterCompleteCh channel
			close(f.s3WriterCompleteCh)
			if err != nil {
				return utils.WrapCloseError(err)
			}
		}
		err := waitUntilFileExists(f, 5)
		if err != nil {
			return utils.WrapCloseError(err)
		}
	}

	// close reader
	if f.reader != nil && !f.writeCalled {
		err := f.reader.Close()
		if err != nil {
			return utils.WrapCloseError(err)
		}
	}

	return nil
}

func (f *File) tempToS3() error {
	// ensure cursor is at 0
	if _, err := f.tempFileWriter.Seek(0, 0); err != nil {
		return err
	}

	// write tempFileWriter to s3
	client, err := f.location.fileSystem.backendClient()
	if err != nil {
		return err
	}

	partSize, err := f.resolveUploadPartSize()
	if err != nil {
		return err
	}

	uploader := transfermanager.New(client, withUploadPartSize(partSize))
	input := uploadObjectInput(f)
	input.Body = f.tempFileWriter

	_, err = uploader.UploadObject(context.Background(), input)
	if err != nil {
		return err
	}

	return nil
}

// Read implements the standard for io.Reader.
func (f *File) Read(p []byte) (n int, err error) {
	// s3 reader returns io.EOF when reading the last byte (but not past the last byte) to save on bandwidth,
	// but we want to return io.EOF only when reading past the last byte
	if f.readEOFSeen {
		return 0, io.EOF
	}

	// check/initialize for reader
	r, err := f.getReader()
	if err != nil {
		return 0, utils.WrapReadError(err)
	}

	read, err := r.Read(p)
	if err != nil {
		if !errors.Is(err, io.EOF) {
			return 0, utils.WrapReadError(err)
		}
		f.readEOFSeen = true
	}

	f.cursorPos += int64(read)
	f.readCalled = true

	return read, nil
}

func (f *File) cleanupTempFile() error {
	if f.tempFileWriter != nil {
		name := f.tempFileWriter.Name()
		closeErr := f.tempFileWriter.Close()
		removeErr := os.Remove(name)
		f.tempFileWriter = nil

		return errors.Join(closeErr, removeErr)
	}

	return nil
}

// Seek implements the standard for io.Seeker.
func (f *File) Seek(offset int64, whence int) (int64, error) {
	if f.writeErr != nil {
		return 0, utils.WrapSeekError(f.writeErr)
	}
	// without a local buffer the written bytes cannot be revisited; reject before touching the active upload
	if f.streaming {
		return 0, utils.WrapSeekError(vfs.ErrWriteBufferDisabled)
	}

	// get length of file
	var length uint64
	if f.writeCalled {
		// if write has been called, then the length is the cursorPos
		length = uint64(f.cursorPos)
	} else {
		var err error
		length, err = f.Size()
		if err != nil {
			return 0, utils.WrapSeekError(err)
		}
	}

	// invalidate reader (if any)
	if f.reader != nil {
		err := f.reader.Close()
		if err != nil {
			return 0, utils.WrapSeekError(err)
		}

		f.reader = nil
	}

	// invalidate s3Writer
	if f.s3Writer != nil {
		// cancel s3Writer
		f.cancelFunc()
		f.cancelFunc = nil

		// close s3Writer
		err := f.s3Writer.Close()
		if err != nil {
			return 0, utils.WrapSeekError(err)
		}

		f.s3Writer = nil
	}

	// update seek position for tempFileWriter writer (if any)
	if f.tempFileWriter != nil {
		// seek tempFileWriter
		_, err := f.tempFileWriter.Seek(offset, whence)
		if err != nil {
			return 0, utils.WrapSeekError(err)
		}
	}

	// update cursorPos
	pos, err := utils.SeekTo(int64(length), f.cursorPos, offset, whence)
	if err != nil {
		return 0, utils.WrapSeekError(err)
	}
	f.cursorPos = pos

	// set readEOFSeen if seeking to the end of the file
	f.readEOFSeen = f.cursorPos >= int64(length)
	f.seekCalled = true
	return f.cursorPos, nil
}

// Write implements the standard for io.Writer.  Note that writes are not committed to S3 until Close() is called.
func (f *File) Write(data []byte) (int, error) {
	if f.writeErr != nil {
		return 0, utils.WrapWriteError(f.writeErr)
	}

	// check/initialize for writer
	err := f.initWriters()
	if err != nil {
		return 0, utils.WrapWriteError(err)
	}

	// streaming: write only to s3, no local temp file
	if f.tempFileWriter == nil {
		written, err := f.s3Writer.Write(data)
		f.cursorPos += int64(written)
		if err != nil {
			return written, utils.WrapWriteError(err)
		}
		f.writeCalled = true

		return written, nil
	}

	// write to tempfile
	written, err := f.tempFileWriter.Write(data)
	if err != nil {
		return 0, utils.WrapWriteError(f.abortWrite(errLocalWriteBuffer(err)))
	}

	// write to s3
	if f.s3Writer != nil {
		// write to s3
		s3written, err := f.s3Writer.Write(data)
		if err != nil {
			return 0, utils.WrapWriteError(err)
		}

		// ensure both writes are the same
		if written != s3written {
			return 0, utils.WrapWriteError(
				fmt.Errorf("local write and s3 write are different sizes: local=%d, s3=%d", written, s3written),
			)
		}
	}

	// update cursorPos
	f.cursorPos += int64(written)
	f.writeCalled = true

	return written, nil
}

// Touch creates a zero-length file on the vfs.File if no File exists.  Update File's last modified timestamp.
// Returns error if unable to touch File.
func (f *File) Touch() error {
	// check if file exists
	exists, err := f.Exists()
	if err != nil {
		return utils.WrapTouchError(err)
	}

	// file doesn't already exist so create it
	if !exists {
		if err := f.createEmptyFile(); err != nil {
			return utils.WrapTouchError(err)
		}
	} else {
		// file already exists so update its last modified date
		return utils.UpdateLastModifiedByMoving(f)
	}

	return nil
}

// createEmptyFile uploads a zero-byte object directly, without a local temp file, and waits for it to exist.
func (f *File) createEmptyFile() error {
	client, err := f.location.fileSystem.backendClient()
	if err != nil {
		return err
	}

	partSize, err := f.resolveUploadPartSize()
	if err != nil {
		return err
	}

	input := uploadObjectInput(f)
	input.Body = bytes.NewReader(nil)
	if _, err := transfermanager.New(client, withUploadPartSize(partSize)).UploadObject(context.Background(), input); err != nil {
		return err
	}

	return waitUntilFileExists(f, 5)
}

// URI returns the File's URI as a string.
func (f *File) URI() string {
	return utils.GetFileURI(f)
}

// String implement fmt.Stringer, returning the file's URI as the default string.
func (f *File) String() string {
	return f.URI()
}

/*
Private helper functions
*/
// getAllObjectVersionIDs returns the IDs of every version and delete marker belonging to the file's key. All versions
// come before all delete markers: removing the current marker while a version remains would make the file visible
// again, so markers must be the last to go in case a delete fails partway.
func (f *File) getAllObjectVersionIDs(client Client) ([]*string, error) {
	key := utils.RemoveLeadingSlash(f.key)
	bucket := f.Location().Authority().String()
	input := &s3.ListObjectVersionsInput{
		Bucket: &bucket,
		Prefix: &key,
	}

	var versionIDs, markerIDs []*string
	var pastKey bool
	collect := func(ids *[]*string, entryKey, versionID *string) {
		// Prefix also matches other keys, such as "a.txt.bak" for "a.txt".
		if aws.ToString(entryKey) != key {
			pastKey = true
			return
		}
		*ids = append(*ids, versionID)
	}
	for {
		page, err := client.ListObjectVersions(context.Background(), input)
		if err != nil {
			return nil, err
		}

		for i := range page.Versions {
			collect(&versionIDs, page.Versions[i].Key, page.Versions[i].VersionId)
		}
		for i := range page.DeleteMarkers {
			collect(&markerIDs, page.DeleteMarkers[i].Key, page.DeleteMarkers[i].VersionId)
		}

		// Keys are listed in order and the exact key sorts first, so once another key appears we're done.
		// The markers are opaque (not always the bare key), so they can't be used to decide this.
		if pastKey || !aws.ToBool(page.IsTruncated) {
			return append(versionIDs, markerIDs...), nil
		}
		// Reissuing the same request would loop forever, so fail instead.
		if page.NextKeyMarker == nil || (aws.ToString(page.NextKeyMarker) == aws.ToString(input.KeyMarker) &&
			aws.ToString(page.NextVersionIdMarker) == aws.ToString(input.VersionIdMarker)) {
			return nil, errTruncatedWithoutMarker
		}
		input = &s3.ListObjectVersionsInput{
			Bucket:          &bucket,
			Prefix:          &key,
			KeyMarker:       page.NextKeyMarker,
			VersionIdMarker: page.NextVersionIdMarker,
		}
	}
}

func (f *File) getHeadObject() (*s3.HeadObjectOutput, error) {
	bucket := f.Location().Authority().String()
	headObjectInput := &s3.HeadObjectInput{
		Key:    aws.String(f.key),
		Bucket: aws.String(bucket),
	}
	client, err := f.location.fileSystem.Client()
	if err != nil {
		return nil, err
	}

	head, err := client.HeadObject(context.Background(), headObjectInput)

	return head, handleExistsError(err)
}

// For copy from S3-to-S3 when credentials are the same between source and target, return *s3.CopyObjectInput or error
func (f *File) getCopyObjectInput(targetFile *File) *s3.CopyObjectInput {
	// If both files use the same account, copy with native library. Otherwise, copy to disk
	// first before pushing out to the target file's location.
	sameAuth, ACL := f.isSameAuth(targetFile)
	if !sameAuth {
		// return nil if credentials aren't the same
		return nil
	}
	bucket := f.Location().Authority().String()
	// PathEscape ensures we url-encode as required by the API, including double-encoding literals
	copySourceKey := url.PathEscape(path.Join(bucket, f.key))

	copyInput := &s3.CopyObjectInput{
		ServerSideEncryption: types.ServerSideEncryptionAes256,
		ACL:                  ACL,
		Key:                  aws.String(targetFile.key),
		Bucket:               aws.String(targetFile.Location().Authority().String()),
		CopySource:           aws.String(copySourceKey),
	}

	// get content type from source
	var contentType string
	if targetFile.opts == nil && f.opts != nil {
		for _, o := range f.opts {
			switch o := o.(type) {
			case *newfile.ContentType:
				contentType = string(*o)
			default:
			}
		}
	}

	// set content type if it exists
	if contentType != "" {
		copyInput.ContentType = aws.String(contentType)
	}

	if f.location.fileSystem.options.DisableServerSideEncryption {
		copyInput.ServerSideEncryption = ""
	}

	return copyInput
}

func (f *File) isSameAuth(targetFile *File) (bool, types.ObjectCannedACL) {
	fileOptions := f.location.fileSystem.options
	targetOptions := targetFile.location.fileSystem.options

	if (fileOptions == Options{}) && (targetOptions == Options{}) {
		// if both opts are nil, we must be using the default credentials
		return true, ""
	}

	// use source ACL (even if empty), UNLESS target ACL is set
	ACL := fileOptions.ACL

	if targetOptions.ACL != "" {
		ACL = targetOptions.ACL
	}

	// same auth requires matching AccessKeyID, RoleARN, and SessionToken.
	// Region must also match: CopyObject is invoked via the source region's endpoint,
	// which AWS rejects with PermanentRedirect when the target is in a different region.
	isSameAccount := (fileOptions.AccessKeyID == targetOptions.AccessKeyID) &&
		(fileOptions.RoleARN == targetOptions.RoleARN) &&
		(fileOptions.SessionToken == targetOptions.SessionToken) &&
		(fileOptions.Region == targetOptions.Region)

	return isSameAccount, ACL
}

func (f *File) copyS3ToLocalTempReader(tmpFile *os.File) error {
	client, err := f.location.fileSystem.backendClient()
	if err != nil {
		return err
	}

	// Download file
	input := &transfermanager.DownloadObjectInput{
		Bucket:   aws.String(f.Location().Authority().String()),
		Key:      aws.String(f.key),
		WriterAt: tmpFile,
	}
	downloader := transfermanager.New(client, withDownloadPartSize(f.getDownloadPartitionSize()), disableChecksumValidation)
	_, err = downloader.DownloadObject(context.Background(), input)

	return err
}

// TODO: need to provide an implementation-agnostic container for providing config options such as SSE
func uploadObjectInput(f *File) *transfermanager.UploadObjectInput {
	bucket := f.Location().Authority().String()
	input := &transfermanager.UploadObjectInput{
		Bucket: &bucket,
		Key:    &f.key,
		// transfermanager.types and service/s3/types both spell ServerSideEncryption as a plain
		// string type, so casting the s3 constant sidesteps needing a duplicate one here.
		ServerSideEncryption: tmtypes.ServerSideEncryption(types.ServerSideEncryptionAes256),
	}

	if f.location.fileSystem.options.DisableServerSideEncryption {
		input.ServerSideEncryption = ""
	}

	opts := f.location.fileSystem.options
	if opts.ACL != "" {
		input.ACL = tmtypes.ObjectCannedACL(opts.ACL)
	}

	for _, o := range f.opts {
		switch o := o.(type) {
		case *newfile.ContentType:
			input.ContentType = (*string)(o)
		default:
		}
	}

	return input
}

// WaitUntilFileExists attempts to ensure that a recently written file is available before moving on.  This is helpful for
// attempting to overcome race conditions with S3's "eventual consistency".
// WaitUntilFileExists accepts vfs.File and an int representing the number of times to retry(once a second).
// error is returned if the file is still not available after the specified retries.
// nil is returned once the file is available.
func waitUntilFileExists(file vfs.File, retries int) error {
	// Return as if file was found when retries is set to -1. Useful mainly for testing.
	if retries == -1 {
		return nil
	}
	retryCount := 0
	for {
		if retryCount == retries {
			return fmt.Errorf("failed to find file %s after %d retries", file, retries)
		}

		// check for existing file
		found, err := file.Exists()
		if err != nil {
			return fmt.Errorf("unable to perform S3 exists on file %s: %s", file, err.Error())
		}

		if found {
			break
		}

		retryCount++
		time.Sleep(time.Second * 1)
	}

	return nil
}

func (f *File) getReader() (io.ReadCloser, error) {
	if f.writeErr != nil {
		return nil, f.writeErr
	}
	if f.streaming {
		return nil, vfs.ErrWriteBufferDisabled
	}
	if f.reader == nil {
		if f.writeCalled && f.tempFileWriter != nil {
			// we've edited or truncated the file, so we need to read from the temp file which should already be at the
			// current cursor position
			f.reader = f.tempFileWriter
		} else {
			sz, err := f.Size()
			if err != nil {
				return nil, err
			}
			if sz == 0 {
				// can't set range on empty file, so just return an empty ReadCloser
				f.reader = io.NopCloser(strings.NewReader(""))
			} else {
				bucket := f.Location().Authority().String()
				// Create the request to get the object
				input := &s3.GetObjectInput{
					Bucket: aws.String(bucket),
					Key:    aws.String(f.key),
					Range:  aws.String(fmt.Sprintf("bytes=%d-", f.cursorPos)),
				}

				// Get the client
				client, err := f.location.fileSystem.Client()
				if err != nil {
					return nil, err
				}

				// Request the object
				result, err := client.GetObject(context.Background(), input)
				if err != nil {
					return nil, err
				}

				// Set the reader to the body of the object
				f.reader = result.Body
			}
		}
	}
	return f.reader, nil
}

func handleExistsError(err error) error {
	if err != nil {
		if _, ok := errors.AsType[*types.NotFound](err); ok {
			return vfs.ErrNotExist
		}
		return err
	}
	return nil
}

// abortWrite tears down an in-flight write after a local write buffer failure: it cancels the upload so no partial
// object is committed, removes the temp file, and latches err so later Writes and Close report it.
func (f *File) abortWrite(err error) error {
	hadWriter := f.s3Writer != nil
	if f.cancelFunc != nil {
		f.cancelFunc()
		f.cancelFunc = nil
	}
	if f.s3Writer != nil {
		_ = f.s3Writer.CloseWithError(err)
		f.s3Writer = nil
	}
	// the upload goroutine always reports exactly once; wait so it is not left running
	if hadWriter && f.s3WriterCompleteCh != nil {
		<-f.s3WriterCompleteCh //nolint:errcheck // the upload was just canceled, so its error is expected
		f.s3WriterCompleteCh = nil
	}
	if r, ok := f.reader.(*os.File); ok && r == f.tempFileWriter {
		f.reader = nil
	}
	// Close returns early once writeErr is latched, so release any network reader here
	if f.reader != nil {
		if closeErr := f.reader.Close(); closeErr != nil {
			err = errors.Join(err, closeErr)
		}
		f.reader = nil
	}
	if cleanupErr := f.cleanupTempFile(); cleanupErr != nil {
		err = errors.Join(err, cleanupErr)
	}
	f.readEOFSeen = false
	f.writeErr = err

	return err
}

// selectWriteMode switches the file to streaming before its first write when write buffering is off.
func (f *File) selectWriteMode() error {
	if f.tempFileWriter != nil || f.streaming || f.useWriteBuffer() {
		return nil
	}
	// streaming can't revisit written bytes, and editing an existing object needs the local copy
	if f.seekCalled || f.readCalled {
		return vfs.ErrWriteBufferDisabled
	}
	f.streaming = true

	return nil
}

func (f *File) initWriters() error {
	if err := f.selectWriteMode(); err != nil {
		return err
	}

	if f.tempFileWriter == nil && !f.streaming {
		// Create temp file
		tmpFile, err := os.CreateTemp("", fmt.Sprintf("vfs_s3_%s.%d", f.Name(), time.Now().UnixNano()))
		if err != nil {
			// latch the failure so Close reports it instead of silently succeeding
			return f.abortWrite(errLocalWriteBuffer(err))
		}
		f.tempFileWriter = tmpFile

		// If Seek or Read was called before this first Write, any subsequent write should edit the
		// existing object rather than replace it, so download the existing object into the temp file
		// first, then reposition to the current cursor. If Write is called first (no prior Seek/Read),
		// we always overwrite, so there's nothing to copy in.
		//
		// This must not be gated on f.cursorPos != 0: Seek(0, io.SeekStart) on an existing object also
		// needs the copy-in step so the untouched remainder of the object survives the write; only the
		// *decision* to copy depends on seekCalled/readCalled, not the resulting offset.
		if f.seekCalled || f.readCalled {
			if err := f.copyS3ToLocalTempReader(tmpFile); err != nil {
				return f.cleanupTempFileOnErr(err)
			}

			// seek to cursorPos
			if _, err := f.tempFileWriter.Seek(f.cursorPos, 0); err != nil {
				return f.cleanupTempFileOnErr(err)
			}
		}
	}

	// if we haven't seeked yet, we need to get the s3Writer
	if f.s3Writer == nil {
		if !f.seekCalled && !f.readCalled {
			w, err := f.getS3Writer()
			if err != nil {
				f.streaming = false
				return f.cleanupTempFileOnErr(err)
			}

			// Set the reader to the body of the object
			f.s3Writer = w
		}
	}

	return nil
}

// cleanupTempFileOnErr closes and removes the temp file before returning origErr. It guards two
// call sites that fail after the temp file has already been created: initWriters (a download
// error, a failed Seek, or getS3Writer rejecting an undersized UploadPartitionSize - callers of a
// failed Write are not expected to call Close afterward) and Close's own call to tempToS3 for the
// seek-then-write case (getS3Writer is skipped after a Seek, so the upload, and any
// UploadPartitionSize validation failure, is deferred until Close). Without this, either failure
// leaves an open, orphaned temp file on disk since the normal cleanupTempFile call in Close is
// never reached.
func (f *File) cleanupTempFileOnErr(origErr error) error {
	if cleanupErr := f.cleanupTempFile(); cleanupErr != nil {
		return errors.Join(origErr, cleanupErr)
	}
	return origErr
}

func (f *File) getS3Writer() (*io.PipeWriter, error) {
	f.s3WriterCompleteCh = make(chan error, 1)
	pr, pw := io.Pipe()

	client, err := f.location.fileSystem.backendClient()
	if err != nil {
		return nil, err
	}
	partSize, err := f.resolveUploadPartSize()
	if err != nil {
		return nil, err
	}
	uploader := transfermanager.New(client, withUploadPartSize(partSize))
	ctx, cancel := context.WithCancel(context.Background())
	f.cancelFunc = cancel
	input := uploadObjectInput(f)
	input.Body = pr

	go func(input *transfermanager.UploadObjectInput) {
		defer cancel()
		_, err := uploader.UploadObject(ctx, input)
		if err != nil {
			_ = pw.CloseWithError(err)
		}
		f.s3WriterCompleteCh <- err
	}(input)

	return pw, nil
}

func (f *File) getUploadPartitionSize() int64 {
	partSize := defaultPartitionSize
	opts := f.location.fileSystem.options
	if opts.UploadPartitionSize != 0 {
		partSize = opts.UploadPartitionSize
	}

	return partSize
}

func (f *File) getDownloadPartitionSize() int64 {
	partSize := defaultPartitionSize
	opts := f.location.fileSystem.options
	if opts.DownloadPartitionSize != 0 {
		partSize = opts.DownloadPartitionSize
	}

	return partSize
}

// resolveUploadPartSize resolves the configured upload partition size, rejecting a value below
// the 5MB minimum S3 enforces for all but the last part of a multipart upload. manager.Uploader
// rejected this locally; transfermanager.Options carries no such floor, so without this check an
// undersized value would surface late, as a remote EntityTooSmall error.
func (f *File) resolveUploadPartSize() (int64, error) {
	partSize := f.getUploadPartitionSize()
	if partSize < minUploadPartSize {
		return 0, fmt.Errorf("upload partition size must be at least %d bytes", minUploadPartSize)
	}

	return partSize, nil
}

// withUploadPartSize sets both the per-part size and the multipart threshold to partSize. Setting
// them equal replicates manager.Uploader's PartSize field, which served both purposes: today's
// default (32MB) exceeds transfermanager's default MultipartUploadThreshold (16MB), and leaving
// them apart would silently switch objects between 16MB and 32MB from a single PutObject to a
// multipart upload, changing the ETag format for anything currently below 32MB.
func withUploadPartSize(partSize int64) func(*transfermanager.Options) {
	return func(o *transfermanager.Options) {
		o.PartSizeBytes = partSize
		o.MultipartUploadThreshold = partSize
	}
}

func withDownloadPartSize(partSize int64) func(*transfermanager.Options) {
	return func(o *transfermanager.Options) {
		o.PartSizeBytes = partSize
	}
}

// disableChecksumValidation preserves manager.Downloader's prior behavior of never requesting a
// checksum on GetObject. Left at transfermanager's default, DownloadObjectInput.ChecksumMode is
// implicitly ENABLED on every request; AWS S3 and MinIO accept the added x-amz-checksum-mode
// header, but an S3-compatible provider that doesn't recognize it could reject the request
// outright, a regression a purely additive migration like this one shouldn't introduce.
func disableChecksumValidation(o *transfermanager.Options) {
	o.DisableChecksumValidation = true
}
