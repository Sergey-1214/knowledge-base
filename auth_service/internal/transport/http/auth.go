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
		if errors.Is(err, domain.ErrAlreadyExistUser) {
			slog.Error("Failed to regiter user", "err", err)
			return nil, status.Error(codes.AlreadyExists, "User already exist")
		}

		return nil, status.Error(codes.Internal, "Failed to register user")
	}

	return &authv1.RegisterResponse{Id: user.ID.String(), Email: user.Email, CreatedAt: timestamppb.New(user.CreatedAt)}, nil
}

func (h *Handler) Login(ctx context.Context, req *authv1.LoginRequest) (*authv1.LoginResponse, error) {
	return nil, nil
}

func (h *Handler) RefreshToken(ctx context.Context, req *authv1.RefreshTokenRequest) (*authv1.RefreshTokenResponse, error) {
	return nil, nil
}

func (h *Handler) Logout(ctx context.Context, req *authv1.LogoutRequest) (*emptypb.Empty, error) {
	return nil, nil
}
