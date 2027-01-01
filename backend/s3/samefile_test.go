package s3

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/suite"

	"github.com/c2fo/vfs/v7/backend/s3/mocks"
)

// statusError is an SDK error that carries an HTTP status.
type statusError int

func (e statusError) Error() string       { return fmt.Sprintf("status %d", int(e)) }
func (e statusError) HTTPStatusCode() int { return int(e) }

type sameFileTestSuite struct {
	suite.Suite
}

func TestSameFile(t *testing.T) {
	suite.Run(t, new(sameFileTestSuite))
}

func (s *sameFileTestSuite) file(client Client, bucketName, key string) *File {
	f, err := (&FileSystem{client: client}).NewFile(bucketName, key)
	s.Require().NoError(err)
	return f.(*File)
}

func head(etag string, modified time.Time) *s3.HeadObjectOutput {
	return &s3.HeadObjectOutput{ETag: aws.String(etag), ContentLength: aws.Int64(4), LastModified: &modified}
}

// TestMoveAcrossFileSystems moves between equal bucket and key names through two clients that don't reveal their server.
func (s *sameFileTestSuite) TestMoveAcrossFileSystems() {
	now := time.Now()
	tests := []struct {
		name                 string
		source, target       *s3.HeadObjectOutput
		sourceErr, targetErr error
		expectMove           bool
		expectedErr          error
	}{
		{name: "one object", source: head("a", now), target: head("a", now)},
		{name: "different contents", source: head("a", now), target: head("b", now), expectMove: true},
		{name: "written at different times", source: head("a", now), target: head("a", now.Add(time.Second)), expectMove: true},
		{name: "missing target", source: head("a", now), targetErr: &types.NotFound{}, expectMove: true},
		{name: "target that may not be read", source: head("a", now), targetErr: statusError(http.StatusForbidden), expectMove: true},
		{
			name: "failed target lookup", source: head("a", now), targetErr: statusError(http.StatusBadGateway),
			expectedErr: statusError(http.StatusBadGateway),
		},
		{
			name: "failed source lookup", target: head("a", now), sourceErr: statusError(http.StatusBadGateway),
			expectedErr: statusError(http.StatusBadGateway),
		},
	}
	for _, tt := range tests {
		for _, toLocation := range []bool{false, true} {
			s.Run(fmt.Sprintf("%s, toLocation=%v", tt.name, toLocation), func() {
				sourceClient, targetClient := mocks.NewClient(s.T()), mocks.NewClient(s.T())
				sourceClient.EXPECT().HeadObject(mock.Anything, mock.Anything).Return(tt.source, tt.sourceErr).Maybe()
				targetClient.EXPECT().HeadObject(mock.Anything, mock.Anything).Return(tt.target, tt.targetErr).Maybe()
				// without these expectations, a copy or delete fails the test
				if tt.expectMove {
					sourceClient.EXPECT().CopyObject(mock.Anything, mock.Anything).Return(&s3.CopyObjectOutput{}, nil).Once()
					sourceClient.EXPECT().DeleteObject(mock.Anything, mock.Anything).Return(&s3.DeleteObjectOutput{}, nil).Once()
				}

				source := s.file(sourceClient, "bucket", "/file.txt")
				target := s.file(targetClient, "bucket", "/file.txt")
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

func (s *sameFileTestSuite) TestSameServer() {
	tests := []struct {
		name     string
		a, b     Options
		expected bool
	}{
		{name: "other credentials", a: Options{Region: "us-east-1", AccessKeyID: "a"}, b: Options{Region: "us-east-1"}, expected: true},
		{name: "other region", a: Options{Region: "us-east-1"}, b: Options{Region: "eu-west-1"}, expected: true},
		{name: "China partition", a: Options{Region: "us-east-1"}, b: Options{Region: "cn-north-1"}},
		{name: "GovCloud partition", a: Options{Region: "us-east-1"}, b: Options{Region: "us-gov-west-1"}},
		{name: "isolated partition", a: Options{Region: "us-east-1"}, b: Options{Region: "us-iso-east-1"}},
		{
			name: "default and explicit endpoint", a: Options{Region: "us-east-1"},
			b: Options{Region: "us-east-1", Endpoint: "https://s3.us-east-1.amazonaws.com"}, expected: true,
		},
		{
			name: "explicit China endpoint", a: Options{Region: "cn-north-1"},
			b: Options{Region: "cn-north-1", Endpoint: "https://s3.cn-north-1.amazonaws.com.cn"}, expected: true,
		},
		{
			name: "explicit GovCloud endpoint", a: Options{Region: "us-gov-west-1"},
			b: Options{Region: "us-gov-west-1", Endpoint: "https://s3.us-gov-west-1.amazonaws.com"}, expected: true,
		},
		{
			name: "endpoint spelled differently", a: Options{Region: "us-east-1", Endpoint: "http://LOCALHOST:9000/"},
			b: Options{Region: "us-east-1", Endpoint: "http://localhost:9000"}, expected: true,
		},
		{
			name: "other port", a: Options{Region: "us-east-1", Endpoint: "http://localhost:9000"},
			b: Options{Region: "us-east-1", Endpoint: "http://localhost:9001"},
		},
	}
	for i := range tests {
		tt := &tests[i]
		s.Run(tt.name, func() {
			s.Equal(tt.expected, sameServer(&FileSystem{options: tt.a}, &FileSystem{options: tt.b}))
		})
	}

	s.Run("custom client", func() {
		custom := &FileSystem{client: mocks.NewClient(s.T())}
		s.False(sameServer(custom, custom), "a custom client doesn't reveal its server")
	})
	s.Run("endpoint without a host", func() {
		s.Equal("not-a-url", serverName("not-a-url", ""))
	})
}

func (s *sameFileTestSuite) TestOtherNamesAreNotTheSame() {
	source := s.file(mocks.NewClient(s.T()), "bucket", "/file.txt")
	for _, target := range []*File{
		s.file(mocks.NewClient(s.T()), "other", "/file.txt"),
		s.file(mocks.NewClient(s.T()), "bucket", "/other.txt"),
	} {
		kept, err := source.keepIfSame(target)
		s.Require().NoError(err)
		s.False(kept)
	}
}
