package config

import (
	"fmt"
	"os"

	"github.com/joho/godotenv"
)

type RedisConfig struct {
	Host     string
	Port     string
	Password string
	Addr     string
}

func LoadRedisConfig() (*RedisConfig, error) {
	_ = godotenv.Load()

	host := os.Getenv("DATA_CACHE_HOST")
	port := os.Getenv("DATA_CACHE_PORT")
	password := os.Getenv("DATA_CACHE_PASSWORD")

	if host == "" {
		host = "127.0.0.1"
	}
	if port == "" {
		port = "6379"
	}

	return &RedisConfig{
		Host:     host,
		Port:     port,
		Password: password,
		Addr:     fmt.Sprintf("%s:%s", host, port),
	}, nil
}
