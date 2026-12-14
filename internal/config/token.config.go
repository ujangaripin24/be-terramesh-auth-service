package config

import (
	"fmt"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

type TokenConfig struct {
	AccessSecret  string
	RefreshSecret string
	AccessTTL     time.Duration
	RefreshTTL    time.Duration
	CookieSecure  bool
	CookieDomain  string
}

func LoadTokenConfig() (*TokenConfig, error) {
	if err := godotenv.Load(); err != nil {
		_ = godotenv.Load()
	}

	accessSecret := strings.TrimSpace(getEnv("JWT_ACCESS_SECRET", ""))
	if accessSecret == "" {
		return nil, fmt.Errorf("JWT_ACCESS_SECRET wajib diatur di environment (.env)")
	}

	refreshSecret := strings.TrimSpace(getEnv("JWT_REFRESH_SECRET", ""))
	if refreshSecret == "" {
		return nil, fmt.Errorf("JWT_REFRESH_SECRET wajib diatur di environment (.env)")
	}

	accessTTL, err := time.ParseDuration(getEnv("ACCESS_TOKEN_TTL", "20m"))
	if err != nil || accessTTL <= 0 {
		accessTTL = 20 * time.Minute
	}

	refreshTTL, err := time.ParseDuration(getEnv("REFRESH_TOKEN_TTL", "168h"))
	if err != nil || refreshTTL <= 0 {
		refreshTTL = 7 * 24 * time.Hour
	}

	cookieSecure := strings.EqualFold(getEnv("COOKIE_SECURE", "false"), "true")
	cookieDomain := strings.TrimSpace(getEnv("COOKIE_DOMAIN", ""))

	return &TokenConfig{
		AccessSecret:  accessSecret,
		RefreshSecret: refreshSecret,
		AccessTTL:     accessTTL,
		RefreshTTL:    refreshTTL,
		CookieSecure:  cookieSecure,
		CookieDomain:  cookieDomain,
	}, nil
}
