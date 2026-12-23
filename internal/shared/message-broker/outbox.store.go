package messagebroker

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
)

type outboxStore struct {
	db *sql.DB
}

func newOutboxStore(db *sql.DB) *outboxStore {
	return &outboxStore{db: db}
}

func (s *outboxStore) Enqueue(ctx context.Context, producerName string, input PublishInput) (string, error) {
	if s == nil || s.db == nil {
		return "", fmt.Errorf("koneksi database outbox tidak tersedia")
	}

	topic := strings.TrimSpace(input.Topic)
	aggregateID := strings.TrimSpace(input.AggregateID)
	eventType := strings.TrimSpace(input.EventType)

	if topic == "" || aggregateID == "" || eventType == "" {
		return "", fmt.Errorf("parameter PublishInput tidak lengkap (topic=%q, aggregate_id=%q, event_type=%q)",
			topic, aggregateID, eventType)
	}

	exec := ExtractDBTX(ctx, s.db)

	var outboxID string
	if err := exec.QueryRowContext(ctx, `SELECT gen_random_uuid()`).Scan(&outboxID); err != nil {
		return "", fmt.Errorf("gagal membuat ID event outbox: %w", err)
	}

	payload, err := buildEnvelopeBytes(
		outboxID,
		aggregateID,
		eventType,
		producerName,
		input.SchemaVersion,
		input.Data,
	)
	if err != nil {
		return "", err
	}

	const insertQuery = `
		INSERT INTO tbl_outbox (
			id,
			aggregate_id,
			topic,
			event_type,
			payload,
			status
		)
		VALUES ($1, $2, $3, $4, $5, 'PENDING')
	`
	if _, err := exec.ExecContext(ctx, insertQuery, outboxID, aggregateID, topic, eventType, payload); err != nil {
		return "", fmt.Errorf("gagal mencatat event %s ke tbl_outbox: %w", eventType, err)
	}

	return outboxID, nil
}

func (s *outboxStore) ClaimPendingBatch(ctx context.Context, limit int) ([]OutboxRecord, error) {
	if s == nil || s.db == nil {
		return nil, fmt.Errorf("koneksi database outbox tidak tersedia")
	}
	if limit <= 0 {
		limit = 20
	}

	const query = `
		UPDATE tbl_outbox
		SET status = 'PROCESSING',
		    next_retry_at = NOW() + INTERVAL '30 seconds'
		WHERE id IN (
			SELECT id
			FROM tbl_outbox
			WHERE (status = 'PENDING' AND next_retry_at <= NOW())
			   OR (status = 'PROCESSING' AND next_retry_at <= NOW())
			ORDER BY created_at ASC
			LIMIT $1
			FOR UPDATE SKIP LOCKED
		)
		RETURNING id, aggregate_id, topic, event_type, payload, retry_count, created_at
	`

	rows, err := s.db.QueryContext(ctx, query, limit)
	if err != nil {
		return nil, fmt.Errorf("gagal mengambil antrean tbl_outbox: %w", err)
	}
	defer rows.Close()

	var records []OutboxRecord
	for rows.Next() {
		var rec OutboxRecord
		if err := rows.Scan(
			&rec.ID,
			&rec.AggregateID,
			&rec.Topic,
			&rec.EventType,
			&rec.Payload,
			&rec.RetryCount,
			&rec.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("gagal membaca baris tbl_outbox: %w", err)
		}
		records = append(records, rec)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterasi tbl_outbox: %w", err)
	}

	return records, nil
}

func (s *outboxStore) MarkSent(ctx context.Context, id string) error {
	if s == nil || s.db == nil {
		return fmt.Errorf("koneksi database outbox tidak tersedia")
	}

	const query = `
		UPDATE tbl_outbox
		SET status = 'SENT',
		    sent_at = NOW(),
		    last_error = NULL
		WHERE id = $1
	`
	_, err := s.db.ExecContext(ctx, query, id)
	return err
}

func (s *outboxStore) MarkRetryOrFailed(
	ctx context.Context,
	id string,
	nextRetryCount, maxRetries int,
	retryDelay time.Duration,
	errMsg string,
) error {
	if s == nil || s.db == nil {
		return fmt.Errorf("koneksi database outbox tidak tersedia")
	}

	if nextRetryCount >= maxRetries {
		const failQuery = `
			UPDATE tbl_outbox
			SET status = 'FAILED',
			    retry_count = $2,
			    last_error = $3
			WHERE id = $1
		`
		_, err := s.db.ExecContext(ctx, failQuery, id, nextRetryCount, errMsg)
		return err
	}

	nextRetryAt := time.Now().UTC().Add(retryDelay)
	const retryQuery = `
		UPDATE tbl_outbox
		SET status = 'PENDING',
		    retry_count = $2,
		    next_retry_at = $3,
		    last_error = $4
		WHERE id = $1
	`
	_, err := s.db.ExecContext(ctx, retryQuery, id, nextRetryCount, nextRetryAt, errMsg)
	return err
}
