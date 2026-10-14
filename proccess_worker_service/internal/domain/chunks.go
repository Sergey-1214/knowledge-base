package domain

import (
	"uuid"
)

type Chunk struct {
	ChunkId     uuid.UUID
	ChunkNumber int
	DocumentId  uuid.UUID
	UserId      uuid.UUID
	Text        string
}
