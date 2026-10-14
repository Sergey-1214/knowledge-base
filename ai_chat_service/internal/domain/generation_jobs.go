package domain

import (
	"time"
	"uuid"
)

type GenerationJob struct {
	ID                 uuid.UUID
	ChatID             uuid.UUID
	UserMessageID      uuid.UUID
	AssistantMessageID uuid.UUID
	Status             string
	Attempts           int64
	Error              string
	CreatedAt          time.Time
	StartedAt          time.Time
	CompletedAt        time.Time
}
