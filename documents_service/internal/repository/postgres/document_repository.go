package postgres

import (
	"context"
	"fmt"

	"github.com/Sergey-1214/knowledge-base/document-service/internal/domain"
	"github.com/jackc/pgx/v5/pgxpool"
)

type DocumentRepository struct {
	db *pgxpool.Pool
}

func NewDocumentRepository(db *pgxpool.Pool) *DocumentRepository {
	return &DocumentRepository{db: db}
}

func (r *DocumentRepository) Save(ctx context.Context, document domain.Document) error {
	const query = `
		INSERT INTO documents (
			id,
			filename,
			content_type,
			size_bytes,
			storage_key
		) VALUES ($1::uuid, $2, $3, $4, $5)`

	_, err := r.db.Exec(ctx, query,
		document.ID,
		document.Filename,
		document.ContentType,
		document.SizeBytes,
		document.StorageKey,
	)
	if err != nil {
		return fmt.Errorf("insert document: %w", err)
	}

	return nil
}
