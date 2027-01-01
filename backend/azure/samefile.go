package azure

import (
	"errors"
	"net/http"
	"strings"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/storage/azblob/bloberror"

	"github.com/c2fo/vfs/v7/backend/internal/samefile"
)

// blobID identifies the current version of a blob.
type blobID struct {
	etag           string
	size, modified int64
}

// keepIfSame completes a move of f onto target, and returns true, when both name the same blob.
func (f *File) keepIfSame(target *File) (bool, error) {
	if f.Path() != target.Path() || f.location.Authority().String() != target.location.Authority().String() {
		return false, nil
	}
	return samefile.KeepIfSame(f, target, samefile.Check[blobID]{
		SameServer: func() bool {
			return f.location.fileSystem == target.location.fileSystem ||
				sameServer(f.location.fileSystem, target.location.fileSystem)
		},
		Source:      f.blobID,
		Target:      target.blobID,
		Unavailable: isUnavailable,
	})
}

func (f *File) blobID() (blobID, error) {
	client, err := f.location.fileSystem.Client()
	if err != nil {
		return blobID{}, err
	}
	props, err := client.Properties(f.location.Authority().String(), f.Path())
	if err != nil {
		return blobID{}, err
	}
	id := blobID{etag: props.ETag}
	if props.Size != nil {
		id.size = *props.Size
	}
	if props.LastModified != nil {
		id.modified = props.LastModified.UnixNano()
	}
	return id, nil
}

// isUnavailable reports whether err means the blob is missing or may not be read.
func isUnavailable(err error) bool {
	if bloberror.HasCode(err, bloberror.BlobNotFound) {
		return true
	}
	resp, ok := errors.AsType[*azcore.ResponseError](err)
	if !ok {
		return false
	}
	switch resp.StatusCode {
	case http.StatusNotFound, http.StatusForbidden, http.StatusUnauthorized:
		return true
	}
	return false
}

// sameServer reports whether both file systems are known to use the same service URL, where a container name is unique.
func sameServer(a, b *FileSystem) bool {
	serverA, okA := a.server()
	serverB, okB := b.server()
	return okA && okB && serverA == serverB
}

// server returns the service URL the client uses. It returns false when a custom client doesn't reveal it.
func (fs *FileSystem) server() (string, bool) {
	client, err := fs.Client()
	if err != nil {
		return "", false
	}
	c, ok := client.(*DefaultClient)
	if !ok || c.serviceURL == nil {
		return "", false
	}
	u := c.serviceURL
	return strings.ToLower(u.Scheme+"://"+u.Host) + strings.TrimRight(u.Path, "/"), true
}
