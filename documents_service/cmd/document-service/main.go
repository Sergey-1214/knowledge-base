package main

import (
	"context"
	"flag"
	"log"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/Sergey-1214/knowledge-base/document-service/internal/config"
	"github.com/Sergey-1214/knowledge-base/document-service/internal/infrastructure/kafka"
	postgresrepository "github.com/Sergey-1214/knowledge-base/document-service/internal/repository/postgres"
	"github.com/Sergey-1214/knowledge-base/document-service/internal/service"
	storages3 "github.com/Sergey-1214/knowledge-base/document-service/internal/storage/s3"
	httptransport "github.com/Sergey-1214/knowledge-base/document-service/internal/transport/http"
	"github.com/Sergey-1214/knowledge-base/subscription-service/quota"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	configPath := flag.String("config", "configs/config.yml", "path to YAML config")
	flag.Parse()

	cfg, err := config.Load(*configPath)
	if err != nil {
		log.Fatal(err)
	}

	databaseConfig, err := pgxpool.ParseConfig(cfg.Database.DSN)
	if err != nil {
		log.Fatal(err)
	}
	databaseConfig.MaxConns = cfg.Database.MaxConnections

	databaseContext, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	database, err := pgxpool.NewWithConfig(databaseContext, databaseConfig)
	if err != nil {
		log.Fatal(err)
	}
	defer database.Close()

	if err := database.Ping(databaseContext); err != nil {
		log.Fatal(err)
	}

	fileStorage, err := storages3.New(context.Background(), storages3.Config{
		Endpoint:  cfg.Storage.Endpoint,
		Region:    cfg.Storage.Region,
		Bucket:    cfg.Storage.Bucket,
		AccessKey: cfg.Storage.AccessKey,
		SecretKey: cfg.Storage.SecretKey,
	})
	if err != nil {
		log.Fatal(err)
	}

	documentRepository := postgresrepository.NewDocumentRepository(database)
	brokers := []string{environmentOrDefault("KAFKA_BROKERS", "localhost:9092")}
	kafkaProducer, err := kafka.NewKafkaProducer(brokers)
	if err != nil {
		log.Fatal(err)
	}

	quotas, quotaConn, err := quota.NewClient(os.Getenv("SUBSCRIPTION_SERVICE_ADDRESS"), os.Getenv("SUBSCRIPTION_SERVICE_TOKEN"))
	if err != nil {
		log.Fatal(err)
	}
	defer quotaConn.Close()

	documentService := service.NewDocumentService(
		documentRepository,
		fileStorage,
		kafkaProducer,
		cfg.Files.MaxUploadSizeBytes,
		cfg.Files.AllowedExtensions,
		quotas,
	)
	handler := httptransport.NewHandler(documentService, cfg.Files.MaxUploadSizeBytes, logger)

	logger.Info("document service started", "address", cfg.Server.Address)
	if err := http.ListenAndServe(cfg.Server.Address, handler); err != nil {
		log.Fatal(err)
	}
}

func environmentOrDefault(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
