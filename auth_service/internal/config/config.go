package config

import (
	"fmt"
	"os"
	"time"

	"gopkg.in/yaml.v3"
)

type Config struct {
	DB     DBConfig     `yaml:"database"`
	Server ServerConfig `yaml:"server"`
	Tokens Tokens       `yaml:"tokens"`
}

type ServerConfig struct {
	Port int    `yaml:"port"`
	Host string `yaml:"host"`
}

type DBConfig struct {
	DSN     string        `yaml:"dsn"`
	Timeout time.Duration `yaml:"timeout"`
}

type Tokens struct {
	AccessTokenTTLMinute  int `yaml:"access_token_ttl_minute"`
	RefreshTokenTTLMinute int `yaml:"refresh_token_ttl_minute"`
	Secret                string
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

	if secret := os.Getenv("JWT_SECRET"); secret != "" {
		config.Tokens.Secret = secret
	}

	return &config, nil
}
