package config

import (
	"fmt"
	"strings"

	"github.com/joho/godotenv"
)

const (
	DefaultAuthEventsTopic   = "terramesh.auth.user.events"
	DefaultUserEventsTopic   = "terramesh.user.events"
	DefaultAuthConsumerGroup = "terramesh-auth-service-group"
)

type KafkaConfig struct {
	Host            string
	Port            string
	Brokers         []string
	Username        string
	Password        string
	ClientID        string
	ConsumerGroup   string
	AuthEventsTopic string
	UserEventsTopic string
}

func LoadKafkaConfig() (*KafkaConfig, error) {
	godotenv.Load()

	host := strings.TrimSpace(getEnv("KAFKA_HOST", "localhost"))
	port := strings.TrimSpace(getEnv("KAFKA_PORT", "7900"))

	var brokers []string
	if rawBrokers := strings.TrimSpace(getEnv("KAFKA_BROKERS", "")); rawBrokers != "" {
		for _, b := range strings.Split(rawBrokers, ",") {
			if trimmed := strings.TrimSpace(b); trimmed != "" {
				brokers = append(brokers, trimmed)
			}
		}
	}
	if len(brokers) == 0 {
		brokers = []string{fmt.Sprintf("%s:%s", host, port)}
	}

	username := strings.TrimSpace(getEnv("KAFKA_SERVICE_USER", getEnv("KAFKA_ADMIN_USER", "")))
	password := strings.TrimSpace(getEnv("KAFKA_SERVICE_PASSWORD", getEnv("KAFKA_ADMIN_PASSWORD", "")))

	if username == "" || password == "" {
		return nil, fmt.Errorf("kredensial SASL Kafka (KAFKA_SERVICE_USER & KAFKA_SERVICE_PASSWORD) wajib diatur di .env")
	}

	clientID := strings.TrimSpace(getEnv("KAFKA_CLIENT_ID", "terramesh-auth-service"))
	consumerGroup := strings.TrimSpace(getEnv("KAFKA_CONSUMER_GROUP", DefaultAuthConsumerGroup))
	authEventsTopic := strings.TrimSpace(getEnv("KAFKA_TOPIC_AUTH_EVENTS", DefaultAuthEventsTopic))
	userEventsTopic := strings.TrimSpace(getEnv("KAFKA_TOPIC_USER_EVENTS", DefaultUserEventsTopic))

	return &KafkaConfig{
		Host:            host,
		Port:            port,
		Brokers:         brokers,
		Username:        username,
		Password:        password,
		ClientID:        clientID,
		ConsumerGroup:   consumerGroup,
		AuthEventsTopic: authEventsTopic,
		UserEventsTopic: userEventsTopic,
	}, nil
}
