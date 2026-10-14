package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/Sergey-1214/knowledge-base/ai-chat-service/internal/config"
	"github.com/Sergey-1214/knowledge-base/ai-chat-service/internal/repository/postgres"
	"github.com/Sergey-1214/knowledge-base/ai-chat-service/internal/router"
	"github.com/Sergey-1214/knowledge-base/ai-chat-service/internal/service"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	if err := run(logger); err != nil {
		slog.Error("ai chat service stopped", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	cfg, err := config.NewConfig()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	if strings.TrimSpace(cfg.JWTSecret) == "" {
		return fmt.Errorf("JWT_SECRET is required")
	}

	db, err := postgres.NewDB(*cfg)
	if err != nil {
		return fmt.Errorf("connect to database: %w", err)
	}
	defer db.Close()

	chatRepository := postgres.NewChatRepository(db)
	messageRepository := postgres.NewMessageRepository(db)
	generationJobsRepository := postgres.NewGenerationJobsRepository(db)
	txManager := postgres.NewTxManager(db.Pool)

	chatService := service.NewChatService(chatRepository)
	messageService := service.NewMessageService(
		messageRepository,
		chatRepository,
		generationJobsRepository,
		txManager,
	)

	chatHandler := router.NewChatHandler(chatService)
	messageHandler := router.NewMessageHandler(messageService)

	server := &http.Server{
		Addr:              net.JoinHostPort(cfg.Server.Host, strconv.Itoa(cfg.Server.Port)),
		Handler:           router.New(chatHandler, messageHandler, cfg.JWTSecret, logger),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	shutdownSignal, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	serverError := make(chan error, 1)
	go func() {
		slog.Info("ai chat service started", "address", server.Addr)
		serverError <- server.ListenAndServe()
	}()

	select {
	case err := <-serverError:
		if !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("serve HTTP: %w", err)
		}
		return nil
	case <-shutdownSignal.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown HTTP server: %w", err)
	}

	slog.Info("ai chat service stopped")
	return nil
}
