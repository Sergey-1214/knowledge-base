package http

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	nethttp "net/http"

	"github.com/Sergey-1214/knowledge-base/document-service/internal/domain"
	"github.com/Sergey-1214/knowledge-base/document-service/internal/service"
)

type documentService interface {
	Upload(ctx context.Context, input service.UploadInput) (domain.Document, error)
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

	return requestIDMiddleware(loggingMiddleware(logger, router))
}

func (h *Handler) upload(w nethttp.ResponseWriter, r *nethttp.Request) {
	r.Body = nethttp.MaxBytesReader(w, r.Body, h.maxUploadSize+(1<<20))

	file, header, err := r.FormFile("file")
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

	contentType := header.Header.Get("Content-Type")
	if contentType == "" {
		contentType = "application/octet-stream"
	}

	document, err := h.service.Upload(r.Context(), service.UploadInput{
		Filename:    header.Filename,
		ContentType: contentType,
		SizeBytes:   header.Size,
		File:        file,
	})
	if err != nil {
		switch {
		case errors.Is(err, service.ErrEmptyFile), errors.Is(err, service.ErrInvalidFilename):
			writeError(w, nethttp.StatusBadRequest, err.Error())
		case errors.Is(err, service.ErrFileTooLarge):
			writeError(w, nethttp.StatusRequestEntityTooLarge, err.Error())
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

func writeJSON(w nethttp.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w nethttp.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
