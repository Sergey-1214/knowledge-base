package repository

import (
	"context"
	"github.com/google/uuid"
	"time"

	"github.com/Sergey-1214/knowledge-base/auth-service/internal/domain"
)

type AuthRepository interface {
	CreateUser(ctx context.Context, email string, passwordHash string) (*domain.User, error)
	GetUser(ctx context.Context, email string) (*domain.User, error)
	GetUserByID(ctx context.Context, id uuid.UUID) (*domain.User, error)
	SaveRefreshToken(ctx context.Context, userID uuid.UUID, refreshToken string, expiresAt time.Time) error
	RevokedToken(ctx context.Context, refreshToken string) (uuid.UUID, error)
}
