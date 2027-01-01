package types

import (
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/storage/azblob/blob"
)

// BlobProperties holds a subset of information returned by Blob.GetProperties(..)
type BlobProperties struct {
	// Size holds the size of the blob.
	Size *int64

	// LastModified holds the last modified time.Time
	LastModified *time.Time

	// Metadata holds the Azure metadata
	Metadata map[string]*string

	// ETag identifies the blob's current version. It is empty if the client doesn't provide it.
	ETag string
}

// NewBlobProperties creates a new BlobProperties from an azblob.BlobGetPropertiesResponse
func NewBlobProperties(azureProps blob.GetPropertiesResponse) *BlobProperties {
	lastModified := azureProps.LastModified
	var etag string
	if azureProps.ETag != nil {
		etag = string(*azureProps.ETag)
	}
	return &BlobProperties{
		ETag:         etag,
		LastModified: lastModified,
		Metadata:     azureProps.Metadata,
		Size:         azureProps.ContentLength,
	}
}
