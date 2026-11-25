package main

import (
	"context"
	"flag"
	"fmt"
	pb "github.com/Sergey-1214/knowledge-base/subscription-service/gen/subscription/v1"
	"github.com/Sergey-1214/knowledge-base/subscription-service/internal/config"
	"github.com/Sergey-1214/knowledge-base/subscription-service/internal/repository/postgres"
	"github.com/Sergey-1214/knowledge-base/subscription-service/internal/service"
	transport "github.com/Sergey-1214/knowledge-base/subscription-service/internal/transport/grpc"
	httpapi "github.com/Sergey-1214/knowledge-base/subscription-service/internal/transport/http"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	if err := run(); err != nil {
		slog.Error("subscription service stopped", "error", err)
		os.Exit(1)
	}
}
func run() error {
	check := flag.Bool("healthcheck", false, "check local gRPC readiness")
	flag.Parse()
	if *check {
		address := os.Getenv("GRPC_ADDRESS")
		if address == "" {
			address = "localhost:50052"
		}
		if address[0] == ':' {
			address = "localhost" + address
		}
		conn, err := grpc.NewClient(address, grpc.WithTransportCredentials(insecure.NewCredentials()))
		if err != nil {
			return err
		}
		defer conn.Close()
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		v, err := healthpb.NewHealthClient(conn).Check(ctx, &healthpb.HealthCheckRequest{})
		if err != nil {
			return err
		}
		if v.Status != healthpb.HealthCheckResponse_SERVING {
			return fmt.Errorf("not serving")
		}
		return nil
	}
	cfg, err := config.SetupConfig()
	if err != nil {
		return err
	}
	db, err := postgres.NewDB(*cfg)
	if err != nil {
		return err
	}
	defer db.Close()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	repo := postgres.NewRepository(db)
	svc := service.New(repo, cfg.ReservationTTL)
	listener, err := net.Listen("tcp", cfg.Address)
	if err != nil {
		return err
	}
	defer listener.Close()
	server := grpc.NewServer(grpc.UnaryInterceptor(transport.Auth(cfg.JWTSecret, cfg.ServiceToken)))
	pb.RegisterSubscriptionServiceServer(server, transport.New(svc))
	h := health.NewServer()
	healthpb.RegisterHealthServer(server, h)
	h.SetServingStatus("", healthpb.HealthCheckResponse_SERVING)
	var workers sync.WaitGroup
	workers.Add(1)
	go func() {
		defer workers.Done()
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				cleanup, cancel := context.WithTimeout(ctx, 20*time.Second)
				users, err := repo.ExpiredUsers(cleanup)
				if err == nil {
					for _, u := range users {
						if err = svc.Cleanup(cleanup, u); err != nil {
							break
						}
					}
				}
				cancel()
				if err != nil && ctx.Err() == nil {
					slog.Error("reservation cleanup failed", "error", err)
				}
			}
		}
	}()
	done := make(chan error, 1)
	go func() { done <- server.Serve(listener) }()
	requestServer := &http.Server{Addr: ":8084", Handler: httpapi.RequestAPI{DB: db.Pool, Token: cfg.ServiceToken}.Handler()}
	go func() {
		if serveErr := requestServer.ListenAndServe(); serveErr != nil && serveErr != http.ErrServerClosed {
			slog.Error("subscription request API stopped", "error", serveErr)
		}
	}()
	slog.Info("subscription service listening", "address", cfg.Address)
	select {
	case err = <-done:
		stop()
		workers.Wait()
		return err
	case <-ctx.Done():
	}
	h.Shutdown()
	_ = requestServer.Shutdown(context.Background())
	drained := make(chan struct{})
	go func() { server.GracefulStop(); close(drained) }()
	select {
	case <-drained:
	case <-time.After(10 * time.Second):
		server.Stop()
		<-drained
	}
	workers.Wait()
	return nil
}
