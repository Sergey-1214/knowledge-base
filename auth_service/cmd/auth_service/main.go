package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"

	authv1 "github.com/Sergey-1214/knowledge-base/auth-service/gen/api/auth/v1"
	"github.com/Sergey-1214/knowledge-base/auth-service/internal/core"
	"github.com/Sergey-1214/knowledge-base/auth-service/internal/domain"
	handler "github.com/Sergey-1214/knowledge-base/auth-service/internal/transport/http"
	"github.com/google/uuid"
	"google.golang.org/grpc"

	"github.com/Sergey-1214/knowledge-base/auth-service/internal/config"
	"github.com/Sergey-1214/knowledge-base/auth-service/internal/repository/postgres"
	"github.com/Sergey-1214/knowledge-base/auth-service/internal/service"
	"github.com/Sergey-1214/knowledge-base/subscription-service/quota"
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
	subscriptions, connection, err := quota.NewClient(os.Getenv("SUBSCRIPTION_SERVICE_ADDRESS"), os.Getenv("SUBSCRIPTION_SERVICE_TOKEN"))
	if err != nil {
		log.Fatal(err)
	}
	defer connection.Close()
	service := service.NewAuthService(repository, securityService, txManager, subscriptions)
	handler := handler.NewHandler(service)
	address := fmt.Sprintf("%s:%d", cfg.Server.Host, cfg.Server.Port)
	lis, err := net.Listen("tcp", address)
	if err != nil {
		log.Fatal(err)
	}
	srv := grpc.NewServer()
	authv1.RegisterAuthServiceServer(srv, handler)
	internal := http.NewServeMux()
	lookupUser := func(w http.ResponseWriter, r *http.Request) {
		if os.Getenv("SUBSCRIPTION_SERVICE_TOKEN") == "" || r.Header.Get("X-Service-Token") != os.Getenv("SUBSCRIPTION_SERVICE_TOKEN") {
			http.Error(w, "unauthorized", 401)
			return
		}
		var userErr error
		var user = new(domain.User)
		if id := r.URL.Query().Get("id"); id != "" {
			parsed, parseErr := uuid.Parse(id)
			if parseErr != nil {
				http.Error(w, "not found", 404)
				return
			}
			found, err := repository.GetUserByID(r.Context(), parsed)
			userErr = err
			if found != nil {
				user = found
			}
		} else {
			found, err := repository.GetUser(r.Context(), r.URL.Query().Get("email"))
			userErr = err
			if found != nil {
				user = found
			}
		}
		if userErr != nil {
			http.Error(w, "not found", 404)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"id": user.ID.String(), "email": user.Email})
	}
	internal.HandleFunc("GET /internal/users/by-email", lookupUser)
	internal.HandleFunc("GET /internal/users/by-id", lookupUser)
	go func() { _ = http.ListenAndServe(":8085", internal) }()
	if err := srv.Serve(lis); err != nil {
		log.Fatal(err)
	}
	srv.GracefulStop()
}
