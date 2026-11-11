package config

import (
	"fmt"
	"os"
	"time"
)

type DB struct{ DSN string }
type Config struct {
	DB             DB
	Address        string
	JWTSecret      string
	ServiceToken   string
	ReservationTTL time.Duration
}

func SetupConfig() (*Config, error) {
	c := &Config{DB: DB{DSN: os.Getenv("DATABASE_URL")}, Address: os.Getenv("GRPC_ADDRESS"), JWTSecret: os.Getenv("JWT_SECRET"), ServiceToken: os.Getenv("SUBSCRIPTION_SERVICE_TOKEN"), ReservationTTL: time.Hour}
	if c.Address == "" {
		c.Address = ":50052"
	}
	if c.DB.DSN == "" || c.JWTSecret == "" || len(c.ServiceToken) < 32 {
		return nil, fmt.Errorf("DATABASE_URL, JWT_SECRET and SUBSCRIPTION_SERVICE_TOKEN (at least 32 bytes) are required")
	}
	if raw := os.Getenv("RESERVATION_TTL"); raw != "" {
		ttl, err := time.ParseDuration(raw)
		if err != nil || ttl < time.Minute || ttl > 24*time.Hour {
			return nil, fmt.Errorf("RESERVATION_TTL must be between 1m and 24h")
		}
		c.ReservationTTL = ttl
	}
	return c, nil
}
