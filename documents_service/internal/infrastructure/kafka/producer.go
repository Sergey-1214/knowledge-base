package kafka

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/Sergey-1214/knowledge-base/document-service/internal/domain"
	"github.com/twmb/franz-go/pkg/kgo"
)

type KafkaProducer struct {
	client *kgo.Client
}

func NewKafkaProducer(brokers []string) (*KafkaProducer, error) {
	client, err := kgo.NewClient(
		kgo.SeedBrokers(brokers...),
	)

	if err != nil {
		return nil, fmt.Errorf("failed to create kafka producer: %w", err)
	}

	return &KafkaProducer{client: client}, nil
}

func (p *KafkaProducer) DocumentProccesingRequested(ctx context.Context, event domain.DocumentProccesingRequestedEvent) error {
	payload, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("Failed to marshal payload: %w", err)
	}

	record := &kgo.Record{
		Key:   []byte(event.DocumentID),
		Value: payload,
		Topic: "document.processing.requested",
	}

	return p.client.ProduceSync(ctx, record).FirstErr()
}

func (p *KafkaProducer) Close() {
	p.client.Close()
}
