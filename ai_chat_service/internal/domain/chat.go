package domain

import (
	"errors"
	"time"
	"uuid"
)

var ChatNotFoundErr error = errors.New("chat not found")

type CreateChatRequest struct {
	Name *string `json:"name,omitempty"`
}

type GetChatMessagesRequest struct {
	ID     uuid.UUID
	Limit  int64
	Offset int64
}

type Chat struct {
	ID        uuid.UUID `json:"id"`
	UserID    uuid.UUID `json:"user_id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
}
