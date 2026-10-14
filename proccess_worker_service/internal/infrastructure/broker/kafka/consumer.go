package kafka

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/twmb/franz-go/pkg/kgo"
)

type Handler interface {
	Handle(ctx context.Context, record *kgo.Record) error
}

type KafkaConsumer struct {
	kafka    *kgo.Client
	handlers map[string]Handler
}

func NewConsumer(brokers []string, groupID string, topics []string, handlers map[string]Handler) (*KafkaConsumer, error) {
	kafka, err := kgo.NewClient(
		kgo.SeedBrokers(brokers...),
		kgo.ConsumerGroup(groupID),
		kgo.ConsumeTopics(topics...),
		kgo.DisableAutoCommit(),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create kafka client: %w", err)
	}

	return &KafkaConsumer{kafka: kafka, handlers: handlers}, nil
}

func (c *KafkaConsumer) Ping(ctx context.Context) error {
	return c.kafka.Ping(ctx)
}

func (c *KafkaConsumer) RunConsumer(ctx context.Context) error {
	for {
		fetches := c.kafka.PollFetches(ctx)
		if ctx.Err() != nil {
			return nil
		}
		if fetches.IsClientClosed() {
			return fmt.Errorf("kafka client is closed")
		}

		for _, err := range fetches.Errors() {
			if err.Err != nil {
				slog.Warn("error while consume fetches from topic", "err", err.Err)
				continue
			}
		}

		for _, record := range fetches.Records() {
			handler, ok := c.handlers[record.Topic]
			if !ok {
				slog.Warn("handler for it topic not found", "topic", record.Topic)
				continue
			}

			if err := handler.Handle(ctx, record); err != nil {
				return fmt.Errorf(
					"handle record topic=%s partition=%d offset=%d: %w",
					record.Topic,
					record.Partition,
					record.Offset,
					err,
				)
			}

			if err := c.kafka.CommitRecords(ctx, record); err != nil {
				return fmt.Errorf(
					"commit record topic=%s partition=%d offset=%d: %w",
					record.Topic,
					record.Partition,
					record.Offset,
					err,
				)
			}
		}
	}
}

func (c *KafkaConsumer) Close() {
	c.kafka.Close()
}
