package postgres

import (
	"context"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"time"

	"github.com/Sergey-1214/knowledge-base/auth-service/internal/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type AuthRepository struct {
	pool *DB
}

func NewAuthRepository(pool *DB) *AuthRepository {
	return &AuthRepository{pool: pool}
}

func (r *AuthRepository) CreateUser(ctx context.Context, email string, hash_password string) (*domain.User, error) {
	query := `INSERT INTO users(email, password_hash)
				VALUES ($1, $2) 
				RETURNING id, email, created_at, role`

	var user domain.User
	err := r.db(ctx).QueryRow(ctx, query, email, hash_password).Scan(&user.ID, &user.Email, &user.CreatedAt, &user.Role)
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

func (r *AuthRepository) GetUser(ctx context.Context, email string) (*domain.User, error) {
	query := `SELECT id, email, password_hash, created_at, role FROM users WHERE email=$1`

	var user domain.User
	err := r.db(ctx).QueryRow(ctx, query, email).Scan(&user.ID, &user.Email, &user.HashedPassword, &user.CreatedAt, &user.Role)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFoundUser
	}

	if err != nil {
		return nil, fmt.Errorf("Failed to get user: %w", err)
	}

	return &user, nil
}

func (r *AuthRepository) SaveRefreshToken(ctx context.Context, userID uuid.UUID, refreshToken string, expiresAt time.Time) error {
	query := `INSERT INTO refresh_tokens(user_id, refresh_token, expired_at) VALUES ($1, $2, $3)`

	_, err := r.db(ctx).Exec(ctx, query, userID, refreshToken, expiresAt)
	if err != nil {
		return fmt.Errorf("Failed to save refresh token: %w", err)
	}

	return nil
}

func (r *AuthRepository) RevokedToken(ctx context.Context, refreshToken string) (uuid.UUID, error) {
	now := time.Now()
	query := `UPDATE refresh_tokens SET revoked_at=$1 
				WHERE refresh_token=$2 AND revoked_at IS NULL AND expired_at > NOW() 
				RETURNING user_id`

	var userID uuid.UUID
	err := r.db(ctx).QueryRow(ctx, query, now, refreshToken).Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.UUID{}, domain.ErrRefreshTokenNotFound
	}

	if err != nil {
		return uuid.UUID{}, fmt.Errorf("Failed to revoked token: %w", err)
	}

	return userID, nil
}

type DBTx interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
}

func (r *AuthRepository) db(ctx context.Context) DBTx {
	tx := ctx.Value(txVal{})
	if tx != nil {
		return tx.(pgx.Tx)
	}

	return r.pool.Pool
}

func (r *AuthRepository) GetUserByID(ctx context.Context, id uuid.UUID) (*domain.User, error) {
	const query = `SELECT id, email, password_hash, created_at, role FROM users WHERE id=$1`
	var user domain.User
	err := r.db(ctx).QueryRow(ctx, query, id).Scan(&user.ID, &user.Email, &user.HashedPassword, &user.CreatedAt, &user.Role)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFoundUser
	}
	if err != nil {
		return nil, fmt.Errorf("get user by ID: %w", err)
	}
	return &user, nil
}
