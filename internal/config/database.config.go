package config

import (
	"fmt"
	"os"

	"github.com/joho/godotenv"
)

type Config struct {
	AppPort string
	DBDsn   string
}

func LoadDatabaseConfig() (*Config, error) {
	if err := godotenv.Load(); err != nil {
		_ = godotenv.Load("../../.env")
	}

	dsn := fmt.Sprintf(
		"host=%s port=%s user=%s password=%s dbname=%s sslmode=%s",
		getEnv("AUTH_DB_HOST", "localhost"),
		getEnv("AUTH_DB_PORT", "9500"),
		getEnv("AUTH_POSTGRES_USER", "postgres"),
		getEnv("AUTH_POSTGRES_PASSWORD", ""),
		getEnv("AUTH_POSTGRES_DB", "db_auth_terramesh"),
		getEnv("AUTH_DB_SSLMODE", "disable"),
	)

	return &Config{
		AppPort: getEnv("APP_PORT", "8420"),
		DBDsn:   dsn,
	}, nil
}

func getEnv(key, fallback string) string {
	if value, exists := os.LookupEnv(key); exists && value != "" {
		return value
	}
	return fallback
}
