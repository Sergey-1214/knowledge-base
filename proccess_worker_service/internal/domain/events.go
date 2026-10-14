package domain

import "uuid"

type DocumentProcessingEvent struct {
	DocumentID  uuid.UUID `json:"document_id"`
	UserId      uuid.UUID `json:"user_id"`
	ObjectKey   string    `json:"object_key"`
	ContentType string    `json:"content_type"`
}
