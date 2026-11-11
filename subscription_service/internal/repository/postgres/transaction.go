package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Sergey-1214/knowledge-base/subscription-service/internal/domain"
	"github.com/Sergey-1214/knowledge-base/subscription-service/internal/repository"
	"github.com/jackc/pgx/v5"
)

type Repository struct{ DB *DB }

func NewRepository(db *DB) *Repository { return &Repository{DB: db} }

type userTransaction struct {
	tx     pgx.Tx
	userID string
}

func (r *Repository) WithUserTransaction(ctx context.Context, userID string, fn func(repository.Transaction) error) error {
	tx, err := r.DB.Pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin user transaction: %w", err)
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = tx.Rollback(cleanup)
	}()

	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, userID); err != nil {
		return fmt.Errorf("lock user: %w", err)
	}
	if err := fn(&userTransaction{tx: tx, userID: userID}); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit user transaction: %w", err)
	}
	return nil
}

func queryError(operation string, err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ErrNotFound
	}
	return fmt.Errorf("%s: %w", operation, err)
}

func (t *userTransaction) exec(ctx context.Context, operation, sql string, args ...any) error {
	result, err := t.tx.Exec(ctx, sql, args...)
	if err != nil {
		return fmt.Errorf("%s: %w", operation, err)
	}
	if result.RowsAffected() != 1 {
		return domain.ErrNotFound
	}
	return nil
}
