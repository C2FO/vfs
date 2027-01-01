package s3

import (
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"

	"github.com/c2fo/vfs/v7"
	"github.com/c2fo/vfs/v7/backend/internal/samefile"
)

// objectID identifies the current version of an object.
type objectID struct {
	etag, version  string
	size, modified int64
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
	head, err := f.getHeadObject()
	if err != nil {
		return objectID{}, err
	}
	return objectID{
		etag:     aws.ToString(head.ETag),
		version:  aws.ToString(head.VersionId),
		size:     aws.ToInt64(head.ContentLength),
		modified: aws.ToTime(head.LastModified).UnixNano(),
	}, nil
}

// isUnavailable reports whether err means the object is missing or may not be read.
func isUnavailable(err error) bool {
	if errors.Is(err, vfs.ErrNotExist) {
		return true
	}
	var resp interface{ HTTPStatusCode() int }
	if !errors.As(err, &resp) {
		return false
	}
	switch resp.HTTPStatusCode() {
	case http.StatusNotFound, http.StatusForbidden, http.StatusUnauthorized:
		return true
	}
	return false
}

// sameServer reports whether both file systems are known to reach the same server, where a bucket name is unique.
func sameServer(a, b *FileSystem) bool {
	serverA, okA := a.server()
	serverB, okB := b.server()
	return okA && okB && serverA == serverB
}

// server names the server the client talks to. It returns false when a custom client doesn't reveal it.
func (fs *FileSystem) server() (string, bool) {
	client, err := fs.Client()
	if err != nil {
		return "", false
	}
	c, ok := client.(*s3.Client)
	if !ok {
		return "", false
	}
	opts := c.Options()
	return serverName(aws.ToString(opts.BaseEndpoint), opts.Region), true
}

// serverName reduces every AWS endpoint to its partition, because a bucket can be reached through any of them.
// Another endpoint is its own server.
func serverName(endpoint, region string) string {
	if endpoint == "" {
		return partition(region)
	}
	u, err := url.Parse(endpoint)
	if err != nil || u.Host == "" {
		return endpoint
	}
	host := strings.ToLower(u.Hostname())
	switch {
	case strings.HasSuffix(host, ".amazonaws.com.cn"):
		return "aws-cn"
	case strings.HasSuffix(host, ".amazonaws.com") && strings.Contains(host, "us-gov-"):
		return "aws-us-gov"
	case strings.HasSuffix(host, ".amazonaws.com"):
		return "aws"
	}
	return strings.ToLower(u.Scheme+"://"+u.Host) + strings.TrimRight(u.Path, "/")
}

// partition returns the AWS partition of a region. Bucket names are only unique within one.
func partition(region string) string {
	switch {
	case strings.HasPrefix(region, "cn-"):
		return "aws-cn"
	case strings.HasPrefix(region, "us-gov-"):
		return "aws-us-gov"
	case strings.Contains(region, "-iso"), strings.HasPrefix(region, "eusc-"):
		// isolated and sovereign partitions: the region is specific enough
		return region
	}
	return "aws"
}
