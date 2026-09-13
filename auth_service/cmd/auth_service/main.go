package main

import (
	"context"
	"fmt"
	"log"
	"net"

	authv1 "github.com/Sergey-1214/knowledge-base/auth-service/gen/api/auth/v1"
	"github.com/Sergey-1214/knowledge-base/auth-service/internal/core"
	handler "github.com/Sergey-1214/knowledge-base/auth-service/internal/transport/http"
	"google.golang.org/grpc"

	"github.com/Sergey-1214/knowledge-base/auth-service/internal/config"
	"github.com/Sergey-1214/knowledge-base/auth-service/internal/repository/postgres"
	"github.com/Sergey-1214/knowledge-base/auth-service/internal/service"
)

func main() {
	cfg, err := config.NewConfig()
	if err != nil {
		log.Fatalf("Failed to create config: %s", err.Error())
	}

	ctx, cancel := context.WithTimeout(context.Background(), cfg.DB.Timeout)
	defer cancel()
	db, err := postgres.New(ctx, cfg)
	if err != nil {
		log.Fatalf("Failed to initialize database: %s", err.Error())
	}
	defer db.Close()

	repository := postgres.NewAuthRepository(db)
	securityService := core.NewSecurityService(cfg)
	txManager := postgres.NewTxManager(db.Pool)
	service := service.NewAuthService(repository, securityService, txManager)
	handler := handler.NewHandler(service)
	address := fmt.Sprintf("%s:%d", cfg.Server.Host, cfg.Server.Port)
	lis, err := net.Listen("tcp", address)
	if err != nil {
		log.Fatal(err)
	}
	srv := grpc.NewServer()
	authv1.RegisterAuthServiceServer(srv, handler)
	if err := srv.Serve(lis); err != nil {
		log.Fatal(err)
	}
	srv.GracefulStop()
}
