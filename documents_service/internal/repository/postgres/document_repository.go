package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/Sergey-1214/knowledge-base/document-service/internal/domain"
	"github.com/Sergey-1214/knowledge-base/document-service/internal/repository"
	"github.com/jackc/pgx/v5"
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
			storage_key,
			created_at
		) VALUES ($1::uuid, $2, $3, $4, $5, $6)`

	_, err := r.db.Exec(ctx, query,
		document.ID,
		document.Filename,
		document.ContentType,
		document.SizeBytes,
		document.StorageKey,
		document.CreatedAt,
	)
	if err != nil {
		return fmt.Errorf("insert document: %w", err)
	}

	return nil
}

func (r *DocumentRepository) Get(ctx context.Context, id string) (domain.Document, error) {
	const query = `
		SELECT id::text, filename, content_type, size_bytes, storage_key, created_at
		FROM documents
		WHERE id = $1::uuid`

	var document domain.Document
	err := r.db.QueryRow(ctx, query, id).Scan(
		&document.ID,
		&document.Filename,
		&document.ContentType,
		&document.SizeBytes,
		&document.StorageKey,
		&document.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Document{}, repository.ErrDocumentNotFound
	}
	if err != nil {
		return domain.Document{}, fmt.Errorf("select document: %w", err)
	}

	return document, nil
}

func (r *DocumentRepository) List(ctx context.Context, limit, offset int) ([]domain.Document, int64, error) {
	const countQuery = `SELECT count(*) FROM documents`

	var total int64
	if err := r.db.QueryRow(ctx, countQuery).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count documents: %w", err)
	}

	const listQuery = `
		SELECT id::text, filename, content_type, size_bytes, storage_key, created_at
		FROM documents
		ORDER BY created_at DESC, id DESC
		LIMIT $1 OFFSET $2`

	rows, err := r.db.Query(ctx, listQuery, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("select documents: %w", err)
	}
	defer rows.Close()

	documents := make([]domain.Document, 0, limit)
	for rows.Next() {
		var document domain.Document
		if err := rows.Scan(
			&document.ID,
			&document.Filename,
			&document.ContentType,
			&document.SizeBytes,
			&document.StorageKey,
			&document.CreatedAt,
		); err != nil {
			return nil, 0, fmt.Errorf("scan document: %w", err)
		}
		documents = append(documents, document)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate documents: %w", err)
	}

	return documents, total, nil
}
