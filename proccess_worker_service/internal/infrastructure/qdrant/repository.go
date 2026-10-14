package qdrant

import (
	"context"
	"fmt"
	"log/slog"
	"uuid"

	"github.com/Sergey-1214/knowledge-base/process_worker_service/internal/domain"
	"github.com/qdrant/go-client/qdrant"
)

const documentChunksCollection = "document_chunks"

type QdrantRepository struct {
	client *qdrant.Client
}

func NewQdrantRepository(client *qdrant.Client) *QdrantRepository {
	return &QdrantRepository{client: client}
}

func (r *QdrantRepository) UpsertChunks(ctx context.Context, chunks []*domain.Chunk, chunkToVector map[uuid.UUID][]float32) error {
	if len(chunks) == 0 {
		slog.Info("len chunks is 0")
		return nil
	}

	points := make([]*qdrant.PointStruct, 0, len(chunks))
	for _, chunk := range chunks {
		payload := qdrant.NewValueMap(map[string]any{
			"user_id":      chunk.UserId.String(),
			"document_id":  chunk.DocumentId.String(),
			"chunk_number": chunk.ChunkNumber,
			"text":         chunk.Text,
		})
		vector, ok := chunkToVector[chunk.ChunkId]
		if !ok || len(vector) == 0 {
			return fmt.Errorf("vector for chunk with id %s not found", chunk.ChunkId)
		}
		point := &qdrant.PointStruct{
			Id:      qdrant.NewIDUUID(chunk.ChunkId.String()),
			Vectors: qdrant.NewVectors(vector...),
			Payload: payload,
		}
		points = append(points, point)
	}

	_, err := r.client.Upsert(ctx, &qdrant.UpsertPoints{
		CollectionName: documentChunksCollection,
		Points:         points,
	})

	if err != nil {
		return fmt.Errorf("failed to upsert chunks: %w", err)
	}

	return nil
}

func (r *QdrantRepository) SearchSimularity(
	ctx context.Context,
	userID uuid.UUID,
	vector []float32,
	limit uint64,
	scoreThreshold float32,
) ([]*qdrant.ScoredPoint, error) {
	points, err := r.client.Query(
		ctx,
		newSimilarityQuery(userID, vector, limit, scoreThreshold),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to search simularity vectors: %w", err)
	}

	return points, nil
}

func newSimilarityQuery(
	userID uuid.UUID,
	vector []float32,
	limit uint64,
	scoreThreshold float32,
) *qdrant.QueryPoints {
	return &qdrant.QueryPoints{
		CollectionName: documentChunksCollection,
		Query:          qdrant.NewQuery(vector...),
		Limit:          &limit,
		ScoreThreshold: &scoreThreshold,
		WithPayload:    qdrant.NewWithPayload(true),
		Filter: &qdrant.Filter{
			Must: []*qdrant.Condition{
				qdrant.NewMatch("user_id", userID.String()),
			},
		},
	}
}
