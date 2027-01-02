package storage

import (
	"context"
	"mime/multipart"
	"time"
)

type Storage interface {
	Upload(ctx context.Context, file *multipart.FileHeader, folder string) (objectKey string, err error)
	PresignedURL(ctx context.Context, objectKey string, ttl time.Duration) (string, error)
	Copy(ctx context.Context, srcKey, dstKey string) error

	// Delete removes a single object. No-ops on empty key.
	Delete(ctx context.Context, objectKey string) error
}
