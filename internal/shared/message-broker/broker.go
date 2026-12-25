package messagebroker

import (
	"be-terramesh-auth-service/internal/database"
	"context"
	"database/sql"
	"strings"
)

type MessageBroker interface {
	Publish(ctx context.Context, input PublishInput) error
	WithinTransaction(ctx context.Context, fn func(txCtx context.Context) error) error
}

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

func (b *Broker) WithinTransaction(ctx context.Context, fn func(txCtx context.Context) error) error {
	if b == nil {
		return fn(ctx)
	}
	return runWithinTransaction(ctx, b.db, fn)
}

func (b *Broker) StartOutboxWorker(ctx context.Context) {
	if b == nil || b.worker == nil {
		return
	}
	b.worker.Start(ctx)
}

// NewConsumer membuat subscriber event baru (mendukung 1 topik maupun multi-topik sekaligus dalam 1 consumer group).
func (b *Broker) NewConsumer(topic, groupID string, extraTopics ...string) *EventConsumer {
	var kc *database.KafkaClient
	if b != nil {
		kc = b.kafkaClient
	}
	return newEventConsumer(kc, topic, groupID, extraTopics...)
}
