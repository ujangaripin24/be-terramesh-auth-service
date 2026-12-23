package messagebroker

import (
	"encoding/json"
	"fmt"
	"time"
)

const DefaultSchemaVersion = 1

type OutboxStatus string

const (
	OutboxStatusPending    OutboxStatus = "PENDING"
	OutboxStatusProcessing OutboxStatus = "PROCESSING"
	OutboxStatusSent       OutboxStatus = "SENT"
	OutboxStatusFailed     OutboxStatus = "FAILED"
)

// PublishInput adalah parameter tunggal untuk mengirim event dari Usecase mana pun.
type PublishInput struct {
	Topic         string
	AggregateID   string
	EventType     string
	SchemaVersion int
	Data          any
}

// EventEnvelope adalah format pembungkus pesan standar antar microservice TerraMesh.
type EventEnvelope struct {
	EventID       string          `json:"event_id"`
	EventType     string          `json:"event_type"`
	SchemaVersion int             `json:"schema_version"`
	Producer      string          `json:"producer"`
	AggregateID   string          `json:"aggregate_id,omitempty"`
	OccurredAt    time.Time       `json:"occurred_at"`
	Data          json.RawMessage `json:"data"`
}

// DecodeData menerjemahkan payload JSON event ke struct target milik masing-masing service.
func (e EventEnvelope) DecodeData(target any) error {
	if len(e.Data) == 0 {
		return fmt.Errorf("payload data event kosong (event_type=%s)", e.EventType)
	}
	if err := json.Unmarshal(e.Data, target); err != nil {
		return fmt.Errorf("gagal membaca payload event %s: %w", e.EventType, err)
	}
	return nil
}

// OutboxRecord merepresentasikan satu baris antrean pada tbl_outbox.
type OutboxRecord struct {
	ID          string
	AggregateID string
	Topic       string
	EventType   string
	Payload     []byte
	Status      OutboxStatus
	RetryCount  int
	NextRetryAt time.Time
	LastError   string
	CreatedAt   time.Time
	SentAt      *time.Time
}

func buildEnvelopeBytes(eventID, aggregateID, eventType, producer string, schemaVersion int, data any) ([]byte, error) {
	if schemaVersion <= 0 {
		schemaVersion = DefaultSchemaVersion
	}

	rawData, err := json.Marshal(data)
	if err != nil {
		return nil, fmt.Errorf("gagal serialisasi data event %s: %w", eventType, err)
	}

	env := EventEnvelope{
		EventID:       eventID,
		EventType:     eventType,
		SchemaVersion: schemaVersion,
		Producer:      producer,
		AggregateID:   aggregateID,
		OccurredAt:    time.Now().UTC(),
		Data:          rawData,
	}

	payload, err := json.Marshal(env)
	if err != nil {
		return nil, fmt.Errorf("gagal serialisasi envelope event %s: %w", eventType, err)
	}
	return payload, nil
}
