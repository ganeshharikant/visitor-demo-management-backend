package config

import (
	"errors"
	"log"
	"os"
	"strings"

	"github.com/joho/godotenv"
)

type Config struct {
	Database Database
	Api      ServerConfig
	AWS      AWS
	Email    EmailConfig
	Storage  StorageConfig
}

var cfg *Config

func GetConfigs() *Config {
	if cfg == nil {
		cfg = New()
	}
	return cfg
}

// New loads process configuration, with .env as a local-development fallback.
func New() *Config {
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		log.Printf("load .env: %v", err)
	}
	loadLegacyEnvironmentAliases()

	aws := LoadAWS()
	cfg = &Config{
		Database: NewStore(),
		Api:      API(),
		AWS:      aws,
		Email: EmailConfig{
			Region:    aws.Region,
			FromEmail: SenderAddress,
			FromName:  env("SES_FROM_NAME", "PTHREE Team | LamaCode Tech"),
			Brochure:  strings.TrimSpace(os.Getenv("BROCHURE_PATH")),
			Catalogue: strings.TrimSpace(os.Getenv("CATALOGUE_PATH")),
		},
		Storage: NewStorage(aws),
	}
	return cfg
}

// loadLegacyEnvironmentAliases keeps deployments using the earlier VDMS names
// working while the canonical names follow Pthree's DB_, API_, and AWS_ prefixes.
func loadLegacyEnvironmentAliases() {
	aliases := map[string][]string{
		"DB_DRIVER":                    {"MYSQL_DRIVER"},
		"DB_HOST":                      {"MYSQL_HOST"},
		"DB_PORT":                      {"MYSQL_PORT"},
		"DB_NAME":                      {"MYSQL_DATABASE"},
		"DB_USER":                      {"MYSQL_USER"},
		"DB_PASS":                      {"MYSQL_PASSWORD"},
		"DB_CREATE_DATABASE":           {"MYSQL_CREATE_DATABASE"},
		"DB_MIGRATE_ON_STARTUP":        {"MIGRATE_ON_STARTUP"},
		"DB_SSL_MODE":                  {"MYSQL_SSL_MODE"},
		"DB_MAX_CONNECTION_POOL":       {"MYSQL_MAX_CONNECTION_POOL"},
		"DB_MAX_IDLE_CONNECTIONS":      {"MYSQL_MAX_IDLE_CONNECTIONS"},
		"DB_CONNECTIONS_MAX_LIFE_TIME": {"DB_CONNECTIONS_MAX_LIFETIME", "MYSQL_CONNECTIONS_MAX_LIFE_TIME"},
		"API_HOST":                     {"HOST"},
		"API_PORT":                     {"PORT"},
		"API_FRONTEND_ORIGIN":          {"FRONTEND_ORIGIN"},
		"API_UPLOAD_DIR":               {"UPLOAD_DIR"},
		"AWS_BUCKET":                   {"AWS_S3_BUCKET"},
		"AWS_SECRET_ACCESS_KEY":        {"AWS_SECRET_ACCESS_KEY_ID"},
	}

	for canonical, candidates := range aliases {
		if strings.TrimSpace(os.Getenv(canonical)) != "" {
			continue
		}
		for _, candidate := range candidates {
			if value := strings.TrimSpace(os.Getenv(candidate)); value != "" {
				_ = os.Setenv(canonical, value)
				break
			}
		}
	}
}

func env(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}
