package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/Sergey-1214/knowledge-base/document-service/internal/domain"
	"github.com/Sergey-1214/knowledge-base/document-service/internal/repository"
	"github.com/Sergey-1214/knowledge-base/document-service/internal/storage"
	"github.com/google/uuid"
)

var (
	ErrEmptyFile       = errors.New("file is empty")
	ErrFileTooLarge    = errors.New("file is too large")
	ErrInvalidFilename = errors.New("invalid filename")
)

type DocumentService struct {
	repository  repository.DocumentRepository
	storage     storage.FileStorage
	maxFileSize int64
}

func NewDocumentService(
	repository repository.DocumentRepository,
	storage storage.FileStorage,
	maxFileSize int64,
) *DocumentService {
	return &DocumentService{
		repository:  repository,
		storage:     storage,
		maxFileSize: maxFileSize,
	}
}

type UploadInput struct {
	Filename    string
	ContentType string
	SizeBytes   int64
	File        io.Reader
}

func (s *DocumentService) Upload(ctx context.Context, input UploadInput) (domain.Document, error) {
	if input.SizeBytes <= 0 {
		return domain.Document{}, ErrEmptyFile
	}
	if input.SizeBytes > s.maxFileSize {
		return domain.Document{}, ErrFileTooLarge
	}

	filename := strings.TrimSpace(input.Filename)
	if filename == "" || filepath.Base(filename) != filename {
		return domain.Document{}, ErrInvalidFilename
	}

	documentID := uuid.NewString()
	document := domain.Document{
		ID:          documentID,
		Filename:    filename,
		ContentType: input.ContentType,
		SizeBytes:   input.SizeBytes,
		StorageKey:  fmt.Sprintf("documents/%s/%s", documentID, filename),
	}

	if err := s.storage.Save(
		ctx,
		document.StorageKey,
		document.ContentType,
		document.SizeBytes,
		input.File,
	); err != nil {
		return domain.Document{}, fmt.Errorf("save file: %w", err)
	}

	if err := s.repository.Save(ctx, document); err != nil {
		return domain.Document{}, fmt.Errorf("save document metadata: %w", err)
	}

	return document, nil
}
