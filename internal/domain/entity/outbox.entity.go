package entity

import "time"

type OutboxStatus string

const (
	OutboxStatusPending    OutboxStatus = "PENDING"
	OutboxStatusProcessing OutboxStatus = "PROCESSING"
	OutboxStatusSent       OutboxStatus = "SENT"
	OutboxStatusFailed     OutboxStatus = "FAILED"

	UserActivatedSchemaVersion = 1
)

type OutboxEvent struct {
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

// UserActivatedEventData adalah payload bersih (tanpa password) yang dikirim ke service lain saat user sah aktif
type UserActivatedEventData struct {
	ID        string    `json:"id"`
	Username  string    `json:"username"`
	Email     string    `json:"email"`
	Role      string    `json:"role"`
	Provider  string    `json:"provider"`
	IsActive  bool      `json:"is_active"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}
