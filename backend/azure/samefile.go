package azure

import (
	"errors"
	"net/http"
	"strings"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/storage/azblob/bloberror"

	"github.com/c2fo/vfs/v8"
	"github.com/c2fo/vfs/v8/backend/internal/samefile"
)

var errNoProperties = errors.New("the client returned no properties")

// blobID identifies the current version of a blob.
type blobID struct {
	etag           string
	size, modified int64
}

// move copies f to target and deletes f, unless both name the same blob. It returns true once target holds the contents.
func (f *File) move(target vfs.File) (bool, error) {
	t, ok := target.(*File)
	if !ok || f.Path() != t.Path() || f.location.Authority().String() != t.location.Authority().String() {
		return samefile.Move[blobID](f, target, nil)
	}
	return samefile.Move(f, target, &samefile.Check[blobID]{
		Server:      func() samefile.Server { return compareServers(f.location.fileSystem, t.location.fileSystem) },
		Source:      f.blobID,
		Target:      t.blobID,
		Unavailable: isUnavailable,
		Identifies:  func(id blobID) bool { return id.etag != "" },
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
	if props == nil {
		return blobID{}, errNoProperties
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

// compareServers compares the accounts two file systems reach. A container name is unique within one.
func compareServers(a, b *FileSystem) samefile.Server {
	if a == b {
		return samefile.Same
	}
	clientA, errA := a.Client()
	clientB, errB := b.Client()
	if errA != nil || errB != nil {
		return samefile.Unknown
	}
	if samefile.SameClient(clientA, clientB) {
		return samefile.Same
	}
	serverA, serverB := serviceURL(clientA), serviceURL(clientB)
	switch {
	case serverA == "" || serverB == "":
		return samefile.Unknown
	case serverA == serverB:
		return samefile.Same
	}
	accountA, accountB := publicAccount(serverA), publicAccount(serverB)
	if accountA != "" && accountB != "" && accountA != accountB {
		return samefile.Different
	}
	// two other URLs, such as custom domains, may be two names for one account
	return samefile.Unknown
}

// serviceURL returns the service URL a client uses, or "" when the client doesn't reveal it.
func serviceURL(client Client) string {
	c, ok := client.(*DefaultClient)
	if !ok || c.serviceURL == nil {
		return ""
	}
	u := c.serviceURL
	return strings.ToLower(u.Scheme+"://"+u.Host) + strings.TrimRight(u.Path, "/")
}

// publicAccount returns the account named by a public Azure service URL, or "" for any other URL.
func publicAccount(service string) string {
	_, host, _ := strings.Cut(service, "://")
	account, ok := strings.CutSuffix(host, ".blob.core.windows.net")
	if !ok {
		return ""
	}
	return strings.TrimSuffix(account, "-secondary")
}
