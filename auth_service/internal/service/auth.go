package service

import (
	"context"
	"fmt"
	"time"

	"github.com/Sergey-1214/knowledge-base/auth-service/internal/domain"
	"github.com/Sergey-1214/knowledge-base/auth-service/internal/repository"
	"github.com/google/uuid"
)

type SecurityServiceI interface {
	HashPassword(password string) (string, error)
	ComparePassword(password string, hashedPassword string) bool
	CreateAccessToken(userID uuid.UUID, role string) (string, time.Time, error)
	CreateRefreshToken() (string, time.Time, error)
}

type TxManager interface {
	WithTransaction(ctx context.Context, f func(txCtx context.Context) error) error
}

type AuthService struct {
	AuthRepository  repository.AuthRepository
	SecurityService SecurityServiceI
	txManager       TxManager
	subscriptions   SubscriptionProvisioner
}

type SubscriptionProvisioner interface {
	ProvisionFree(ctx context.Context, userID string) error
}

func NewAuthService(authRepository repository.AuthRepository, securityService SecurityServiceI, txManager TxManager, subscriptions SubscriptionProvisioner) *AuthService {
	return &AuthService{AuthRepository: authRepository, SecurityService: securityService, txManager: txManager, subscriptions: subscriptions}
}

func (s *AuthService) Register(ctx context.Context, req *domain.RegisterRequest) (*domain.User, error) {
	hashedPassword, err := s.SecurityService.HashPassword(req.Password)
	if err != nil {
		return nil, fmt.Errorf("Failed to hash password: %w", err)
	}

	var user *domain.User
	err = s.txManager.WithTransaction(ctx, func(txCtx context.Context) error {
		created, err := s.AuthRepository.CreateUser(txCtx, req.Email, hashedPassword)
		if err != nil {
			return fmt.Errorf("create user: %w", err)
		}
		if err := s.subscriptions.ProvisionFree(txCtx, created.ID.String()); err != nil {
			return fmt.Errorf("%w: %w", domain.ErrSubscriptionProvisioning, err)
		}
		user = created
		return nil
	})
	if err != nil {
		return nil, err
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

	accessToken, expitesAt, err := s.SecurityService.CreateAccessToken(user.ID, user.Role)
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

func (s *AuthService) RefreshToken(ctx context.Context, req *domain.RefreshTokenRequest) (*domain.RefreshTokenReponse, error) {
	var refreshTokenResponse *domain.RefreshTokenReponse
	err := s.txManager.WithTransaction(ctx, func(txCtx context.Context) error {
		userID, err := s.AuthRepository.RevokedToken(txCtx, req.RefreshToken)
		if err != nil {
			return fmt.Errorf("Failed to revoked token: %w", err)
		}

		user, err := s.AuthRepository.GetUserByID(txCtx, userID)
		if err != nil {
			return fmt.Errorf("get user for refresh: %w", err)
		}
		accessToken, _, err := s.SecurityService.CreateAccessToken(userID, user.Role)
		if err != nil {
			return fmt.Errorf("Failed to create access token: %w", err)
		}

		refreshToken, refreshTokenExpiresTime, err := s.SecurityService.CreateRefreshToken()
		if err != nil {
			return fmt.Errorf("Failed to create refresh token: %w", err)
		}

		if err := s.AuthRepository.SaveRefreshToken(txCtx, userID, refreshToken, refreshTokenExpiresTime); err != nil {
			return fmt.Errorf("Failed to save reresh token: %w", err)
		}

		refreshTokenResponse = &domain.RefreshTokenReponse{AccessToken: accessToken, RefreshToken: refreshToken}

		return nil
	})

	if err != nil {
		return nil, err
	}

	return refreshTokenResponse, err
}

func (s *AuthService) Logout(ctx context.Context, req *domain.LogoutRequest) error {
	_, err := s.AuthRepository.RevokedToken(ctx, req.RefreshToken)
	if err != nil {
		return fmt.Errorf("Failed to revoked token: %w", err)
	}

	return nil
}
