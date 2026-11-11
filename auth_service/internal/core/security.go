package core

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"github.com/google/uuid"
	"time"

	"github.com/Sergey-1214/knowledge-base/auth-service/internal/config"
	jwt "github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

type SecurityService struct {
	secret                []byte
	accessTokenTTLMinute  int
	refreshTokenTTLMinute int
}

func NewSecurityService(cfg *config.Config) *SecurityService {
	return &SecurityService{
		secret:                []byte(cfg.Tokens.Secret),
		accessTokenTTLMinute:  cfg.Tokens.AccessTokenTTLMinute,
		refreshTokenTTLMinute: cfg.Tokens.RefreshTokenTTLMinute,
	}
}

func (s SecurityService) HashPassword(password string) (string, error) {
	passwordHash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(passwordHash), err
}

func (s SecurityService) ComparePassword(password string, hashedPassword string) bool {
	if err := bcrypt.CompareHashAndPassword([]byte(hashedPassword), []byte(password)); err != nil {
		return false
	}

	return true
}

type Claims struct {
	UserID uuid.UUID `json:"user_id"`
	Role   string    `json:"role"`

	jwt.RegisteredClaims
}

func (s SecurityService) CreateAccessToken(userID uuid.UUID, role string) (string, time.Time, error) {
	now := time.Now()
	tokenExpiresAtTime := now.Add(time.Duration(s.accessTokenTTLMinute) * time.Minute)
	claims := Claims{
		UserID: userID,
		Role:   role,

		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   userID.String(),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(tokenExpiresAtTime),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)

	tokenString, err := token.SignedString(s.secret)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("Failed to create token: %w", err)
	}

	return tokenString, tokenExpiresAtTime, nil
}

func (s SecurityService) CreateRefreshToken() (string, time.Time, error) {
	bytes := make([]byte, 32)
	_, err := rand.Read(bytes)
	if err != nil {
		return "", time.Time{}, err
	}
	return base64.URLEncoding.EncodeToString(bytes),
		time.Now().Add(time.Duration(s.refreshTokenTTLMinute) * time.Minute), nil
}
