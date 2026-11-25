package http

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	nethttp "net/http"
	"strconv"

	"github.com/Sergey-1214/knowledge-base/document-service/internal/domain"
	"github.com/Sergey-1214/knowledge-base/document-service/internal/service"
	"github.com/Sergey-1214/knowledge-base/subscription-service/quota"
)

type documentService interface {
	Upload(ctx context.Context, input service.UploadInput) (domain.Document, error)
	Download(ctx context.Context, ownerID, documentID string) (service.Download, error)
	List(ctx context.Context, ownerID string, page, pageSize int) (service.DocumentPage, error)
}

type Handler struct {
	service       documentService
	maxUploadSize int64
	logger        *slog.Logger
}

func NewHandler(service documentService, maxUploadSize int64, logger *slog.Logger) nethttp.Handler {
	handler := &Handler{service: service, maxUploadSize: maxUploadSize, logger: logger}

	router := nethttp.NewServeMux()
	router.HandleFunc("POST /documents", handler.upload)
	router.HandleFunc("GET /documents", handler.list)
	router.HandleFunc("GET /documents/{id}", handler.download)

	return requestIDMiddleware(loggingMiddleware(logger, authMiddleware(router)))
}

func (h *Handler) upload(w nethttp.ResponseWriter, r *nethttp.Request) {
	r.Body = nethttp.MaxBytesReader(w, r.Body, h.maxUploadSize+(1<<20))

	file, header, err := r.FormFile("file")
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	if err != nil {
		var maxBytesError *nethttp.MaxBytesError
		if errors.As(err, &maxBytesError) {
			writeError(w, nethttp.StatusRequestEntityTooLarge, "file is too large")
			return
		}
		writeError(w, nethttp.StatusBadRequest, "multipart form must contain a file field")
		return
	}
	defer file.Close()

	document, err := h.service.Upload(r.Context(), service.UploadInput{
		OwnerID:   userIDFromContext(r.Context()),
		Filename:  header.Filename,
		SizeBytes: header.Size,
		File:      file,
	})
	if err != nil {
		if code, message, ok := quota.HTTPStatus(err); ok {
			writeError(w, code, message)
			return
		}
		switch {
		case errors.Is(err, service.ErrInvalidOwnerID):
			writeError(w, nethttp.StatusUnauthorized, err.Error())
		case errors.Is(err, service.ErrEmptyFile), errors.Is(err, service.ErrInvalidFilename):
			writeError(w, nethttp.StatusBadRequest, err.Error())
		case errors.Is(err, service.ErrFileTooLarge):
			writeError(w, nethttp.StatusRequestEntityTooLarge, err.Error())
		case errors.Is(err, service.ErrUnsupportedFileType):
			writeError(w, nethttp.StatusUnsupportedMediaType, err.Error())
		default:
			h.logger.ErrorContext(r.Context(), "upload document",
				"request_id", requestIDFromContext(r.Context()),
				"error", err,
			)
			writeError(w, nethttp.StatusInternalServerError, "internal server error")
		}
		return
	}

	writeJSON(w, nethttp.StatusCreated, document)
}

func (h *Handler) download(w nethttp.ResponseWriter, r *nethttp.Request) {
	download, err := h.service.Download(
		r.Context(),
		userIDFromContext(r.Context()),
		r.PathValue("id"),
	)
	if err != nil {
		h.handleError(w, r, err)
		return
	}
	defer download.File.Close()

	contentType := download.Document.ContentType
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	contentDisposition := mime.FormatMediaType("attachment", map[string]string{
		"filename": download.Document.Filename,
	})

	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", contentDisposition)
	w.Header().Set("Content-Length", strconv.FormatInt(download.Document.SizeBytes, 10))
	w.WriteHeader(nethttp.StatusOK)

	if _, err := io.Copy(w, download.File); err != nil {
		h.logger.ErrorContext(r.Context(), "send document file",
			"request_id", requestIDFromContext(r.Context()),
			"document_id", download.Document.ID,
			"error", err,
		)
	}
}

func (h *Handler) list(w nethttp.ResponseWriter, r *nethttp.Request) {
	page, err := positiveIntQuery(r, "page", 1)
	if err != nil {
		writeError(w, nethttp.StatusBadRequest, err.Error())
		return
	}
	pageSize, err := positiveIntQuery(r, "page_size", 20)
	if err != nil {
		writeError(w, nethttp.StatusBadRequest, err.Error())
		return
	}

	result, err := h.service.List(r.Context(), userIDFromContext(r.Context()), page, pageSize)
	if err != nil {
		h.handleError(w, r, err)
		return
	}

	writeJSON(w, nethttp.StatusOK, map[string]any{
		"items": result.Items,
		"pagination": map[string]any{
			"page":        result.Page,
			"page_size":   result.PageSize,
			"total":       result.Total,
			"total_pages": result.TotalPages,
		},
	})
}

func (h *Handler) handleError(w nethttp.ResponseWriter, r *nethttp.Request, err error) {
	switch {
	case errors.Is(err, service.ErrInvalidDocumentID), errors.Is(err, service.ErrInvalidPagination):
		writeError(w, nethttp.StatusBadRequest, err.Error())
	case errors.Is(err, service.ErrInvalidOwnerID):
		writeError(w, nethttp.StatusUnauthorized, err.Error())
	case errors.Is(err, service.ErrDocumentNotFound):
		writeError(w, nethttp.StatusNotFound, err.Error())
	default:
		h.logger.ErrorContext(r.Context(), "handle document request",
			"request_id", requestIDFromContext(r.Context()),
			"error", err,
		)
		writeError(w, nethttp.StatusInternalServerError, "internal server error")
	}
}

func positiveIntQuery(r *nethttp.Request, name string, defaultValue int) (int, error) {
	value := r.URL.Query().Get(name)
	if value == "" {
		return defaultValue, nil
	}

	parsed, err := strconv.Atoi(value)
	if err != nil || parsed < 1 {
		return 0, errors.New(name + " must be a positive integer")
	}
	return parsed, nil
}

func writeJSON(w nethttp.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w nethttp.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
