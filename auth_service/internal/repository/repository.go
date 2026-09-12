package repository

import (
	"context"

	"github.com/Sergey-1214/knowledge-base/auth-service/internal/domain"
)

type AuthRepository interface {
	CreateUser(ctx context.Context, email string, passwordHash string) (*domain.User, error)
}
