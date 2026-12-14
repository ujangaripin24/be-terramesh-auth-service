package config

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

type MailerConfig struct {
	Host           string
	Port           int
	Service        string
	User           string
	Pass           string
	Secure         bool
	Timeout        time.Duration
	AppBaseURL     string
	ActivationTTL  time.Duration
	ResendCooldown time.Duration
}

func LoadMailerConfig() (*MailerConfig, error) {
	if err := godotenv.Load(); err != nil {
		_ = godotenv.Load("../../.env")
	}

	appPort := getEnv("APP_PORT", "8420")
	baseURL := strings.TrimRight(getEnv("APP_BASE_URL", fmt.Sprintf("http://localhost:%s", appPort)), "/")

	portStr := getEnv("SMTP_PORT", "465")
	port, err := strconv.Atoi(portStr)
	if err != nil {
		return nil, fmt.Errorf("SMTP_PORT tidak valid (%s): %w", portStr, err)
	}

	secure := strings.EqualFold(getEnv("SMTP_SECURE", "true"), "true")

	timeout, err := time.ParseDuration(getEnv("SMTP_TIMEOUT", "10s"))
	if err != nil {
		timeout = 10 * time.Second
	}

	activationTTL, err := time.ParseDuration(getEnv("ACTIVATION_TOKEN_TTL", "5m"))
	if err != nil || activationTTL <= 0 {
		activationTTL = 5 * time.Minute
	}

	resendCooldown, err := time.ParseDuration(getEnv("ACTIVATION_RESEND_COOLDOWN", "60s"))
	if err != nil || resendCooldown <= 0 {
		resendCooldown = 60 * time.Second
	}

	host := getEnv("SMTP_HOST", "smtp.gmail.com")
	service := getEnv("SMTP_SERVICE", "gmail")
	pass := getEnv("SMTP_PASS", "")
	if strings.EqualFold(service, "gmail") || strings.Contains(strings.ToLower(host), "gmail.com") {
		pass = strings.ReplaceAll(pass, " ", "")
	}

	return &MailerConfig{
		Host:           host,
		Port:           port,
		Service:        service,
		User:           getEnv("SMTP_USER", ""),
		Pass:           pass,
		Secure:         secure,
		Timeout:        timeout,
		AppBaseURL:     baseURL,
		ActivationTTL:  activationTTL,
		ResendCooldown: resendCooldown,
	}, nil
}
