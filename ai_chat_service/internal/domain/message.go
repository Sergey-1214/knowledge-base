package domain

import (
	"errors"
	"time"
	"uuid"
)

var MessageNotFoundErr error = errors.New("message not found")

type Message struct {
	ID        uuid.UUID `json:"id"`
	Role      string    `json:"role"`
	ChatID    uuid.UUID `json:"chat_id"`
	AuthorID  uuid.UUID `json:"author_id"`
	Text      string    `json:"text"`
	CreatedAt time.Time `json:"created_at"`
}

type CreateMessageRequest struct {
	ChatID   uuid.UUID `json:"chat_id"`
	Text     string    `json:"text"`
	AuthorID uuid.UUID
}
