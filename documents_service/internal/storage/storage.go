package storage

import (
	"context"
	"io"
)

type FileStorage interface {
	Save(ctx context.Context, key, contentType string, size int64, file io.Reader) error
}
