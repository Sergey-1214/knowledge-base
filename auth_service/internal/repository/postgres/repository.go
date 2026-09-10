package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/Sergey-1214/knowledge-base/auth-service/internal/domain"
	"github.com/jackc/pgx/v5/pgconn"
)

type AuthRepository struct {
	db *DB
}

func NewAuthRepository(db *DB) *AuthRepository {
	return &AuthRepository{db: db}
}

func (r *AuthRepository) CreateUser(ctx context.Context, email string, hash_password string) (*domain.User, error) {
	query := `INSERT INTO users(email, password_hash)
				VALUES ($1, $2) 
				RETURNING id, email, created_at`

	var user domain.User
	err := r.db.Pool.QueryRow(ctx, query, email, hash_password).Scan(&user.ID, &user.Email, &user.CreatedAt)
	if err != nil {
		var pgErr *pgconn.PgError

		if errors.As(err, &pgErr) &&
			pgErr.Code == "23505" &&
			pgErr.ConstraintName == "users_email_key" {
			return nil, domain.ErrAlreadyExistUser
		}

		return nil, fmt.Errorf("create user: %w", err)
	}

	return &user, nil
}
