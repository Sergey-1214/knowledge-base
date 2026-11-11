package config

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Server              ServerConfig              `yaml:"server"`
	AuthService         AuthServiceConfig         `yaml:"auth_service"`
	DocumentService     DocumentServiceConfig     `yaml:"document_service"`
	AIChatService       AIChatServiceConfig       `yaml:"ai_chat_service"`
	SubscriptionService SubscriptionServiceConfig `yaml:"subscription_service"`
}

type ServerConfig struct {
	Address string `yaml:"address"`
}

type AuthServiceConfig struct {
	Address string `yaml:"address"`
}

type DocumentServiceConfig struct {
	Address string `yaml:"address"`
}

type AIChatServiceConfig struct {
	Address string `yaml:"address"`
}

type SubscriptionServiceConfig struct {
	Address string `yaml:"address"`
}

func Load(path string) (Config, error) {
	file, err := os.Open(path)
	if err != nil {
		return Config{}, fmt.Errorf("open config: %w", err)
	}
	defer file.Close()

	var cfg Config
	decoder := yaml.NewDecoder(file)
	decoder.KnownFields(true)
	if err := decoder.Decode(&cfg); err != nil {
		return Config{}, fmt.Errorf("decode config: %w", err)
	}

	applyEnvironment(&cfg)
	if cfg.SubscriptionService.Address == "" {
		cfg.SubscriptionService.Address = "localhost:50052"
	}

	if cfg.Server.Address == "" {
		return Config{}, fmt.Errorf("server.address is required")
	}
	if cfg.AuthService.Address == "" {
		return Config{}, fmt.Errorf("auth_service.address is required")
	}
	if cfg.DocumentService.Address == "" {
		return Config{}, fmt.Errorf("document_service.address is required")
	}
	if cfg.AIChatService.Address == "" {
		return Config{}, fmt.Errorf("ai_chat_service.address is required")
	}

	return cfg, nil
}

func applyEnvironment(cfg *Config) {
	if value := os.Getenv("SUBSCRIPTION_SERVICE_ADDRESS"); value != "" {
		cfg.SubscriptionService.Address = value
	}
	if value := os.Getenv("SERVER_ADDRESS"); value != "" {
		cfg.Server.Address = value
	}
	if value := os.Getenv("AUTH_SERVICE_ADDRESS"); value != "" {
		cfg.AuthService.Address = value
	}
	if value := os.Getenv("DOCUMENT_SERVICE_ADDRESS"); value != "" {
		cfg.DocumentService.Address = value
	}
	if value := os.Getenv("AI_CHAT_SERVICE_ADDRESS"); value != "" {
		cfg.AIChatService.Address = value
	}
}
