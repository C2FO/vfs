package s3

import (
	"errors"
	"net/http"
	"net/url"
	"reflect"
	"regexp"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"

	"github.com/c2fo/vfs/v7"
	"github.com/c2fo/vfs/v7/backend/internal/samefile"
)

var errNoMetadata = errors.New("the client returned no metadata")

// objectID identifies the current version of an object.
type objectID struct {
	etag, version  string
	size, modified int64
}

// move copies f to target and deletes f, unless both name the same object. It returns true once target holds the contents.
func (f *File) move(target vfs.File) (bool, error) {
	t, ok := target.(*File)
	if !ok || f.key != t.key || f.location.Authority().String() != t.location.Authority().String() {
		return samefile.Move[objectID](f, target, nil)
	}
	return samefile.Move(f, target, &samefile.Check[objectID]{
		Server:      func() samefile.Server { return compareServers(f.location.fileSystem, t.location.fileSystem) },
		Source:      f.objectID,
		Target:      t.objectID,
		Unavailable: isUnavailable,
		Identifies:  func(id objectID) bool { return id.etag != "" },
	})
}

func (f *File) objectID() (objectID, error) {
	head, err := f.getHeadObject()
	if err != nil {
		return objectID{}, err
	}
	if head == nil {
		return objectID{}, errNoMetadata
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

// compareServers compares the servers two file systems reach. A bucket name is unique within one.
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
	serverA, serverB := serverOf(clientA), serverOf(clientB)
	switch {
	case serverA.name == "" || serverB.name == "":
		return samefile.Unknown
	case serverA == serverB:
		return samefile.Same
	case serverA.aws && serverB.aws:
		return samefile.Different
	}
	// two other endpoints may be two names for one server
	return samefile.Unknown
}

// server names the server a client talks to: an AWS partition or an endpoint.
type server struct {
	name string
	aws  bool
}

// defaultResolver is the type of resolver a client has unless the caller replaced it.
var defaultResolver = reflect.TypeOf(s3.NewDefaultEndpointResolverV2())

// serverOf returns the server a client talks to, or an empty one when the client doesn't reveal it.
func serverOf(client Client) server {
	c, ok := client.(*s3.Client)
	if !ok {
		return server{}
	}
	opts := c.Options()
	// a custom resolver can send requests anywhere
	if opts.EndpointResolver != nil || //nolint:staticcheck // deprecated, but callers can still set it
		reflect.TypeOf(opts.EndpointResolverV2) != defaultResolver {
		return server{}
	}
	return endpointServer(aws.ToString(opts.BaseEndpoint), opts.Region)
}

// awsEndpoint matches the host names of S3 itself, but not those of other services hosted on AWS, such as a load balancer
// in front of an S3-compatible server. Its groups are the region, if the name has one, and the China suffix.
var awsEndpoint = regexp.MustCompile(
	`^(?:[^/]+\.)?s3(?:-fips|-accelerate)?(?:\.dualstack)?(?:[.-]([a-z]{2,4}(?:-[a-z]+)+-\d+))?(?:\.vpce)?\.amazonaws\.com(\.cn)?$`)

// endpointServer reduces every AWS endpoint to its partition, because a bucket can be reached through any of them.
// Another endpoint is its own server.
func endpointServer(endpoint, region string) server {
	if endpoint == "" {
		return server{name: partition(region), aws: true}
	}
	u, err := url.Parse(endpoint)
	if err != nil || u.Host == "" {
		return server{name: endpoint}
	}
	if m := awsEndpoint.FindStringSubmatch(strings.ToLower(u.Hostname())); m != nil {
		if m[2] != "" {
			return server{name: "aws-cn", aws: true}
		}
		return server{name: partition(m[1]), aws: true}
	}
	return server{name: strings.ToLower(u.Scheme+"://"+u.Host) + strings.TrimRight(u.Path, "/")}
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
