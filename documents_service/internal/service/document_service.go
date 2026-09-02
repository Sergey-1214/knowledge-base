package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"

	"github.com/Sergey-1214/knowledge-base/document-service/internal/domain"
	"github.com/Sergey-1214/knowledge-base/document-service/internal/repository"
	"github.com/Sergey-1214/knowledge-base/document-service/internal/storage"
	"github.com/google/uuid"
)

var (
	ErrEmptyFile         = errors.New("file is empty")
	ErrFileTooLarge      = errors.New("file is too large")
	ErrInvalidFilename   = errors.New("invalid filename")
	ErrInvalidDocumentID = errors.New("invalid document id")
	ErrDocumentNotFound  = errors.New("document not found")
	ErrInvalidPagination = errors.New("invalid pagination parameters")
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
		CreatedAt:   time.Now().UTC(),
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

type Download struct {
	Document domain.Document
	File     io.ReadCloser
}

func (s *DocumentService) Download(ctx context.Context, documentID string) (Download, error) {
	if _, err := uuid.Parse(documentID); err != nil {
		return Download{}, ErrInvalidDocumentID
	}

	document, err := s.repository.Get(ctx, documentID)
	if errors.Is(err, repository.ErrDocumentNotFound) {
		return Download{}, ErrDocumentNotFound
	}
	if err != nil {
		return Download{}, fmt.Errorf("get document metadata: %w", err)
	}

	file, err := s.storage.Open(ctx, document.StorageKey)
	if err != nil {
		return Download{}, fmt.Errorf("open document file: %w", err)
	}

	return Download{Document: document, File: file}, nil
}

type DocumentPage struct {
	Items      []domain.Document
	Page       int
	PageSize   int
	Total      int64
	TotalPages int
}

func (s *DocumentService) List(ctx context.Context, page, pageSize int) (DocumentPage, error) {
	if page < 1 || pageSize < 1 || pageSize > 100 {
		return DocumentPage{}, ErrInvalidPagination
	}

	offset := (page - 1) * pageSize
	documents, total, err := s.repository.List(ctx, pageSize, offset)
	if err != nil {
		return DocumentPage{}, fmt.Errorf("list documents: %w", err)
	}

	totalPages := 0
	if total > 0 {
		totalPages = int((total + int64(pageSize) - 1) / int64(pageSize))
	}

	return DocumentPage{
		Items: documents, Page: page, PageSize: pageSize,
		Total: total, TotalPages: totalPages,
	}, nil
}
