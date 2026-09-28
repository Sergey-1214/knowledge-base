package client

import (
	"context"
	"errors"
	"uuid"

	authv1 "github.com/Sergey-1214/knowledge-base/api_gateway/gen/api/auth/v1"
	"github.com/Sergey-1214/knowledge-base/api_gateway/internal/domain"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type AuthClient struct {
	client authv1.AuthServiceClient
}

func NewAuthClient(client authv1.AuthServiceClient) *AuthClient {
	return &AuthClient{client: client}
}

func (c *AuthClient) Register(ctx context.Context, req *domain.RegisterRequest) (*domain.RegisterResponse, error) {
	registerReqPb := &authv1.RegisterRequest{Email: req.Email, Password: req.Password}
	pbResp, err := c.client.Register(ctx, registerReqPb)
	if err != nil {
		serviceErr := parseGRPCError(err)
		return nil, serviceErr
	}

	id, err := uuid.Parse(pbResp.GetId())
	if err != nil {
		return nil, errors.New("Failed to parse id")
	}
	return &domain.RegisterResponse{
		ID:        id,
		Email:     pbResp.GetEmail(),
		CreatedAt: pbResp.CreatedAt.AsTime(),
	}, nil
}

func (c *AuthClient) Login(ctx context.Context, req *domain.LoginRequest) (*domain.LoginResponse, error) {
	loginRequestPb := &authv1.LoginRequest{Email: req.Email, Password: req.Password}

	pbResp, err := c.client.Login(ctx, loginRequestPb)
	if err != nil {
		serviceError := parseGRPCError(err)
		return nil, serviceError
	}

	return &domain.LoginResponse{
		AccessToken:  pbResp.AccessToken,
		RefreshToken: pbResp.RefreshToken,
		ExpiresAt:    pbResp.ExpiresAt,
	}, nil
}

func (c *AuthClient) RefreshToken(ctx context.Context, req *domain.RefreshTokenRequest) (*domain.RefreshTokenResponse, error) {
	refreshTokenRequestPb := &authv1.RefreshTokenRequest{RefreshToken: req.RefreshToken}

	pbResp, err := c.client.RefreshToken(ctx, refreshTokenRequestPb)
	if err != nil {
		serviceError := parseGRPCError(err)
		return nil, serviceError
	}

	return &domain.RefreshTokenResponse{
		AccessToken:  pbResp.AccessToken,
		RefreshToken: pbResp.RefreshToken,
	}, nil
}

func (c *AuthClient) Logout(ctx context.Context, req *domain.LogoutRequest) error {
	logoutRequestPb := &authv1.LogoutRequest{RefreshToken: req.RefreshToken}

	if _, err := c.client.Logout(ctx, logoutRequestPb); err != nil {
		serviceError := parseGRPCError(err)
		return serviceError
	}

	return nil
}

func parseGRPCError(err error) error {
	st, _ := status.FromError(err)

	switch st.Code() {
	case codes.AlreadyExists:
		return domain.ErrUserAlreadyExists
	case codes.Unavailable:
		return domain.ErrServiceUnavailable
	case codes.Unauthenticated:
		return domain.ErrUnauthenticated
	case codes.DeadlineExceeded:
		return domain.ErrDeadlineExceeded
	default:
		return domain.ErrInternalService
	}
}
