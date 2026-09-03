package repository

import (
	"context"
	"errors"

	"github.com/Sergey-1214/knowledge-base/document-service/internal/domain"
)

var ErrDocumentNotFound = errors.New("document not found")

type DocumentRepository interface {
	Save(ctx context.Context, document domain.Document) error
	MarkReady(ctx context.Context, ownerID, id string) error
	MarkFailed(ctx context.Context, ownerID, id string) error
	Get(ctx context.Context, ownerID, id string) (domain.Document, error)
	List(ctx context.Context, ownerID string, limit, offset int) ([]domain.Document, int64, error)
}
