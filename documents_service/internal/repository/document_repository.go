package repository

import (
	"context"

	"github.com/Sergey-1214/knowledge-base/document-service/internal/domain"
)

type DocumentRepository interface {
	Save(ctx context.Context, document domain.Document) error
}
