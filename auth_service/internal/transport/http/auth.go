package http

import (
	"context"
	"errors"
	"log/slog"

	authv1 "github.com/Sergey-1214/knowledge-base/auth-service/gen/api/auth/v1"
	"github.com/Sergey-1214/knowledge-base/auth-service/internal/domain"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type AuthService interface {
	Register(ctx context.Context, req *domain.RegisterRequest) (*domain.User, error)
	Login(ctx context.Context, req *domain.LoginRequest) (*domain.LoginResponse, error)
	RefreshToken(ctx context.Context, req *domain.RefreshTokenRequest) (*domain.RefreshTokenReponse, error)
	Logout(ctx context.Context, req *domain.LogoutRequest) error
}

type Handler struct {
	authv1.UnimplementedAuthServiceServer
	service AuthService
}

func NewHandler(service AuthService) *Handler {
	return &Handler{service: service}
}

func (h *Handler) Register(ctx context.Context, req *authv1.RegisterRequest) (*authv1.RegisterResponse, error) {
	registerRequest := &domain.RegisterRequest{Email: req.GetEmail(), Password: req.GetPassword()}
	user, err := h.service.Register(ctx, registerRequest)
	if err != nil {
		if errors.Is(err, domain.ErrSubscriptionProvisioning) {
			slog.ErrorContext(ctx, "provision Free subscription during registration", "error", err)
			return nil, status.Error(codes.Unavailable, "could not provision default subscription")
		}
		if errors.Is(err, domain.ErrAlreadyExistUser) {
			slog.Error("Failed to regiter user", "err", err)
			return nil, status.Error(codes.AlreadyExists, "user already exist")
		}

		return nil, status.Error(codes.Internal, "failed to register user")
	}

	return &authv1.RegisterResponse{Id: user.ID.String(), Email: user.Email, CreatedAt: timestamppb.New(user.CreatedAt)}, nil
}

func (h *Handler) Login(ctx context.Context, req *authv1.LoginRequest) (*authv1.LoginResponse, error) {
	loginRequest := &domain.LoginRequest{Email: req.GetEmail(), Password: req.GetPassword()}
	loginPair, err := h.service.Login(ctx, loginRequest)
	if err != nil {
		slog.Error("Failed to login", "err", err)
		switch {
		case errors.Is(err, domain.ErrIncorrectPassword), errors.Is(err, domain.ErrNotFoundUser):
			return nil, status.Error(codes.Unauthenticated, "invalid email or password")
		case errors.Is(err, context.DeadlineExceeded):
			return nil, status.Error(codes.DeadlineExceeded, "request deadline exceeded")
		default:
			return nil, status.Error(codes.Internal, "failed to login user")
		}
	}

	return &authv1.LoginResponse{
		AccessToken:  loginPair.AccessToken,
		RefreshToken: loginPair.RefreshToken,
		ExpiresAt:    loginPair.ExpiresAt.Unix(),
	}, nil
}

func (h *Handler) RefreshToken(ctx context.Context, req *authv1.RefreshTokenRequest) (*authv1.RefreshTokenResponse, error) {
	refreshTokenRequest := &domain.RefreshTokenRequest{RefreshToken: req.GetRefreshToken()}
	tokenPair, err := h.service.RefreshToken(ctx, refreshTokenRequest)
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrRefreshTokenNotFound):
			return nil, status.Error(codes.Unauthenticated, "failed to refresh token")
		default:
			return nil, status.Error(codes.Internal, "failed to refresh token")
		}
	}

	return &authv1.RefreshTokenResponse{
		AccessToken:  tokenPair.AccessToken,
		RefreshToken: tokenPair.RefreshToken,
	}, nil
}

func (h *Handler) Logout(ctx context.Context, req *authv1.LogoutRequest) (*emptypb.Empty, error) {
	logoutRequest := &domain.LogoutRequest{RefreshToken: req.GetRefreshToken()}
	err := h.service.Logout(ctx, logoutRequest)
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrRefreshTokenNotFound):
			return nil, status.Error(codes.Unauthenticated, "failed to logout")
		default:
			return nil, status.Error(codes.Internal, "failed to logout")
		}
	}
	return &emptypb.Empty{}, nil
}
