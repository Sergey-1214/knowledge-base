package security

import (
	"fmt"

	"github.com/golang-jwt/jwt/v5"
)

func GetUserIdFromJWT(token, secret string) (string, error) {
	if secret == "" {
		return "", fmt.Errorf("JWT secret is empty")
	}

	jwtToken, err := jwt.Parse(token, func(t *jwt.Token) (interface{}, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
		}

		return []byte(secret), nil
	})
	if err != nil || !jwtToken.Valid {
		return "", fmt.Errorf("failed to parse token: %w", err)
	}

	userID, err := jwtToken.Claims.GetSubject()
	if err != nil {
		return "", fmt.Errorf("failed to get subject: %w", err)
	}

	return userID, nil
}
