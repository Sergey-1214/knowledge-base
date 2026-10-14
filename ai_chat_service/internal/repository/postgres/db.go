package postgres

import (
	"context"
	"errors"

	"github.com/Sergey-1214/knowledge-base/ai-chat-service/internal/config"
	"github.com/jackc/pgx/v5/pgxpool"
)

type DB struct {
	Pool *pgxpool.Pool
}

func NewDB(cfg config.Config) (*DB, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*cfg.DB.Timeout)
	defer cancel()
	pool, err := pgxpool.New(ctx, cfg.DB.DSN)
	if err != nil {
		return nil, errors.New("failed to create new pool")
	}

	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, errors.New("failed to ping pool")
	}

	return &DB{Pool: pool}, nil
}

func (db *DB) Close() {
	db.Pool.Close()
}
