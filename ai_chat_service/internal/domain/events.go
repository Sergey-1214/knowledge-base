package domain

import "uuid"

type MessageEvent struct {
	ChatID    uuid.UUID `json:"chat_id"`
	MessageID uuid.UUID `json:"message_id"`
	Status    string    `json:"status"`
}
