package domain

import (
	"errors"
	"time"
	"uuid"
)

var MessageNotFoundErr error = errors.New("message not found")
var ErrInvalidMessage = errors.New("invalid message")
var ErrMessageTooLong = errors.New("message text is too long")

type Message struct {
	ID        uuid.UUID `json:"id"`
	Role      string    `json:"role"`
	ChatID    uuid.UUID `json:"chat_id"`
	AuthorID  uuid.UUID `json:"author_id"`
	Text      string    `json:"text"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
	Sequence  int64     `json:"-"`
}

type CreateMessageResponse struct {
	UserMessage      *Message `json:"user_message"`
	AssistantMessage *Message `json:"assistant_message"`
}

type CreateMessageRequest struct {
	ChatID   uuid.UUID `json:"chat_id"`
	Text     string    `json:"text"`
	AuthorID uuid.UUID
}
