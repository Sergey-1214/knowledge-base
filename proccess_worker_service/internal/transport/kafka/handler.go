package kafka

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/Sergey-1214/knowledge-base/process_worker_service/internal/domain"
	"github.com/twmb/franz-go/pkg/kgo"
)

type ProcessingService interface {
	SaveDocumentText(ctx context.Context, event domain.DocumentProcessingEvent) error
}

type KafkaHandler struct {
	service ProcessingService
}

func NewKafkaHandler(service ProcessingService) *KafkaHandler {
	return &KafkaHandler{service: service}
}

func (h *KafkaHandler) Handle(ctx context.Context, record *kgo.Record) error {
	var documentProcessingEvent domain.DocumentProcessingEvent
	if err := json.Unmarshal(record.Value, &documentProcessingEvent); err != nil {
		return fmt.Errorf("failed to unmarshal request: %w", err)
	}

	if err := h.service.SaveDocumentText(ctx, documentProcessingEvent); err != nil {
		return fmt.Errorf("failed to save document text: %w", err)
	}

	return nil
}

type Handler func(ctx context.Context, record *kgo.Record) error

type Middleware func(next Handler) Handler

func LoggingMiddleware(logger *slog.Logger) Middleware {
	return func(next Handler) Handler {
		return func(ctx context.Context, record *kgo.Record) error {
			start := time.Now()

			logger.InfoContext(ctx, "kafka message received",
				"topic", record.Topic,
				"partition", record.Partition,
				"offset", record.Offset,
				"key", string(record.Key),
			)

			err := next(ctx, record)

			if err != nil {
				logger.ErrorContext(ctx, "kafka message processing failed",
					"topic", record.Topic,
					"partition", record.Partition,
					"offset", record.Offset,
					"duration", time.Since(start),
					"error", err,
				)

				return err
			}

			logger.InfoContext(ctx, "kafka message processed",
				"topic", record.Topic,
				"partition", record.Partition,
				"offset", record.Offset,
				"duration", time.Since(start),
			)

			return nil
		}
	}
}

func Chain(handler Handler, middlewares ...Middleware) Handler {
	for i := len(middlewares) - 1; i >= 0; i-- {
		handler = middlewares[i](handler)
	}

	return handler
}
