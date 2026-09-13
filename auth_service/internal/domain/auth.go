package domain

import (
	"errors"
	"time"
	"uuid"
)

var ErrAlreadyExistUser error = errors.New("User with email already exist")
var ErrNotFoundUser error = errors.New("User not found")
var ErrIncorrectPassword error = errors.New("Incorrect password")
var ErrRefreshTokenNotFound error = errors.New("Refresh token not found or revoked")

type User struct {
	ID             uuid.UUID
	Email          string
	HashedPassword string
	CreatedAt      time.Time
}

type RegisterRequest struct {
	Email    string
	Password string
}

type LoginRequest struct {
	Email    string
	Password string
}

type LoginResponse struct {
	AccessToken  string
	RefreshToken string
	ExpiresAt    time.Time
}

type RefreshTokenRequest struct {
	RefreshToken string
}

type RefreshTokenReponse struct {
	AccessToken  string
	RefreshToken string
}

type LogoutRequest struct {
	RefreshToken string
}
