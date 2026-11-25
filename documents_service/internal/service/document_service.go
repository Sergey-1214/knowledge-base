package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"path/filepath"
	"strings"
	"time"

	"github.com/Sergey-1214/knowledge-base/document-service/internal/domain"
	"github.com/Sergey-1214/knowledge-base/document-service/internal/repository"
	"github.com/Sergey-1214/knowledge-base/document-service/internal/storage"
	"github.com/Sergey-1214/knowledge-base/subscription-service/quota"
	"github.com/google/uuid"
)

var (
	ErrEmptyFile           = errors.New("file is empty")
	ErrFileTooLarge        = errors.New("file is too large")
	ErrInvalidFilename     = errors.New("invalid filename")
	ErrInvalidOwnerID      = errors.New("invalid owner id")
	ErrUnsupportedFileType = errors.New("unsupported file type")
	ErrInvalidDocumentID   = errors.New("invalid document id")
	ErrDocumentNotFound    = errors.New("document not found")
	ErrInvalidPagination   = errors.New("invalid pagination parameters")
)

type ProducerI interface {
	DocumentProccesingRequested(ctx context.Context, event domain.DocumentProccesingRequestedEvent) error
}

type DocumentService struct {
	repository        repository.DocumentRepository
	storage           storage.FileStorage
	producer          ProducerI
	maxFileSize       int64
	allowedExtensions map[string]string
	quotas            *quota.Client
}

func NewDocumentService(
	repository repository.DocumentRepository,
	storage storage.FileStorage,
	producer ProducerI,
	maxFileSize int64,
	allowedExtensions []string,
	quotas *quota.Client,
) *DocumentService {
	allowed := make(map[string]string, len(allowedExtensions))
	for _, allowedExtension := range allowedExtensions {
		extension := strings.ToLower(strings.TrimSpace(allowedExtension))
		contentType, _, err := mime.ParseMediaType(mime.TypeByExtension(extension))
		if err == nil && contentType != "" {
			allowed[extension] = contentType
		}
	}

	return &DocumentService{
		repository:        repository,
		storage:           storage,
		producer:          producer,
		maxFileSize:       maxFileSize,
		allowedExtensions: allowed,
		quotas:            quotas,
	}
}

type UploadInput struct {
	OwnerID   string
	Filename  string
	SizeBytes int64
	File      io.Reader
}

func (s *DocumentService) Upload(ctx context.Context, input UploadInput) (domain.Document, error) {
	if strings.TrimSpace(input.OwnerID) == "" {
		return domain.Document{}, ErrInvalidOwnerID
	}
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

	extension := strings.ToLower(filepath.Ext(filename))
	contentType, allowed := s.allowedExtensions[extension]
	if !allowed {
		return domain.Document{}, fmt.Errorf("%w: %s", ErrUnsupportedFileType, extension)
	}

	documentID := uuid.NewString()
	if err := s.quotas.Check(ctx, input.OwnerID, quota.MaxFileSize, input.SizeBytes); err != nil {
		return domain.Document{}, err
	}
	files, err := s.quotas.Reserve(ctx, input.OwnerID, quota.FilesCount, documentID+":files", 1)
	if err != nil {
		return domain.Document{}, err
	}
	defer files.Release(ctx)
	space, err := s.quotas.Reserve(ctx, input.OwnerID, quota.Storage, documentID+":storage", input.SizeBytes)
	if err != nil {
		return domain.Document{}, err
	}
	defer space.Release(ctx)

	document := domain.Document{
		ID:          documentID,
		OwnerID:     input.OwnerID,
		Filename:    filename,
		ContentType: contentType,
		SizeBytes:   input.SizeBytes,
		StorageKey:  fmt.Sprintf("documents/%s/%s", documentID, filename),
		Status:      domain.DocumentStatusUploading,
		CreatedAt:   time.Now().UTC(),
	}

	if err := s.repository.Save(ctx, document); err != nil {
		return domain.Document{}, fmt.Errorf("save document metadata: %w", err)
	}

	if err := s.storage.Save(
		ctx,
		document.StorageKey,
		document.ContentType,
		document.SizeBytes,
		input.File,
	); err != nil {
		saveFileError := fmt.Errorf("save file: %w", err)
		statusContext, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if markError := s.repository.MarkFailed(statusContext, document.OwnerID, document.ID); markError != nil {
			return domain.Document{}, errors.Join(
				saveFileError,
				fmt.Errorf("mark document failed: %w", markError),
			)
		}
		return domain.Document{}, saveFileError
	}

	if err := files.Commit(ctx, 1); err != nil {
		return domain.Document{}, s.discardUpload(ctx, document, err)
	}
	if err := space.Commit(ctx, input.SizeBytes); err != nil {
		return domain.Document{}, s.discardUpload(ctx, document, err)
	}

	statusContext, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := s.repository.MarkReady(statusContext, document.OwnerID, document.ID); err != nil {
		return domain.Document{}, fmt.Errorf("mark document ready: %w", err)
	}
	document.Status = domain.DocumentStatusReady

	//TODO: Реализовать позже outbox pattern, чтоб не терять сообщения
	kafkaEvent := domain.DocumentProccesingRequestedEvent{
		DocumentID:  documentID,
		UserID:      input.OwnerID,
		ObjectKey:   document.StorageKey,
		ContentType: document.ContentType,
	}

	if err := s.producer.DocumentProccesingRequested(ctx, kafkaEvent); err != nil {
		return domain.Document{}, fmt.Errorf("Failed to send event ot kafka: %w", err)
	}

	return document, nil
}

func (s *DocumentService) discardUpload(ctx context.Context, document domain.Document, cause error) error {
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	return errors.Join(cause,
		s.repository.MarkFailed(cleanupCtx, document.OwnerID, document.ID),
		s.storage.Delete(cleanupCtx, document.StorageKey),
	)
}

type Download struct {
	Document domain.Document
	File     io.ReadCloser
}

func (s *DocumentService) Download(ctx context.Context, ownerID, documentID string) (Download, error) {
	if strings.TrimSpace(ownerID) == "" {
		return Download{}, ErrInvalidOwnerID
	}
	if _, err := uuid.Parse(documentID); err != nil {
		return Download{}, ErrInvalidDocumentID
	}

	document, err := s.repository.Get(ctx, ownerID, documentID)
	if errors.Is(err, repository.ErrDocumentNotFound) {
		return Download{}, ErrDocumentNotFound
	}
	if err != nil {
		return Download{}, fmt.Errorf("get document metadata: %w", err)
	}
	if document.Status != domain.DocumentStatusReady {
		return Download{}, ErrDocumentNotFound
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

func (s *DocumentService) List(ctx context.Context, ownerID string, page, pageSize int) (DocumentPage, error) {
	if strings.TrimSpace(ownerID) == "" {
		return DocumentPage{}, ErrInvalidOwnerID
	}
	if page < 1 || pageSize < 1 || pageSize > 100 {
		return DocumentPage{}, ErrInvalidPagination
	}

	offset := (page - 1) * pageSize
	documents, total, err := s.repository.List(ctx, ownerID, pageSize, offset)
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
