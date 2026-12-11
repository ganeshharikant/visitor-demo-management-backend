package config

import (
	"bufio"
	"os"
	"strconv"
	"strings"
	"time"
)

type DatabaseConfig struct {
	Driver                 string
	Host                   string
	Port                   string
	Name                   string
	User                   string
	Pass                   string
	SSLMode                string
	CreateDatabase         bool
	MigrateOnStartup       bool
	MaxConnectionPool      int
	MaxIdleConnections     int
	ConnectionsMaxLifeTime time.Duration
}

type ServerConfig struct {
	Host              string
	Port              string
	FrontendOrigin    string
	UploadDir         string
	ReadHeaderTimeout time.Duration
	GracefulTimeout   time.Duration
}

type EmailConfig struct {
	Region    string
	FromEmail string
	FromName  string
	Brochure  string
	Catalogue string
}

type StorageConfig struct {
	Driver string
	Region string
	Bucket string
}

type Config struct {
	Database DatabaseConfig
	Api      ServerConfig
	Email    EmailConfig
	Storage  StorageConfig
}

var cfg *Config

// GetConfigs returns the singleton application configuration.
func GetConfigs() *Config {
	if cfg == nil {
		cfg = New()
	}
	return cfg
}

// New loads .env (when present) and builds a Config from environment variables.
func New() *Config {
	loadDotEnv(".env")
	cfg = &Config{
		Database: DatabaseConfig{
			Driver:                 envAny([]string{"DB_DRIVER", "MYSQL_DRIVER"}, "mysql"),
			Host:                   envAny([]string{"DB_HOST", "MYSQL_HOST"}, "localhost"),
			Port:                   envAny([]string{"DB_PORT", "MYSQL_PORT"}, "3306"),
			Name:                   envAny([]string{"DB_NAME", "MYSQL_DATABASE"}, ""),
			User:                   envAny([]string{"DB_USER", "MYSQL_USER"}, ""),
			Pass:                   envAny([]string{"DB_PASS", "MYSQL_PASSWORD"}, ""),
			CreateDatabase:         envBoolAny([]string{"DB_CREATE_DATABASE", "MYSQL_CREATE_DATABASE"}, false),
			MigrateOnStartup:       envBoolAny([]string{"DB_MIGRATE_ON_STARTUP", "MIGRATE_ON_STARTUP"}, true),
			SSLMode:                envAny([]string{"DB_SSL_MODE", "MYSQL_SSL_MODE"}, "disable"),
			MaxConnectionPool:      envIntAny([]string{"DB_MAX_CONNECTION_POOL", "MYSQL_MAX_CONNECTION_POOL"}, 10),
			MaxIdleConnections:     envIntAny([]string{"DB_MAX_IDLE_CONNECTIONS", "MYSQL_MAX_IDLE_CONNECTIONS"}, 5),
			ConnectionsMaxLifeTime: envDurationAny([]string{"DB_CONNECTIONS_MAX_LIFE_TIME", "MYSQL_CONNECTIONS_MAX_LIFE_TIME"}, 5*time.Minute),
		},
		Api: ServerConfig{
			Host:              env("HOST", ""),
			Port:              env("PORT", "8080"),
			FrontendOrigin:    env("FRONTEND_ORIGIN", "http://localhost:3000"),
			UploadDir:         env("UPLOAD_DIR", "./uploads"),
			ReadHeaderTimeout: 5 * time.Second,
			GracefulTimeout:   5 * time.Second,
		},
		Email: EmailConfig{
			Region:    os.Getenv("AWS_REGION"),
			FromEmail: os.Getenv("SES_FROM_EMAIL"),
			FromName:  env("SES_FROM_NAME", "PTHREE Team | LamaCode Tech"),
			Brochure:  os.Getenv("BROCHURE_PATH"),
			Catalogue: os.Getenv("CATALOGUE_PATH"),
		},
		Storage: StorageConfig{
			Driver: env("STORAGE_DRIVER", "local"),
			Region: os.Getenv("AWS_REGION"),
			Bucket: os.Getenv("AWS_S3_BUCKET"),
		},
	}
	return cfg
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envAny(keys []string, fallback string) string {
	for _, key := range keys {
		if value := strings.TrimSpace(os.Getenv(key)); value != "" {
			return value
		}
	}
	return fallback
}

func envIntAny(keys []string, fallback int) int {
	value := envAny(keys, "")
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed < 0 {
		return fallback
	}
	return parsed
}

func envDurationAny(keys []string, fallback time.Duration) time.Duration {
	value := envAny(keys, "")
	if value == "" {
		return fallback
	}
	parsed, err := time.ParseDuration(value)
	if err != nil || parsed < 0 {
		return fallback
	}
	return parsed
}

func envBool(key string, fallback bool) bool {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func envBoolAny(keys []string, fallback bool) bool {
	for _, key := range keys {
		if value := strings.TrimSpace(os.Getenv(key)); value != "" {
			parsed, err := strconv.ParseBool(value)
			if err == nil {
				return parsed
			}
			return fallback
		}
	}
	return fallback
}

func loadDotEnv(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		v = strings.Trim(v, `"'`)
		if k != "" && os.Getenv(k) == "" {
			_ = os.Setenv(k, v)
		}
	}
}
