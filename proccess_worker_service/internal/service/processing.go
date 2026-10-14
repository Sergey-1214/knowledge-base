package service

import (
	"context"
	"fmt"
	"io"
	"strings"
	"uuid"

	"github.com/Sergey-1214/knowledge-base/process_worker_service/internal/domain"
	"github.com/qdrant/go-client/qdrant"
)

const (
	defaultLimitSimularityVectors   = 10
	defaultSimularityScoreThreshold = float32(0.70)
)

type Embedder interface {
	Embed(ctx context.Context, text string) ([]float32, error)
	EmbedBatch(ctx context.Context, texts []string) ([][]float32, error)
}

type VectorRepository interface {
	UpsertChunks(ctx context.Context, chunks []*domain.Chunk, chunkToVector map[uuid.UUID][]float32) error
	SearchSimularity(
		ctx context.Context,
		userID uuid.UUID,
		vector []float32,
		limit uint64,
		scoreThreshold float32,
	) ([]*qdrant.ScoredPoint, error)
}

type Chunker interface {
	TextToChunks(s []rune, documentID uuid.UUID, userID uuid.UUID) []*domain.Chunk
}

type ObjectStorage interface {
	Open(ctx context.Context, key string) (io.ReadCloser, error)
}

type Parser interface {
	Parse(ctx context.Context, contentType string, file io.ReadCloser) (string, error)
}

type ProcessingService struct {
	vectorRepository VectorRepository
	embedder         Embedder
	chunker          Chunker
	objectStorage    ObjectStorage
	parser           Parser
}

func NewProcessingService(
	vectorRepository VectorRepository,
	embedder Embedder,
	chunker Chunker,
	objectStorage ObjectStorage,
	parser Parser,
) *ProcessingService {
	return &ProcessingService{
		vectorRepository: vectorRepository,
		embedder:         embedder,
		chunker:          chunker,
		objectStorage:    objectStorage,
		parser:           parser,
	}
}

func (s *ProcessingService) SaveDocumentText(ctx context.Context, event domain.DocumentProcessingEvent) error {
	file, err := s.objectStorage.Open(ctx, event.ObjectKey)
	if err != nil {
		return fmt.Errorf("failed to open file: %w", err)
	}

	text, err := s.parser.Parse(ctx, event.ContentType, file)
	if err != nil {
		return fmt.Errorf("failed to parse file: %w", err)
	}

	defer file.Close()

	chunks := s.chunker.TextToChunks([]rune(text), event.DocumentID, event.UserId)

	var texts []string
	for _, chunk := range chunks {
		texts = append(texts, chunk.Text)
	}
	vectors, err := s.embedder.EmbedBatch(ctx, texts)
	if err != nil {
		return fmt.Errorf("failed to embed batch of text: %w", err)
	}

	chunkToVector := make(map[uuid.UUID][]float32, len(chunks))
	for i := range chunks {
		chunkToVector[chunks[i].ChunkId] = vectors[i]
	}

	if err := s.vectorRepository.UpsertChunks(ctx, chunks, chunkToVector); err != nil {
		return fmt.Errorf("failed to upsert vector: %w", err)
	}

	return nil
}

func (s *ProcessingService) GetSimularity(
	ctx context.Context,
	userID uuid.UUID,
	request *domain.GetSimularityVectorsRequest,
) (*domain.GetSimularityVectorsResponse, error) {
	vector, err := s.embedder.Embed(ctx, request.Prompt)
	if err != nil {
		return nil, fmt.Errorf("failed to embed vectors: %w", err)
	}

	points, err := s.vectorRepository.SearchSimularity(
		ctx,
		userID,
		vector,
		defaultLimitSimularityVectors,
		defaultSimularityScoreThreshold,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to search simularity vectors: %w", err)
	}

	results := make([]domain.SimularityResult, 0, len(points))
	for _, point := range points {
		if point.Score < defaultSimularityScoreThreshold {
			continue
		}

		textValue, ok := point.Payload["text"]
		if !ok {
			continue
		}
		text := strings.TrimSpace(textValue.GetStringValue())
		if text == "" {
			continue
		}

		results = append(results, domain.SimularityResult{
			Text:        text,
			Score:       point.Score,
			DocumentID:  payloadString(point.Payload, "document_id"),
			ChunkNumber: payloadInteger(point.Payload, "chunk_number"),
			Page:        optionalPayloadInteger(point.Payload, "page"),
		})
	}

	return &domain.GetSimularityVectorsResponse{
		Results: results,
	}, nil
}

func payloadString(payload map[string]*qdrant.Value, key string) string {
	value, ok := payload[key]
	if !ok {
		return ""
	}

	return value.GetStringValue()
}

func payloadInteger(payload map[string]*qdrant.Value, key string) int64 {
	value, ok := payload[key]
	if !ok {
		return 0
	}

	return value.GetIntegerValue()
}

func optionalPayloadInteger(payload map[string]*qdrant.Value, key string) *int64 {
	value, ok := payload[key]
	if !ok {
		return nil
	}

	integerValue, ok := value.Kind.(*qdrant.Value_IntegerValue)
	if !ok {
		return nil
	}

	result := integerValue.IntegerValue
	return &result
}
