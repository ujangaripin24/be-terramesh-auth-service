package database

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"be-terramesh-auth-service/internal/config"

	"github.com/segmentio/kafka-go"
	"github.com/segmentio/kafka-go/sasl/plain"
)

type KafkaClient struct {
	Brokers   []string
	Dialer    *kafka.Dialer
	Transport *kafka.Transport
	Writer    *kafka.Writer
}

func ConnectKafka(cfg *config.KafkaConfig) (*KafkaClient, error) {
	if cfg == nil || len(cfg.Brokers) == 0 {
		return nil, fmt.Errorf("konfigurasi broker Kafka tidak boleh kosong")
	}

	mechanism := plain.Mechanism{
		Username: cfg.Username,
		Password: cfg.Password,
	}

	dialer := &kafka.Dialer{
		Timeout:       10 * time.Second,
		DualStack:     true,
		ClientID:      cfg.ClientID,
		SASLMechanism: mechanism,
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	conn, err := dialer.DialContext(ctx, "tcp", cfg.Brokers[0])
	if err != nil {
		return nil, fmt.Errorf("gagal membuka koneksi ke Kafka (%s): %w", cfg.Brokers[0], err)
	}
	defer conn.Close()

	if _, err := conn.Brokers(); err != nil {
		return nil, fmt.Errorf("autentikasi SASL atau pembacaan metadata Kafka gagal (%s): %w", cfg.Brokers[0], err)
	}

	transport := &kafka.Transport{
		DialTimeout: 10 * time.Second,
		ClientID:    cfg.ClientID,
		SASL:        mechanism,
	}

	writer := &kafka.Writer{
		Addr:                   kafka.TCP(cfg.Brokers...),
		Balancer:               &kafka.LeastBytes{},
		Transport:              transport,
		RequiredAcks:           kafka.RequireOne,
		AllowAutoTopicCreation: true,
	}

	log.Println("[SERVICE-AUTH] Terhubung ke KAFKA")

	return &KafkaClient{
		Brokers:   cfg.Brokers,
		Dialer:    dialer,
		Transport: transport,
		Writer:    writer,
	}, nil
}

func (k *KafkaClient) PublishJSON(ctx context.Context, topic, key string, payload any) error {
	if k == nil || k.Writer == nil {
		return fmt.Errorf("koneksi Kafka belum diinisialisasi")
	}

	data, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("gagal memformat payload JSON Kafka: %w", err)
	}

	return k.Writer.WriteMessages(ctx, kafka.Message{
		Topic: topic,
		Key:   []byte(key),
		Value: data,
		Time:  time.Now(),
	})
}

func (k *KafkaClient) Close() error {
	if k != nil && k.Writer != nil {
		return k.Writer.Close()
	}
	return nil
}
