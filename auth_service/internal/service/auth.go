package service

import (
	"context"
	"fmt"
	"time"
	"uuid"

	"github.com/Sergey-1214/knowledge-base/auth-service/internal/domain"
	"github.com/Sergey-1214/knowledge-base/auth-service/internal/repository"
)

type SecurityServiceI interface {
	HashPassword(password string) (string, error)
	ComparePassword(password string, hashedPassword string) bool
	CreateAccessToken(userID uuid.UUID, role string) (string, time.Time, error)
	CreateRefreshToken() (string, time.Time, error)
}

type AuthService struct {
	AuthRepository  repository.AuthRepository
	SecurityService SecurityServiceI
}

func NewAuthService(authRepository repository.AuthRepository, securityService SecurityServiceI) *AuthService {
	return &AuthService{AuthRepository: authRepository, SecurityService: securityService}
}

func (s *AuthService) Register(ctx context.Context, req *domain.RegisterRequest) (*domain.User, error) {
	hashedPassword, err := s.SecurityService.HashPassword(req.Password)
	if err != nil {
		return nil, fmt.Errorf("Failed to hash password: %w", err)
	}

	user, err := s.AuthRepository.CreateUser(ctx, req.Email, hashedPassword)
	if err != nil {
		return nil, fmt.Errorf("Failed to create user: %w", err)
	}

	return user, nil
}

func (s *AuthService) Login(ctx context.Context, req *domain.LoginRequest) (*domain.LoginResponse, error) {
	user, err := s.AuthRepository.GetUser(ctx, req.Email)
	if err != nil {
		return nil, fmt.Errorf("Failed to get user: %w", err)
	}

	if !s.SecurityService.ComparePassword(req.Password, user.HashedPassword) {
		return nil, domain.ErrIncorrectPassword
	}

	accessToken, expitesAt, err := s.SecurityService.CreateAccessToken(user.ID, "")
	if err != nil {
		return nil, fmt.Errorf("Failed to create access token: %w", err)
	}

	refreshToken, refreshTokenExpiresTime, err := s.SecurityService.CreateRefreshToken()
	if err != nil {
		return nil, fmt.Errorf("Failed to create refresh token: %w", err)
	}

	if err := s.AuthRepository.SaveRefreshToken(ctx, user.ID, refreshToken, refreshTokenExpiresTime); err != nil {
		return nil, fmt.Errorf("Failed to save reresh token: %w", err)
	}

	return &domain.LoginResponse{AccessToken: accessToken, RefreshToken: refreshToken, ExpiresAt: expitesAt}, nil
}

// Добавить транзакцию на 2 действия
func (s *AuthService) RefreshToken(ctx context.Context, req *domain.RefreshTokenRequest) (*domain.RefreshTokenReponse, error) {
	userID, err := s.AuthRepository.RevokedToken(ctx, req.RefreshToken)
	if err != nil {
		return nil, fmt.Errorf("Failed to revoked token: %w", err)
	}

	accessToken, _, err := s.SecurityService.CreateAccessToken(userID, "")
	if err != nil {
		return nil, fmt.Errorf("Failed to create access token: %w", err)
	}

	refreshToken, refreshTokenExpiresTime, err := s.SecurityService.CreateRefreshToken()
	if err != nil {
		return nil, fmt.Errorf("Failed to create refresh token: %w", err)
	}

	if err := s.AuthRepository.SaveRefreshToken(ctx, userID, refreshToken, refreshTokenExpiresTime); err != nil {
		return nil, fmt.Errorf("Failed to save reresh token: %w", err)
	}

	return &domain.RefreshTokenReponse{AccessToken: accessToken, RefreshToken: refreshToken}, nil
}

func (s *AuthService) Logout(ctx context.Context, req *domain.LogoutRequest) error {
	_, err := s.AuthRepository.RevokedToken(ctx, req.RefreshToken)
	if err != nil {
		return fmt.Errorf("Failed to revoked token: %w", err)
	}

	return nil
}
