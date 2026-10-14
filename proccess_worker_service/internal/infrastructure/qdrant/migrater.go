package qdrant

import (
	"context"
	"fmt"

	"github.com/qdrant/go-client/qdrant"
)

type Migrator struct {
	client     *qdrant.Client
	vectorSize uint64
}

func NewMigrator(client *qdrant.Client, vectorSize uint64) *Migrator {
	return &Migrator{client: client, vectorSize: vectorSize}
}

func (m *Migrator) Migrate(ctx context.Context) error {
	exists, err := m.client.CollectionExists(ctx, "document_chunks")
	if err != nil {
		return err
	}

	if !exists {
		err := m.client.CreateCollection(ctx, &qdrant.CreateCollection{
			CollectionName: "document_chunks",
			VectorsConfig: qdrant.NewVectorsConfig(
				&qdrant.VectorParams{
					Size:     m.vectorSize,
					Distance: qdrant.Distance_Cosine,
				},
			),
		})
		if err != nil {
			return fmt.Errorf("failed to create collection: %w", err)
		}
	}

	return nil
}
