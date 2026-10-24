package config

import (
	"fmt"
	"os"
	"strconv"
	"time"

	"gopkg.in/yaml.v3"
)

type Config struct {
	DB                DBConfig     `yaml:"database"`
	Server            ServerConfig `yaml:"server"`
	JWTSecret         string       `yaml:"-"`
	ProcessingURL     string       `yaml:"-"`
	DeepseekAPIKey    string       `yaml:"-"`
	DeepseekModel     string       `yaml:"-"`
	DeepseekBaseURL   string       `yaml:"-"`
	GenerationWorkers int          `yaml:"-"`
}

type ServerConfig struct {
	Port int    `yaml:"port"`
	Host string `yaml:"host"`
}

type DBConfig struct {
	DSN     string        `yaml:"dsn"`
	Timeout time.Duration `yaml:"timeout"`
}

func NewConfig() (*Config, error) {
	file, err := os.ReadFile("config/config.yaml")
	if err != nil {
		return nil, fmt.Errorf("Failed to read config: %w", err)
	}

	var config Config

	if err := yaml.Unmarshal(file, &config); err != nil {
		return nil, fmt.Errorf("Failed to read config: %w", err)
	}

	if databaseURL := os.Getenv("DATABASE_URL"); databaseURL != "" {
		config.DB.DSN = databaseURL
	}
	if value := os.Getenv("SERVER_PORT"); value != "" {
		port, err := strconv.Atoi(value)
		if err != nil || port < 1 || port > 65535 {
			return nil, fmt.Errorf("SERVER_PORT must be between 1 and 65535")
		}
		config.Server.Port = port
	}
	config.JWTSecret = os.Getenv("JWT_SECRET")
	config.ProcessingURL = envOrDefault("PROCESSING_SERVICE_URL", "http://localhost:8082")
	config.DeepseekAPIKey = os.Getenv("DEEPSEEK_API_KEY")
	config.DeepseekModel = envOrDefault("DEEPSEEK_MODEL", "~deepseek/deepseek-v4-flash-latest")
	config.DeepseekBaseURL = envOrDefault("DEEPSEEK_BASE_URL", "https://routerai.ru/api/v1")
	config.GenerationWorkers = 2
	if value := os.Getenv("GENERATION_WORKERS"); value != "" {
		workers, err := strconv.Atoi(value)
		if err != nil || workers < 1 {
			return nil, fmt.Errorf("GENERATION_WORKERS must be a positive integer")
		}
		config.GenerationWorkers = workers
	}

	return &config, nil
}

func envOrDefault(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}
