package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

type txManager struct {
	Pool *pgxpool.Pool
}

type txVal struct{}

func NewTxManager(pool *pgxpool.Pool) *txManager {
	return &txManager{Pool: pool}
}

func (m *txManager) WithTransaction(ctx context.Context, f func(txCtx context.Context) error) error {
	tx, err := m.Pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("Failed to start transaction: %w", err)
	}

	defer tx.Rollback(ctx)

	txCtx := context.WithValue(ctx, txVal{}, tx)
	if err := f(txCtx); err != nil {
		return err
	}

	return tx.Commit(txCtx)
}
