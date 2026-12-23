package messagebroker

import (
	"context"
	"database/sql"
	"strings"

	"be-terramesh-auth-service/internal/database"
)

// MessageBroker adalah kontrak tunggal yang di-inject ke dalam Usecase.
type MessageBroker interface {
	Publish(ctx context.Context, input PublishInput) error
	WithinTransaction(ctx context.Context, fn func(txCtx context.Context) error) error
}

// Broker mengelola Transactional Outbox, Background Worker Async, dan Event Consumer secara terisolasi.
type Broker struct {
	db           *sql.DB
	kafkaClient  *database.KafkaClient
	producerName string
	store        *outboxStore
	worker       *OutboxWorker
}

func NewBroker(db *sql.DB, kafkaClient *database.KafkaClient, producerName string) *Broker {
	cleanProducer := strings.TrimSpace(producerName)
	if cleanProducer == "" {
		cleanProducer = "terramesh-service"
	}

	store := newOutboxStore(db)
	worker := newOutboxWorker(store, kafkaClient, cleanProducer)

	return &Broker{
		db:           db,
		kafkaClient:  kafkaClient,
		producerName: cleanProducer,
		store:        store,
		worker:       worker,
	}
}

// Publish mencatat pesan ke tbl_outbox (otomatis ikut transaksi SQL jika dipanggil di dalam WithinTransaction)
// lalu membangunkan OutboxWorker secara asynchronous di background tanpa memblokir HTTP response Gin.
func (b *Broker) Publish(ctx context.Context, input PublishInput) error {
	if b == nil || b.store == nil {
		return nil
	}

	if _, err := b.store.Enqueue(ctx, b.producerName, input); err != nil {
		return err
	}

	if b.worker != nil {
		registerAfterCommitOrRunNow(ctx, b.worker.Notify)
	}

	return nil
}

// WithinTransaction menjalankan operasi domain repository dan Publish outbox dalam 1 transaksi SQL atomik (anti Dual-Write).
func (b *Broker) WithinTransaction(ctx context.Context, fn func(txCtx context.Context) error) error {
	if b == nil {
		return fn(ctx)
	}
	return runWithinTransaction(ctx, b.db, fn)
}

// StartOutboxWorker menjalankan background relay tbl_outbox -> Kafka (panggil dengan `go broker.StartOutboxWorker(appCtx)`).
func (b *Broker) StartOutboxWorker(ctx context.Context) {
	if b == nil || b.worker == nil {
		return
	}
	b.worker.Start(ctx)
}

// NewConsumer membuat subscriber event baru untuk topik dan consumer group tertentu.
func (b *Broker) NewConsumer(topic, groupID string) *EventConsumer {
	var kc *database.KafkaClient
	if b != nil {
		kc = b.kafkaClient
	}
	return newEventConsumer(kc, topic, groupID)
}
