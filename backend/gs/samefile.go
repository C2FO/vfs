package gs

import (
	"errors"
	"fmt"
	"net/http"

	"cloud.google.com/go/storage"
	"google.golang.org/api/googleapi"

	"github.com/c2fo/vfs/v7"
	"github.com/c2fo/vfs/v7/backend/internal/samefile"
)

// objectID identifies the current version of an object. A generation is only unique within one server, so the size,
// checksum and creation time are compared too.
type objectID struct {
	generation, metageneration int64
	size, created              int64
	crc32c                     uint32
}

// move copies f to target and deletes f, unless both name the same object. It returns true once target holds the contents.
func (f *File) move(target vfs.File) (bool, error) {
	var check *samefile.Check[objectID]
	if t, ok := target.(*File); ok && f.key == t.key && f.location.Authority().String() == t.location.Authority().String() {
		check = &samefile.Check[objectID]{
			Server:      func() samefile.Server { return compareServers(f.location.fileSystem, t.location.fileSystem) },
			Source:      f.objectID,
			Target:      t.objectID,
			Unavailable: isUnavailable,
		}
	}
	copied, err := samefile.Move(f, target, check)
	if errors.Is(err, storage.ErrObjectNotExist) && !errors.Is(err, vfs.ErrNotExist) {
		err = fmt.Errorf("%w: %w", vfs.ErrNotExist, err)
	}
	return copied, err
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

// compareServers compares the servers two file systems reach. A bucket name is unique within one.
func compareServers(a, b *FileSystem) samefile.Server {
	if a == b {
		return samefile.Same
	}
	endpointA, okA := a.endpoint()
	endpointB, okB := b.endpoint()
	if okA && okB && endpointA == endpointB {
		return samefile.Same
	}
	if !okA && !okB {
		clientA, errA := a.Client()
		clientB, errB := b.Client()
		if errA == nil && errB == nil && clientA == clientB {
			return samefile.Same
		}
	}
	// two endpoints may be two names for one server
	return samefile.Unknown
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
