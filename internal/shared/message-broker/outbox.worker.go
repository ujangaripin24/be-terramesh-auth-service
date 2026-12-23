package messagebroker

import (
	"context"
	"encoding/json"
	"log"
	"strconv"
	"time"

	"be-terramesh-auth-service/internal/database"
)

const (
	defaultOutboxPollInterval = 3 * time.Second
	defaultOutboxBatchSize    = 20
	defaultOutboxMaxRetries   = 10
)

type OutboxWorker struct {
	store        *outboxStore
	kafkaClient  *database.KafkaClient
	producerName string
	pollInterval time.Duration
	batchSize    int
	maxRetries   int
	notifyCh     chan struct{}
}

func newOutboxWorker(
	store *outboxStore,
	kafkaClient *database.KafkaClient,
	producerName string,
) *OutboxWorker {
	if producerName == "" {
		producerName = "terramesh-service"
	}
	return &OutboxWorker{
		store:        store,
		kafkaClient:  kafkaClient,
		producerName: producerName,
		pollInterval: defaultOutboxPollInterval,
		batchSize:    defaultOutboxBatchSize,
		maxRetries:   defaultOutboxMaxRetries,
		notifyCh:     make(chan struct{}, 1),
	}
}

// Notify membangunkan worker secara non-blocking (async) agar segera mengirim antrean tbl_outbox ke Kafka.
func (w *OutboxWorker) Notify() {
	if w == nil {
		return
	}
	select {
	case w.notifyCh <- struct{}{}:
	default:
	}
}

func (w *OutboxWorker) Start(ctx context.Context) {
	if w == nil || w.store == nil || w.store.db == nil {
		return
	}

	log.Printf("[OUTBOX-WORKER] Background relay tbl_outbox -> Kafka aktif (producer=%s)", w.producerName)
	ticker := time.NewTicker(w.pollInterval)
	defer ticker.Stop()

	w.processBatch(ctx)

	for {
		select {
		case <-ctx.Done():
			log.Println("[OUTBOX-WORKER] Berhenti dengan bersih")
			return
		case <-w.notifyCh:
			w.processBatch(ctx)
		case <-ticker.C:
			w.processBatch(ctx)
		}
	}
}

func (w *OutboxWorker) processBatch(ctx context.Context) {
	if ctx.Err() != nil || w.kafkaClient == nil {
		return
	}

	claimCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	events, err := w.store.ClaimPendingBatch(claimCtx, w.batchSize)
	cancel()
	if err != nil {
		if ctx.Err() == nil {
			log.Printf("[OUTBOX-WORKER] Gagal memeriksa tbl_outbox: %v", err)
		}
		return
	}

	for _, evt := range events {
		if ctx.Err() != nil {
			return
		}
		w.dispatchSingleEvent(ctx, evt)
	}
}

func (w *OutboxWorker) dispatchSingleEvent(ctx context.Context, evt OutboxRecord) {
	pubCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	schemaVersion := DefaultSchemaVersion
	var meta struct {
		SchemaVersion int `json:"schema_version"`
	}
	if err := json.Unmarshal(evt.Payload, &meta); err == nil && meta.SchemaVersion > 0 {
		schemaVersion = meta.SchemaVersion
	}

	headers := map[string]string{
		"x-event-id":       evt.ID,
		"x-event-type":     evt.EventType,
		"x-schema-version": strconv.Itoa(schemaVersion),
		"x-producer":       w.producerName,
	}

	err := w.kafkaClient.PublishRaw(pubCtx, evt.Topic, evt.AggregateID, evt.Payload, headers)
	if err != nil {
		nextAttempt := evt.RetryCount + 1
		delay := computeExponentialBackoff(nextAttempt)

		dbCtx, dbCancel := context.WithTimeout(context.Background(), 5*time.Second)
		_ = w.store.MarkRetryOrFailed(dbCtx, evt.ID, nextAttempt, w.maxRetries, delay, err.Error())
		dbCancel()

		if nextAttempt >= w.maxRetries {
			log.Printf("[OUTBOX-WORKER] Event GAGAL PERMANEN setelah %d percobaan (id=%s aggregate=%s): %v",
				nextAttempt, evt.ID, evt.AggregateID, err)
		} else {
			log.Printf("[OUTBOX-WORKER] Gagal kirim ke Kafka (percobaan %d/%d, retry dalam %s, id=%s): %v",
				nextAttempt, w.maxRetries, delay, evt.ID, err)
		}
		return
	}

	dbCtx, dbCancel := context.WithTimeout(context.Background(), 5*time.Second)
	if markErr := w.store.MarkSent(dbCtx, evt.ID); markErr != nil {
		log.Printf("[OUTBOX-WORKER] Terkirim ke Kafka tetapi gagal update status SENT (id=%s): %v", evt.ID, markErr)
	} else {
		log.Printf("[OUTBOX-WORKER] Event %s berhasil dikirim ke topik %s (aggregate=%s, outbox_id=%s)",
			evt.EventType, evt.Topic, evt.AggregateID, evt.ID)
	}
	dbCancel()
}

func computeExponentialBackoff(attempt int) time.Duration {
	if attempt <= 1 {
		return 2 * time.Second
	}
	shift := min(attempt-1, 6)
	delay := time.Duration(1<<shift) * 2 * time.Second
	if delay > 2*time.Minute {
		return 2 * time.Minute
	}
	return delay
}
