package config

import (
	"fmt"
	"mime"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Server   ServerConfig   `yaml:"server"`
	Database DatabaseConfig `yaml:"database"`
	Storage  StorageConfig  `yaml:"storage"`
	Files    FileConfig     `yaml:"files"`
}

type ServerConfig struct {
	Address string `yaml:"address"`
}

type FileConfig struct {
	MaxUploadSizeBytes int64    `yaml:"max_upload_size_bytes"`
	AllowedExtensions  []string `yaml:"allowed_extensions"`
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
	applyEnvironment(&cfg)

	if cfg.Server.Address == "" {
		return Config{}, fmt.Errorf("server.address is required")
	}
	if cfg.Files.MaxUploadSizeBytes <= 0 {
		return Config{}, fmt.Errorf("files.max_upload_size_bytes must be positive")
	}
	if len(cfg.Files.AllowedExtensions) == 0 {
		return Config{}, fmt.Errorf("files.allowed_extensions must not be empty")
	}
	for _, allowedExtension := range cfg.Files.AllowedExtensions {
		extension := strings.ToLower(strings.TrimSpace(allowedExtension))
		if extension == "" || extension == "." || !strings.HasPrefix(extension, ".") ||
			filepath.Ext("file"+extension) != extension {
			return Config{}, fmt.Errorf("invalid allowed file extension %q", allowedExtension)
		}
		if mime.TypeByExtension(extension) == "" {
			return Config{}, fmt.Errorf("no MIME type registered for extension %q", allowedExtension)
		}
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

func applyEnvironment(cfg *Config) {
	if value := os.Getenv("DATABASE_URL"); value != "" {
		cfg.Database.DSN = value
	}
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
