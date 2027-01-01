package azure

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/streaming"
	"github.com/Azure/azure-sdk-for-go/sdk/storage/azblob/blob"
	"github.com/Azure/azure-sdk-for-go/sdk/storage/azblob/blockblob"
	"github.com/Azure/azure-sdk-for-go/sdk/storage/azblob/container"

	"github.com/c2fo/vfs/v7"
	"github.com/c2fo/vfs/v7/backend/azure/types"
	"github.com/c2fo/vfs/v7/utils"
)

type Client = types.Client

const defaultUploadStreamBlockSize = 8 * 1024 * 1024

var _ types.BlobStreamer = (*DefaultClient)(nil)

// DefaultClient is the main implementation that actually makes the calls to Azure Blob Storage
type DefaultClient struct {
	serviceURL            *url.URL
	credential            any
	uploadStreamBlockSize int64
}

// NewClient initializes a new DefaultClient
func NewClient(options *Options) (*DefaultClient, error) {
	credential, err := options.Credential()
	if err != nil {
		return nil, err
	}

	serviceURL := options.ServiceURL
	if serviceURL == "" {
		if options.AccountName == "" {
			serviceURL = "https://blob.core.windows.net"
		} else {
			serviceURL = fmt.Sprintf("https://%s.blob.core.windows.net", options.AccountName)
		}
	}
	u, err := url.Parse(serviceURL)
	if err != nil {
		return nil, err
	}

	return &DefaultClient{serviceURL: u, credential: credential}, nil
}

func (a *DefaultClient) newContainerClient(containerURL string) (*container.Client, error) {
	containerURL = a.serviceURL.JoinPath(containerURL).String()

	switch cred := a.credential.(type) {
	case azcore.TokenCredential:
		return container.NewClient(containerURL, cred, nil)
	case *container.SharedKeyCredential:
		return container.NewClientWithSharedKeyCredential(containerURL, cred, nil)
	default:
		return container.NewClientWithNoCredential(containerURL, nil)
	}
}

// Properties fetches the properties for the blob specified by the parameters containerURI and filePath
func (a *DefaultClient) Properties(containerURI, filePath string) (*BlobProperties, error) {
	cli, err := a.newContainerClient(containerURI)
	if err != nil {
		return nil, err
	}

	if filePath == "" {
		// this is only used to check for the existence of a container so we don't care about anything but the
		// error
		_, err := cli.GetProperties(context.Background(), nil)
		if err != nil {
			return nil, err
		}
		return nil, nil
	}

	blobURL := cli.NewBlockBlobClient(utils.RemoveLeadingSlash(filePath))
	resp, err := blobURL.GetProperties(context.Background(), nil)
	if err != nil {
		return nil, err
	}
	return NewBlobProperties(resp), nil
}

// Upload uploads a new file to Azure Blob Storage
func (a *DefaultClient) Upload(file vfs.File, content io.ReadSeeker, contentType string) error {
	cli, err := a.newContainerClient(file.Location().Authority().String())
	if err != nil {
		return err
	}
	blobURL := cli.NewBlockBlobClient(utils.RemoveLeadingSlash(file.Path()))
	var opts *blockblob.UploadOptions
	if contentType != "" {
		opts = &blockblob.UploadOptions{
			HTTPHeaders: &blob.HTTPHeaders{BlobContentType: &contentType},
		}
	}
	_, err = blobURL.Upload(context.Background(), streaming.NopCloser(content), opts)
	return err
}

// SetMetadata sets the given metadata for the blob
func (a *DefaultClient) SetMetadata(file vfs.File, metadata map[string]*string) error {
	cli, err := a.newContainerClient(file.Location().Authority().String())
	if err != nil {
		return err
	}
	blobURL := cli.NewBlockBlobClient(utils.RemoveLeadingSlash(file.Path()))
	_, err = blobURL.SetMetadata(context.Background(), metadata, nil)
	return err
}

// UploadStream streams content into a block blob without requiring a seekable reader.
func (a *DefaultClient) UploadStream(ctx context.Context, file vfs.File, content io.Reader, contentType string) error {
	cli, err := a.newContainerClient(file.Location().Authority().String())
	if err != nil {
		return err
	}
	blobURL := cli.NewBlockBlobClient(utils.RemoveLeadingSlash(file.Path()))
	blockSize := a.uploadStreamBlockSize
	if blockSize <= 0 {
		blockSize = defaultUploadStreamBlockSize
	}
	opts := &blockblob.UploadStreamOptions{
		BlockSize: blockSize,
	}
	if contentType != "" {
		opts.HTTPHeaders = &blob.HTTPHeaders{BlobContentType: new(contentType)}
	}
	_, err = blobURL.UploadStream(ctx, content, opts)
	return err
}

// Download returns an io.ReadCloser for the given vfs.File
func (a *DefaultClient) Download(file vfs.File) (io.ReadCloser, error) {
	return a.DownloadRange(context.Background(), file, 0)
}

// DownloadRange returns an io.ReadCloser for the given vfs.File starting at byte offset.
func (a *DefaultClient) DownloadRange(ctx context.Context, file vfs.File, offset int64) (io.ReadCloser, error) {
	cli, err := a.newContainerClient(file.Location().Authority().String())
	if err != nil {
		return nil, err
	}
	blobURL := cli.NewBlockBlobClient(utils.RemoveLeadingSlash(file.Path()))
	var opts *blob.DownloadStreamOptions
	if offset > 0 {
		opts = &blob.DownloadStreamOptions{
			Range: blob.HTTPRange{Offset: offset},
		}
	}
	get, err := blobURL.DownloadStream(ctx, opts)
	if err != nil {
		return nil, err
	}
	return get.Body, nil
}

// Copy copies srcFile to the destination tgtFile within Azure Blob Storage.  Note that in the case where we get
// encoded spaces in the file name (i.e. %20) the '%' must be encoded or the copy command will return a not found
// error.
func (a *DefaultClient) Copy(srcFile, tgtFile vfs.File) error {
	// Can't use url.PathEscape here since that will escape everything (even the directory separators)
	srcURL := strings.ReplaceAll(srcFile.Path(), "%", "%25")
	srcURL = a.serviceURL.JoinPath(srcFile.Location().Authority().String(), srcURL).String()

	tgtURL := tgtFile.Location().Authority().String()

	cli, err := a.newContainerClient(tgtURL)
	if err != nil {
		return err
	}
	blobURL := cli.NewBlockBlobClient(utils.RemoveLeadingSlash(tgtFile.Path()))
	ctx := context.Background()
	resp, err := blobURL.StartCopyFromURL(ctx, srcURL, nil)
	if err != nil {
		return err
	}

	for *resp.CopyStatus == blob.CopyStatusTypePending {
		time.Sleep(2 * time.Second)
	}

	if *resp.CopyStatus == blob.CopyStatusTypeSuccess {
		return nil
	}

	return errors.New("copy failed")
}

// List will return a listing of the contents of the given location.  Each item in the list will contain the full key
// as specified by the azure blob (including the virtual 'path').
func (a *DefaultClient) List(l vfs.Location) ([]string, error) {
	cli, err := a.newContainerClient(l.Authority().String())
	if err != nil {
		return []string{}, err
	}

	pager := cli.NewListBlobsHierarchyPager("/", &container.ListBlobsHierarchyOptions{
		Prefix:  new(utils.RemoveLeadingSlash(l.Path())),
		Include: container.ListBlobsInclude{Metadata: true, Tags: true},
	})
	ctx := context.Background()
	var list []string
	for pager.More() {
		listBlob, err := pager.NextPage(ctx)
		if err != nil {
			return []string{}, err
		}

		for i := range listBlob.Segment.BlobItems {
			list = append(list, *listBlob.ListBlobsHierarchySegmentResponse.Segment.BlobItems[i].Name)
		}
	}
	return list, nil
}

// Delete deletes the given file from Azure Blob Storage.
func (a *DefaultClient) Delete(file vfs.File) error {
	cli, err := a.newContainerClient(file.Location().Authority().String())
	if err != nil {
		return err
	}
	blobURL := cli.NewBlockBlobClient(utils.RemoveLeadingSlash(file.Path()))
	_, err = blobURL.Delete(context.Background(), nil)
	return err
}

// DeleteAllVersions deletes all the versions of the given file from Azure Blob Storage.
// First the file blob is deleted, then each version of the blob is deleted.
// If soft deletion is enabled for blobs in the storage account, each version will be marked for deletion and will be
// permanently deleted by Azure as per the soft deletion policy.
func (a *DefaultClient) DeleteAllVersions(file vfs.File) error {
	_, err := a.purgeVersions(file)
	return err
}

// versionPurger is an optional client operation that reports how many versions it deleted. File.Delete needs the count
// to tell a blob that has only older versions left from one that doesn't exist.
type versionPurger interface {
	purgeVersions(file vfs.File) (int, error)
}

func (a *DefaultClient) purgeVersions(file vfs.File) (int, error) {
	cli, err := a.newContainerClient(file.Location().Authority().String())
	if err != nil {
		return 0, err
	}
	blobURL := cli.NewBlockBlobClient(utils.RemoveLeadingSlash(file.Path()))

	versions, err := a.getBlobVersions(cli, utils.RemoveLeadingSlash(file.Path()))
	if err != nil {
		return 0, err
	}

	for _, version := range versions {
		// Delete a specific version
		cli, err := blobURL.WithVersionID(*version)
		if err != nil {
			return 0, err
		}
		_, err = cli.Delete(context.Background(), nil)
		if err != nil {
			return 0, err
		}
	}

	return len(versions), nil
}

func (a *DefaultClient) getBlobVersions(cli *container.Client, blobName string) ([]*string, error) {
	ctx := context.Background()
	pager := cli.NewListBlobsFlatPager(&container.ListBlobsFlatOptions{
		Prefix:  &blobName,
		Include: container.ListBlobsInclude{Versions: true},
	})
	var versions []*string
	var pastBlob bool
	// Names are listed in order and the exact name sorts first, so once another appears we're done.
	for !pastBlob && pager.More() {
		listBlob, err := pager.NextPage(ctx)
		if err != nil {
			return []*string{}, err
		}

		for _, item := range listBlob.Segment.BlobItems {
			// Prefix also matches other blobs, such as "a.txt.bak" for "a.txt".
			if item.Name == nil || *item.Name != blobName {
				pastBlob = true
				continue
			}
			if item.VersionID != nil {
				versions = append(versions, item.VersionID)
			}
		}
	}
	return versions, nil
}

// GetClient returns a container.Client for the given container name and options
func GetClient(containerStr string, opts *Options) (*container.Client, error) {
	client, err := NewClient(opts)
	if err != nil {
		return nil, err
	}

	return client.newContainerClient(containerStr)
}
