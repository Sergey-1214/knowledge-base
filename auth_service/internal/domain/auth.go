package domain

import (
	"errors"
	"time"
	"uuid"
)

var ErrAlreadyExistUser error = errors.New("User with email already exist")

type User struct {
	ID        uuid.UUID
	Email     string
	CreatedAt time.Time
}

type RegisterRequest struct {
	Email    string
	Password string
}
