package messagebroker

import (
	"be-terramesh-auth-service/internal/database"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/segmentio/kafka-go"
)

type EventHandlerFunc func(ctx context.Context, event EventEnvelope) error

type EventConsumer struct {
	kafkaClient            *database.KafkaClient
	topics                 []string
	groupID                string
	supportedSchemaVersion int
	maxRetries             int
	initialBackoff         time.Duration
	processTimeout         time.Duration
	mu                     sync.RWMutex
	handlers               map[string]EventHandlerFunc
}

func newEventConsumer(kafkaClient *database.KafkaClient, primaryTopic, groupID string, extraTopics ...string) *EventConsumer {
	seen := make(map[string]struct{})
	var topics []string
	for _, raw := range append([]string{primaryTopic}, extraTopics...) {
		clean := strings.TrimSpace(raw)
		if clean == "" {
			continue
		}
		if _, ok := seen[clean]; !ok {
			seen[clean] = struct{}{}
			topics = append(topics, clean)
		}
	}

	return &EventConsumer{
		kafkaClient:            kafkaClient,
		topics:                 topics,
		groupID:                strings.TrimSpace(groupID),
		supportedSchemaVersion: DefaultSchemaVersion,
		maxRetries:             3,
		initialBackoff:         200 * time.Millisecond,
		processTimeout:         10 * time.Second,
		handlers:               make(map[string]EventHandlerFunc),
	}
}

func (c *EventConsumer) On(eventType string, handler EventHandlerFunc) *EventConsumer {
	if c == nil || handler == nil {
		return c
	}
	cleanType := strings.TrimSpace(eventType)
	if cleanType == "" {
		return c
	}
	c.mu.Lock()
	c.handlers[cleanType] = handler
	c.mu.Unlock()
	return c
}

func (c *EventConsumer) Start(ctx context.Context) {
	if c == nil || c.kafkaClient == nil || len(c.topics) == 0 || c.groupID == "" {
		return
	}

	c.mu.RLock()
	handlerCount := len(c.handlers)
	c.mu.RUnlock()

	topicLabel := strings.Join(c.topics, ",")
	if handlerCount == 0 {
		log.Printf("[EVENT-CONSUMER] Tidak ada event handler terdaftar pada topik=[%s], consumer tidak dijalankan", topicLabel)
		return
	}

	opts := database.ConsumerOptions{
		Topics:         c.topics,
		GroupID:        c.groupID,
		MaxRetries:     c.maxRetries,
		InitialBackoff: c.initialBackoff,
		ProcessTimeout: c.processTimeout,
	}

	if err := c.kafkaClient.ConsumeWithDLT(ctx, opts, c.handleRawMessage); err != nil {
		log.Printf("[EVENT-CONSUMER] Consumer topik=[%s] berhenti karena error: %v", topicLabel, err)
	}
}

func (c *EventConsumer) handleRawMessage(ctx context.Context, msg kafka.Message) error {
	var env EventEnvelope
	if err := json.Unmarshal(msg.Value, &env); err != nil {
		return fmt.Errorf("format JSON EventEnvelope tidak valid: %w", err)
	}

	if c.supportedSchemaVersion > 0 && env.SchemaVersion != c.supportedSchemaVersion {
		return fmt.Errorf("versi skema event tidak didukung: got=%d want=%d",
			env.SchemaVersion, c.supportedSchemaVersion)
	}

	c.mu.RLock()
	handler, exists := c.handlers[env.EventType]
	c.mu.RUnlock()

	if !exists {
		log.Printf("[EVENT-CONSUMER] Mengabaikan event_type=%s pada topik=%s (event_id=%s)",
			env.EventType, msg.Topic, env.EventID)
		return nil
	}

	return handler(ctx, env)
}
