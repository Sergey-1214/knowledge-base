package config

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Storage StorageConfig `yaml:"storage"`
}

type StorageConfig struct {
	Endpoint  string `yaml:"endpoint"`
	Region    string `yaml:"region"`
	Bucket    string `yaml:"bucket"`
	AccessKey string
	SecretKey string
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

	return cfg, nil
}

func applyEnvironment(cfg *Config) {
	if value := os.Getenv("MINIO_ENDPOINT"); value != "" {
		cfg.Storage.Endpoint = value
	}
	if value := os.Getenv("MINIO_REGION"); value != "" {
		cfg.Storage.Region = value
	}
	if value := os.Getenv("MINIO_BUCKET"); value != "" {
		cfg.Storage.Bucket = value
	}
	if value := os.Getenv("MINIO_ACCESS_KEY"); value != "" {
		cfg.Storage.AccessKey = value
	}
	if value := os.Getenv("MINIO_SECRET_KEY"); value != "" {
		cfg.Storage.SecretKey = value
	}
}
