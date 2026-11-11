package main

import (
	"flag"
	"log"
	"log/slog"
	"net/http"
	"os"

	authv1 "github.com/Sergey-1214/knowledge-base/api_gateway/gen/api/auth/v1"
	"github.com/Sergey-1214/knowledge-base/api_gateway/internal/client"
	"github.com/Sergey-1214/knowledge-base/api_gateway/internal/config"
	"github.com/Sergey-1214/knowledge-base/api_gateway/internal/handler"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	configPath := flag.String("config", "config/config.yaml", "path to YAML config")
	flag.Parse()

	cfg, err := config.Load(*configPath)
	if err != nil {
		log.Fatal(err)
	}

	jwtSecret := os.Getenv("JWT_SECRET")
	if jwtSecret == "" {
		log.Fatal("JWT_SECRET is required")
	}

	conn, err := grpc.NewClient(
		cfg.AuthService.Address,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)

	if err != nil {
		log.Fatal("failed to connect to auth service")
	}
	defer conn.Close()

	grpcAuthServiceClient := authv1.NewAuthServiceClient(conn)
	authClient := client.NewAuthClient(grpcAuthServiceClient)
	documentClient, err := client.NewDocumentClient(cfg.DocumentService.Address, http.DefaultTransport, logger)
	if err != nil {
		log.Fatal(err)
	}
	chatClient, err := client.NewAIChatClient(cfg.AIChatService.Address, http.DefaultTransport, logger)
	if err != nil {
		log.Fatal(err)
	}

	subscriptionClient, subscriptionConnection, err := client.NewSubscriptionClient(cfg.SubscriptionService.Address, os.Getenv("SUBSCRIPTION_SERVICE_TOKEN"))
	if err != nil {
		log.Fatal(err)
	}
	defer subscriptionConnection.Close()
	subscriptionHandler := handler.NewSubscriptionHandler(subscriptionClient)
	authHandler := handler.NewAuthHandler(authClient)
	documentHandler := handler.NewDocumentHandler(documentClient)
	chatHandler := handler.NewAIChatHandler(chatClient)
	mux := http.NewServeMux()
	router := handler.NewRouter(authHandler, documentHandler, chatHandler, subscriptionHandler, jwtSecret)
	router.RegisterRoutes(mux)
	handler := handler.RequestIDMiddleware(handler.LoggingMiddleware(logger, handler.CORSMiddleware(mux)))
	server := &http.Server{
		Addr:    cfg.Server.Address,
		Handler: handler,
	}
	if err := server.ListenAndServe(); err != nil {
		log.Fatal("failed to start api gateway")
	}
}
