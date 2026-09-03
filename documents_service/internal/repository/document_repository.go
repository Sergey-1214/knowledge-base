package repository

import (
	"context"
	"errors"

	"github.com/Sergey-1214/knowledge-base/document-service/internal/domain"
)

var ErrDocumentNotFound = errors.New("document not found")

type DocumentRepository interface {
	Save(ctx context.Context, document domain.Document) error
	Get(ctx context.Context, id string) (domain.Document, error)
	List(ctx context.Context, limit, offset int) ([]domain.Document, int64, error)
}
