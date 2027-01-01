package azure

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/suite"

	"github.com/c2fo/vfs/v7/backend/azure/mocks"
)

type sameFileTestSuite struct {
	suite.Suite
}

func TestSameFile(t *testing.T) {
	suite.Run(t, new(sameFileTestSuite))
}

func (s *sameFileTestSuite) file(client Client, container, filePath string) *File {
	f, err := (&FileSystem{client: client, options: &Options{}}).NewFile(container, filePath)
	s.Require().NoError(err)
	return f.(*File)
}

// TestMoveAcrossFileSystems moves between equal container and blob names through two clients that don't reveal their
// server.
func (s *sameFileTestSuite) TestMoveAcrossFileSystems() {
	now := time.Now()
	blob := func(etag string) *BlobProperties {
		return &BlobProperties{ETag: etag, Size: new(int64(4)), LastModified: &now}
	}
	badGateway := &azcore.ResponseError{StatusCode: http.StatusBadGateway}
	tests := []struct {
		name                 string
		source, target       *BlobProperties
		sourceErr, targetErr error
		expectMove           bool
		expectedErr          error
	}{
		{name: "one blob", source: blob("a"), target: blob("a")},
		{name: "different blobs", source: blob("a"), target: blob("b"), expectMove: true},
		{name: "missing target", source: blob("a"), targetErr: errBlobNotFound, expectMove: true},
		{
			name: "target that may not be read", source: blob("a"),
			targetErr: &azcore.ResponseError{StatusCode: http.StatusForbidden}, expectMove: true,
		},
		{name: "failed target lookup", source: blob("a"), targetErr: badGateway, expectedErr: badGateway},
		{name: "failed source lookup", target: blob("a"), sourceErr: badGateway, expectedErr: badGateway},
	}
	for _, tt := range tests {
		for _, toLocation := range []bool{false, true} {
			s.Run(fmt.Sprintf("%s, toLocation=%v", tt.name, toLocation), func() {
				sourceClient, targetClient := mocks.NewClient(s.T()), mocks.NewClient(s.T())
				sourceClient.EXPECT().Properties("container", "/file.txt").Return(tt.source, tt.sourceErr).Maybe()
				targetClient.EXPECT().Properties("container", "/file.txt").Return(tt.target, tt.targetErr).Maybe()
				// without these expectations, a copy or delete fails the test
				if tt.expectMove {
					sourceClient.EXPECT().Copy(mock.Anything, mock.Anything).Return(nil).Once()
					sourceClient.EXPECT().Delete(mock.Anything).Return(nil).Once()
				}

				source := s.file(sourceClient, "container", "/file.txt")
				target := s.file(targetClient, "container", "/file.txt")
				var err error
				if toLocation {
					_, err = source.MoveToLocation(target.Location())
				} else {
					err = source.MoveToFile(target)
				}
				if tt.expectedErr != nil {
					s.Require().ErrorIs(err, tt.expectedErr)
				} else {
					s.Require().NoError(err)
				}
			})
		}
	}
}

// TestUncommittedTargetWriteIsDiscarded relies on the mock failing the test if the write is uploaded.
func (s *sameFileTestSuite) TestUncommittedTargetWriteIsDiscarded() {
	client := mocks.NewClient(s.T())
	client.EXPECT().Properties("container", "/file.txt").Return(&BlobProperties{Size: new(int64(4))}, nil).Maybe()
	source := s.file(client, "container", "/file.txt")
	target, err := source.location.NewFile("file.txt")
	s.Require().NoError(err)
	_, err = target.Write([]byte("draft"))
	s.Require().NoError(err)

	s.Require().NoError(source.MoveToFile(target))
}

func (s *sameFileTestSuite) TestSameServer() {
	tests := []struct {
		name     string
		a, b     Options
		expected bool
	}{
		{name: "other credentials", a: Options{AccountName: "one"}, b: Options{AccountName: "one", TenantID: "tenant"}, expected: true},
		{
			name: "default and explicit service URL", a: Options{AccountName: "one"},
			b: Options{AccountName: "one", ServiceURL: "https://one.blob.core.windows.net"}, expected: true,
		},
		{
			name: "service URL spelled differently", a: Options{AccountName: "one"},
			b: Options{ServiceURL: "https://ONE.blob.core.windows.net/"}, expected: true,
		},
		{name: "other account", a: Options{AccountName: "one"}, b: Options{AccountName: "two"}},
		{name: "other service", a: Options{AccountName: "one"}, b: Options{AccountName: "one", ServiceURL: "http://localhost:10000"}},
		{name: "invalid service URL", a: Options{ServiceURL: ":"}, b: Options{ServiceURL: ":"}},
	}
	for i := range tests {
		tt := &tests[i]
		s.Run(tt.name, func() {
			s.Equal(tt.expected, sameServer(&FileSystem{options: &tt.a}, &FileSystem{options: &tt.b}))
		})
	}
}

func (s *sameFileTestSuite) TestOtherNamesAreNotTheSame() {
	source := s.file(mocks.NewClient(s.T()), "container", "/file.txt")
	for _, target := range []*File{
		s.file(mocks.NewClient(s.T()), "other", "/file.txt"),
		s.file(mocks.NewClient(s.T()), "container", "/other.txt"),
	} {
		kept, err := source.keepIfSame(target)
		s.Require().NoError(err)
		s.False(kept)
	}
}
