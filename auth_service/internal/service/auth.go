package service

import (
	"context"
	"fmt"

	"github.com/Sergey-1214/knowledge-base/auth-service/internal/core"
	"github.com/Sergey-1214/knowledge-base/auth-service/internal/domain"
	"github.com/Sergey-1214/knowledge-base/auth-service/internal/repository"
)

type AuthService struct {
	AuthRepository repository.AuthRepository
}

func NewAuthService(authRepository repository.AuthRepository) *AuthService {
	return &AuthService{AuthRepository: authRepository}
}

func (s *AuthService) Register(ctx context.Context, req *domain.RegisterRequest) (*domain.User, error) {
	hashedPassword, err := core.HashPassword(req.Password)
	if err != nil {
		return nil, fmt.Errorf("Failed to hash password: %w", err)
	}

	user, err := s.AuthRepository.CreateUser(ctx, req.Email, hashedPassword)
	if err != nil {
		return nil, fmt.Errorf("Failed to create user: %w", err)
	}

	return user, nil
}
