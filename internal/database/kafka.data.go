package database

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"

	"be-terramesh-auth-service/internal/config"

	"github.com/segmentio/kafka-go"
	"github.com/segmentio/kafka-go/sasl/plain"
)

const DLTSuffix = ".dlt"

type EventEnvelope struct {
	EventID       string          `json:"event_id"`
	EventType     string          `json:"event_type"`
	SchemaVersion int             `json:"schema_version"`
	Producer      string          `json:"producer"`
	OccurredAt    time.Time       `json:"occurred_at"`
	Data          json.RawMessage `json:"data"`
}

func BuildEventEnvelope(eventID, eventType, producer string, schemaVersion int, data any) ([]byte, error) {
	rawData, err := json.Marshal(data)
	if err != nil {
		return nil, fmt.Errorf("gagal serialisasi data event: %w", err)
	}

	env := EventEnvelope{
		EventID:       eventID,
		EventType:     eventType,
		SchemaVersion: schemaVersion,
		Producer:      producer,
		OccurredAt:    time.Now().UTC(),
		Data:          rawData,
	}

	payload, err := json.Marshal(env)
	if err != nil {
		return nil, fmt.Errorf("gagal serialisasi envelope event: %w", err)
	}
	return payload, nil
}

type ConsumerOptions struct {
	Topic          string
	GroupID        string
	MaxRetries     int
	InitialBackoff time.Duration
	ProcessTimeout time.Duration
	Workers        int
}

type MessageHandler func(ctx context.Context, msg kafka.Message) error

type KafkaClient struct {
	Brokers   []string
	ClientID  string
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

	if cfg.AuthEventsTopic != "" {
		_ = conn.CreateTopics(
			kafka.TopicConfig{
				Topic:             cfg.AuthEventsTopic,
				NumPartitions:     3,
				ReplicationFactor: 1,
			},
			kafka.TopicConfig{
				Topic:             cfg.AuthEventsTopic + DLTSuffix,
				NumPartitions:     3,
				ReplicationFactor: 1,
			},
		)
	}

	transport := &kafka.Transport{
		DialTimeout: 10 * time.Second,
		IdleTimeout: 9 * time.Minute,
		ClientID:    cfg.ClientID,
		SASL:        mechanism,
	}

	writer := &kafka.Writer{
		Addr:                   kafka.TCP(cfg.Brokers...),
		Balancer:               &kafka.Hash{},
		Transport:              transport,
		RequiredAcks:           kafka.RequireAll,
		MaxAttempts:            3,
		WriteBackoffMin:        100 * time.Millisecond,
		WriteBackoffMax:        1 * time.Second,
		ReadTimeout:            10 * time.Second,
		WriteTimeout:           10 * time.Second,
		AllowAutoTopicCreation: true,
	}

	log.Printf("[SERVICE-AUTH] Terhubung ke KAFKA (%s)", strings.Join(cfg.Brokers, ","))

	return &KafkaClient{
		Brokers:   cfg.Brokers,
		ClientID:  cfg.ClientID,
		Dialer:    dialer,
		Transport: transport,
		Writer:    writer,
	}, nil
}

func (k *KafkaClient) PublishRaw(ctx context.Context, topic, key string, payload []byte, headers map[string]string) error {
	if k == nil || k.Writer == nil {
		return fmt.Errorf("koneksi Kafka belum diinisialisasi")
	}

	kafkaHeaders := make([]kafka.Header, 0, len(headers))
	for hk, hv := range headers {
		kafkaHeaders = append(kafkaHeaders, kafka.Header{
			Key:   hk,
			Value: []byte(hv),
		})
	}

	return k.Writer.WriteMessages(ctx, kafka.Message{
		Topic:   topic,
		Key:     []byte(key),
		Value:   payload,
		Headers: kafkaHeaders,
		Time:    time.Now().UTC(),
	})
}

func (k *KafkaClient) PublishJSON(ctx context.Context, topic, key string, payload any) error {
	data, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("gagal memformat payload JSON Kafka: %w", err)
	}
	return k.PublishRaw(ctx, topic, key, data, nil)
}

func (k *KafkaClient) PublishToDLT(
	ctx context.Context,
	originalMsg kafka.Message,
	consumerGroup string,
	retryCount int,
	cause error,
) error {
	if k == nil || k.Writer == nil {
		return fmt.Errorf("koneksi Kafka belum diinisialisasi")
	}

	dltTopic := originalMsg.Topic + DLTSuffix
	errMsg := "unknown error"
	if cause != nil {
		errMsg = cause.Error()
	}

	headers := make([]kafka.Header, 0, len(originalMsg.Headers)+5)
	headers = append(headers, originalMsg.Headers...)
	headers = append(headers,
		kafka.Header{Key: "x-original-topic", Value: []byte(originalMsg.Topic)},
		kafka.Header{Key: "x-consumer-group", Value: []byte(consumerGroup)},
		kafka.Header{Key: "x-retry-count", Value: []byte(strconv.Itoa(retryCount))},
		kafka.Header{Key: "x-error-message", Value: []byte(errMsg)},
		kafka.Header{Key: "x-failed-at", Value: []byte(time.Now().UTC().Format(time.RFC3339Nano))},
	)

	return k.Writer.WriteMessages(ctx, kafka.Message{
		Topic:   dltTopic,
		Key:     originalMsg.Key,
		Value:   originalMsg.Value,
		Headers: headers,
		Time:    time.Now().UTC(),
	})
}

// ConsumeWithDLT menerapkan Manual Commit (anti Poison ACK), Per-Message Timeout (anti Rebalance Storm),
// Bounded Queue (anti Backpressure), Exponential Backoff Retry, dan Dead Letter Topic (anti Head-of-Line Blocking).
func (k *KafkaClient) ConsumeWithDLT(ctx context.Context, opts ConsumerOptions, handler MessageHandler) error {
	if k == nil || k.Dialer == nil {
		return fmt.Errorf("koneksi Kafka belum diinisialisasi")
	}
	if opts.MaxRetries <= 0 {
		opts.MaxRetries = 3
	}
	if opts.InitialBackoff <= 0 {
		opts.InitialBackoff = 200 * time.Millisecond
	}
	if opts.ProcessTimeout <= 0 {
		opts.ProcessTimeout = 10 * time.Second
	}

	reader := kafka.NewReader(kafka.ReaderConfig{
		Brokers:           k.Brokers,
		GroupID:           opts.GroupID,
		Topic:             opts.Topic,
		Dialer:            k.Dialer,
		MinBytes:          1,
		MaxBytes:          10e6,
		QueueCapacity:     64,
		HeartbeatInterval: 3 * time.Second,
		SessionTimeout:    30 * time.Second,
		CommitInterval:    0,
	})
	defer reader.Close()

	for {
		msg, err := reader.FetchMessage(ctx)
		if err != nil {
			if errors.Is(err, context.Canceled) || ctx.Err() != nil {
				return nil
			}
			log.Printf("[KAFKA-CONSUMER] Gagal menarik pesan dari %s: %v", opts.Topic, err)
			select {
			case <-ctx.Done():
				return nil
			case <-time.After(time.Second):
				continue
			}
		}

		var lastErr error
		backoff := opts.InitialBackoff

		for attempt := 1; attempt <= opts.MaxRetries; attempt++ {
			msgCtx, cancel := context.WithTimeout(ctx, opts.ProcessTimeout)
			lastErr = handler(msgCtx, msg)
			cancel()

			if lastErr == nil {
				break
			}

			log.Printf("[KAFKA-CONSUMER] Percobaan %d/%d gagal pada topic=%s offset=%d: %v",
				attempt, opts.MaxRetries, msg.Topic, msg.Offset, lastErr)

			if attempt < opts.MaxRetries {
				select {
				case <-ctx.Done():
					return nil
				case <-time.After(backoff):
					backoff *= 2
				}
			}
		}

		if lastErr != nil {
			dltCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			dltErr := k.PublishToDLT(dltCtx, msg, opts.GroupID, opts.MaxRetries, lastErr)
			cancel()

			if dltErr != nil {
				log.Printf("[KAFKA-DLT] Gagal mengirim pesan ke DLT %s%s: %v", msg.Topic, DLTSuffix, dltErr)
				continue
			}
			log.Printf("[KAFKA-DLT] Pesan dialihkan ke %s%s (key=%s)", msg.Topic, DLTSuffix, string(msg.Key))
		}

		if err := reader.CommitMessages(ctx, msg); err != nil && ctx.Err() == nil {
			log.Printf("[KAFKA-CONSUMER] Gagal commit offset=%d pada topic=%s: %v", msg.Offset, msg.Topic, err)
		}
	}
}

func (k *KafkaClient) Close() error {
	if k != nil && k.Writer != nil {
		return k.Writer.Close()
	}
	return nil
}
