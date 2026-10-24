package domain

import (
	"errors"
	"time"
	"uuid"
)

var ErrJobLeaseLost = errors.New("generation job lease lost")

type GenerationJob struct {
	ID                 uuid.UUID
	ChatID             uuid.UUID
	UserMessageID      uuid.UUID
	AssistantMessageID uuid.UUID
	Status             string
	Attempts           int64
	Error              string
	CreatedAt          time.Time
	StartedAt          *time.Time
	CompletedAt        *time.Time
}
