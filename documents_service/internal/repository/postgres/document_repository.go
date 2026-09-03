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
			owner_id,
			filename,
			content_type,
			size_bytes,
			storage_key,
			status,
			created_at
		) VALUES ($1::uuid, $2, $3, $4, $5, $6, $7, $8)`

	_, err := r.db.Exec(ctx, query,
		document.ID,
		document.OwnerID,
		document.Filename,
		document.ContentType,
		document.SizeBytes,
		document.StorageKey,
		document.Status,
		document.CreatedAt,
	)
	if err != nil {
		return fmt.Errorf("insert document: %w", err)
	}

	return nil
}

func (r *DocumentRepository) MarkReady(ctx context.Context, ownerID, id string) error {
	const query = `
		UPDATE documents
		SET status = 'ready'
		WHERE id = $1::uuid AND owner_id = $2 AND status = 'uploading'`

	result, err := r.db.Exec(ctx, query, id, ownerID)
	if err != nil {
		return fmt.Errorf("mark document ready: %w", err)
	}
	if result.RowsAffected() != 1 {
		return fmt.Errorf("mark document ready: unexpected document state")
	}

	return nil
}

func (r *DocumentRepository) MarkFailed(ctx context.Context, ownerID, id string) error {
	const query = `
		UPDATE documents
		SET status = 'failed'
		WHERE id = $1::uuid AND owner_id = $2 AND status = 'uploading'`

	result, err := r.db.Exec(ctx, query, id, ownerID)
	if err != nil {
		return fmt.Errorf("mark document failed: %w", err)
	}
	if result.RowsAffected() != 1 {
		return fmt.Errorf("mark document failed: unexpected document state")
	}

	return nil
}

func (r *DocumentRepository) Get(ctx context.Context, ownerID, id string) (domain.Document, error) {
	const query = `
		SELECT id::text, owner_id, filename, content_type, size_bytes, storage_key, status, created_at
		FROM documents
		WHERE id = $1::uuid AND owner_id = $2`

	var document domain.Document
	err := r.db.QueryRow(ctx, query, id, ownerID).Scan(
		&document.ID,
		&document.OwnerID,
		&document.Filename,
		&document.ContentType,
		&document.SizeBytes,
		&document.StorageKey,
		&document.Status,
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

func (r *DocumentRepository) List(ctx context.Context, ownerID string, limit, offset int) ([]domain.Document, int64, error) {
	const countQuery = `SELECT count(*) FROM documents WHERE owner_id = $1 AND status = 'ready'`

	var total int64
	if err := r.db.QueryRow(ctx, countQuery, ownerID).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count documents: %w", err)
	}

	const listQuery = `
		SELECT id::text, owner_id, filename, content_type, size_bytes, storage_key, status, created_at
		FROM documents
		WHERE owner_id = $1 AND status = 'ready'
		ORDER BY created_at DESC, id DESC
		LIMIT $2 OFFSET $3`

	rows, err := r.db.Query(ctx, listQuery, ownerID, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("select documents: %w", err)
	}
	defer rows.Close()

	documents := make([]domain.Document, 0, limit)
	for rows.Next() {
		var document domain.Document
		if err := rows.Scan(
			&document.ID,
			&document.OwnerID,
			&document.Filename,
			&document.ContentType,
			&document.SizeBytes,
			&document.StorageKey,
			&document.Status,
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
