package gs

import (
	"errors"
	"net/http"

	"cloud.google.com/go/storage"
	"google.golang.org/api/googleapi"

	"github.com/c2fo/vfs/v7/backend/internal/samefile"
)

// objectID identifies the current version of an object. A generation is only unique within one server, so the size,
// checksum and creation time are compared too.
type objectID struct {
	generation, metageneration int64
	size, created              int64
	crc32c                     uint32
}

// keepIfSame completes a move of f onto target, and returns true, when both name the same object.
func (f *File) keepIfSame(target *File) (bool, error) {
	if f.key != target.key || f.location.Authority().String() != target.location.Authority().String() {
		return false, nil
	}
	return samefile.KeepIfSame(f, target, samefile.Check[objectID]{
		SameServer: func() bool {
			return f.location.fileSystem == target.location.fileSystem ||
				sameServer(f.location.fileSystem, target.location.fileSystem)
		},
		Source:      f.objectID,
		Target:      target.objectID,
		Unavailable: isUnavailable,
	})
}

func (f *File) objectID() (objectID, error) {
	attrs, err := f.getObjectAttrs()
	if err != nil {
		return objectID{}, err
	}
	return objectID{
		generation:     attrs.Generation,
		metageneration: attrs.Metageneration,
		size:           attrs.Size,
		created:        attrs.Created.UnixNano(),
		crc32c:         attrs.CRC32C,
	}, nil
}

// isUnavailable reports whether err means the object is missing or may not be read.
func isUnavailable(err error) bool {
	if errors.Is(err, storage.ErrObjectNotExist) || errors.Is(err, storage.ErrBucketNotExist) {
		return true
	}
	apiErr, ok := errors.AsType[*googleapi.Error](err)
	if !ok {
		return false
	}
	switch apiErr.Code {
	case http.StatusNotFound, http.StatusForbidden, http.StatusUnauthorized:
		return true
	}
	return false
}

// sameServer reports whether both file systems are known to reach the same server, where a bucket name is unique.
func sameServer(a, b *FileSystem) bool {
	endpointA, okA := a.endpoint()
	endpointB, okB := b.endpoint()
	return okA && okB && endpointA == endpointB
}

// endpoint returns the endpoint option the client is created with, or "" for the default. It returns false for a client
// the caller supplied, which doesn't reveal its endpoint.
func (fs *FileSystem) endpoint() (string, bool) {
	fs.clientMu.Lock()
	defer fs.clientMu.Unlock()

	if fs.client != nil && !fs.clientFromOptions {
		return "", false
	}
	opts := fs.options
	if opts.ImpersonateServiceAccount != "" || opts.APIKey != "" || opts.CredentialFile != "" {
		// parseClientOptions ignores Endpoint here
		return "", true
	}
	return opts.Endpoint, true
}
