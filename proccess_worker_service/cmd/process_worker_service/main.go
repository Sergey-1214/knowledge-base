package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"log/slog"
	nethttp "net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	chunking "github.com/Sergey-1214/knowledge-base/process_worker_service/internal/chunker"
	"github.com/Sergey-1214/knowledge-base/process_worker_service/internal/config"
	brokerkafka "github.com/Sergey-1214/knowledge-base/process_worker_service/internal/infrastructure/broker/kafka"
	"github.com/Sergey-1214/knowledge-base/process_worker_service/internal/infrastructure/embedder"
	qdrantrepository "github.com/Sergey-1214/knowledge-base/process_worker_service/internal/infrastructure/qdrant"
	"github.com/Sergey-1214/knowledge-base/process_worker_service/internal/infrastructure/s3"
	"github.com/Sergey-1214/knowledge-base/process_worker_service/internal/parser"
	"github.com/Sergey-1214/knowledge-base/process_worker_service/internal/service"
	"github.com/Sergey-1214/knowledge-base/process_worker_service/internal/transport/http"
	transportkafka "github.com/Sergey-1214/knowledge-base/process_worker_service/internal/transport/kafka"
	"github.com/qdrant/go-client/qdrant"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	if err := run(logger); err != nil {
		log.Fatal(err)
	}
}

func run(logger *slog.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	jwtSecret := strings.TrimSpace(os.Getenv("JWT_SECRET"))
	if jwtSecret == "" {
		return fmt.Errorf("JWT_SECRET is required")
	}

	configPath := flag.String("config", "config/config.yaml", "path to YAML config")
	flag.Parse()

	cfg, err := config.Load(*configPath)
	if err != nil {
		return err
	}

	qdrantPort, err := positiveEnvironmentInt("QDRANT_PORT", 6334)
	if err != nil {
		return err
	}
	chunkSize, err := positiveEnvironmentInt("CHUNK_SIZE", 1000)
	if err != nil {
		return err
	}
	chunkOverlap, err := nonNegativeEnvironmentInt("CHUNK_OVERLAP", 100)
	if err != nil {
		return err
	}
	embeddingDimensions, err := positiveEnvironmentInt("EMBEDDING_DIMENSIONS", 768)
	if err != nil {
		return err
	}
	ollamaBatchSize, err := positiveEnvironmentInt("OLLAMA_BATCH_SIZE", 8)
	if err != nil {
		return err
	}
	ollamaRequestTimeout, err := positiveEnvironmentDuration("OLLAMA_REQUEST_TIMEOUT", 2*time.Minute)
	if err != nil {
		return err
	}

	qdrantClient, err := qdrant.NewClient(&qdrant.Config{
		Host: environmentOrDefault("QDRANT_HOST", "localhost"),
		Port: qdrantPort,
		RetryConfig: &qdrant.RetryConfig{
			MaxRetries:  8,
			BaseBackoff: 500 * time.Millisecond,
			MaxBackoff:  5 * time.Second,
		},
	})
	if err != nil {
		return fmt.Errorf("create Qdrant client: %w", err)
	}
	defer qdrantClient.Close()

	textChunker, err := chunking.NewChunker(chunkSize, chunkOverlap)
	if err != nil {
		return fmt.Errorf("create text chunker: %w", err)
	}
	embeddingClient := embedder.NewOllamaEmbedding(
		environmentOrDefault("OLLAMA_URL", "http://localhost:11434"),
		environmentOrDefault("OLLAMA_MODEL", "nomic-embed-text"),
		ollamaRequestTimeout,
		ollamaBatchSize,
	)
	vectorRepository := qdrantrepository.NewQdrantRepository(qdrantClient)
	parser := parser.New()
	s3Storage, err := s3.New(ctx, s3.Config{
		Endpoint:  cfg.Storage.Endpoint,
		Region:    cfg.Storage.Region,
		Bucket:    cfg.Storage.Bucket,
		AccessKey: cfg.Storage.AccessKey,
		SecretKey: cfg.Storage.SecretKey,
	})
	processingService := service.NewProcessingService(vectorRepository, embeddingClient, textChunker, s3Storage, parser)
	processingHandler := transportkafka.NewKafkaHandler(processingService)

	topic := environmentOrDefault("KAFKA_TOPIC", "document.processing.requested")
	brokers := environmentList("KAFKA_BROKERS", "localhost:9092")
	consumer, err := brokerkafka.NewConsumer(
		brokers,
		environmentOrDefault("KAFKA_CONSUMER_GROUP", "process-worker-service"),
		[]string{topic},
		map[string]brokerkafka.Handler{topic: processingHandler},
	)
	if err != nil {
		return err
	}
	defer consumer.Close()

	if err := waitForDependencies(ctx, consumer, qdrantClient); err != nil {
		return fmt.Errorf("wait for dependencies: %w", err)
	}

	migrator := qdrantrepository.NewMigrator(qdrantClient, uint64(embeddingDimensions))
	if err := migrator.Migrate(ctx); err != nil {
		return fmt.Errorf("migrate Qdrant: %w", err)
	}

	httpProcessingHandler := http.NewProcessingHandler(processingService, jwtSecret)
	go func() {
		if err := nethttp.ListenAndServe(":8082", httpProcessingHandler); err != nil {
			log.Fatal(err)
		}
	}()

	logger.Info("process worker service started", "kafka_brokers", brokers, "kafka_topic", topic)
	if err := consumer.RunConsumer(ctx); err != nil {
		return fmt.Errorf("run Kafka consumer: %w", err)
	}

	logger.Info("process worker service stopped")
	return nil
}

type kafkaPinger interface {
	Ping(context.Context) error
}

func waitForDependencies(ctx context.Context, kafkaClient kafkaPinger, qdrantClient *qdrant.Client) error {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()

	timeoutContext, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	for {
		requestContext, requestCancel := context.WithTimeout(timeoutContext, 3*time.Second)
		kafkaError := kafkaClient.Ping(requestContext)
		_, qdrantError := qdrantClient.HealthCheck(requestContext)
		requestCancel()
		if kafkaError == nil && qdrantError == nil {
			return nil
		}

		select {
		case <-timeoutContext.Done():
			return timeoutContext.Err()
		case <-ticker.C:
		}
	}
}

func environmentOrDefault(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

func environmentList(key, fallback string) []string {
	values := strings.Split(environmentOrDefault(key, fallback), ",")
	result := make([]string, 0, len(values))
	for _, value := range values {
		if value = strings.TrimSpace(value); value != "" {
			result = append(result, value)
		}
	}
	return result
}

func positiveEnvironmentInt(key string, fallback int) (int, error) {
	value, err := nonNegativeEnvironmentInt(key, fallback)
	if err != nil {
		return 0, err
	}
	if value == 0 {
		return 0, fmt.Errorf("%s must be greater than zero", key)
	}
	return value, nil
}

func nonNegativeEnvironmentInt(key string, fallback int) (int, error) {
	rawValue := environmentOrDefault(key, strconv.Itoa(fallback))
	value, err := strconv.Atoi(rawValue)
	if err != nil || value < 0 {
		return 0, fmt.Errorf("%s must be a non-negative integer, got %q", key, rawValue)
	}
	return value, nil
}

func positiveEnvironmentDuration(key string, fallback time.Duration) (time.Duration, error) {
	rawValue := environmentOrDefault(key, fallback.String())
	value, err := time.ParseDuration(rawValue)
	if err != nil || value <= 0 {
		return 0, fmt.Errorf("%s must be a positive duration, got %q", key, rawValue)
	}
	return value, nil
}
