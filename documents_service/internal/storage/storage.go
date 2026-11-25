package storage

import (
	"context"
	"io"
)

type FileStorage interface {
	Save(ctx context.Context, key, contentType string, size int64, file io.Reader) error
	Open(ctx context.Context, key string) (io.ReadCloser, error)
	Delete(ctx context.Context, key string) error
}
