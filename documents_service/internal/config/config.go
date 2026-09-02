package config

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Server   ServerConfig   `yaml:"server"`
	Database DatabaseConfig `yaml:"database"`
	Storage  StorageConfig  `yaml:"storage"`
}

type ServerConfig struct {
	Address            string `yaml:"address"`
	MaxUploadSizeBytes int64  `yaml:"max_upload_size_bytes"`
}

type DatabaseConfig struct {
	DSN            string `yaml:"dsn"`
	MaxConnections int32  `yaml:"max_connections"`
}

type StorageConfig struct {
	Endpoint  string `yaml:"endpoint"`
	Region    string `yaml:"region"`
	Bucket    string `yaml:"bucket"`
	AccessKey string `yaml:"access_key"`
	SecretKey string `yaml:"secret_key"`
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
	if cfg.Server.Address == "" {
		return Config{}, fmt.Errorf("server.address is required")
	}
	if cfg.Server.MaxUploadSizeBytes <= 0 {
		return Config{}, fmt.Errorf("server.max_upload_size_bytes must be positive")
	}
	if cfg.Database.DSN == "" {
		return Config{}, fmt.Errorf("database.dsn is required")
	}
	if cfg.Database.MaxConnections <= 0 {
		return Config{}, fmt.Errorf("database.max_connections must be positive")
	}
	if cfg.Storage.Region == "" || cfg.Storage.Bucket == "" {
		return Config{}, fmt.Errorf("storage.region and storage.bucket are required")
	}
	return cfg, nil
}
