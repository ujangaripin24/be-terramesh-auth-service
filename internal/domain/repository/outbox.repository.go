package repository

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"be-terramesh-auth-service/internal/domain/entity"
	"be-terramesh-auth-service/internal/shared"
)

type OutboxRepository interface {
	ClaimPendingBatch(ctx context.Context, limit int) ([]entity.OutboxEvent, error)
	MarkSent(ctx context.Context, id string) error
	MarkRetryOrFailed(ctx context.Context, id string, nextRetryCount, maxRetries int, retryDelay time.Duration, errMsg string) error
}

type postgresOutboxRepository struct {
	db *sql.DB
}

func NewPostgresOutboxRepository(db *sql.DB) OutboxRepository {
	return &postgresOutboxRepository{db: db}
}

func (r *postgresOutboxRepository) ClaimPendingBatch(ctx context.Context, limit int) ([]entity.OutboxEvent, error) {
	if r.db == nil {
		return nil, shared.ErrDatabaseUnavailable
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

	rows, err := r.db.QueryContext(ctx, query, limit)
	if err != nil {
		return nil, fmt.Errorf("gagal mengambil antrean tbl_outbox: %w", err)
	}
	defer rows.Close()

	var events []entity.OutboxEvent
	for rows.Next() {
		var evt entity.OutboxEvent
		if err := rows.Scan(
			&evt.ID,
			&evt.AggregateID,
			&evt.Topic,
			&evt.EventType,
			&evt.Payload,
			&evt.RetryCount,
			&evt.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("gagal membaca baris tbl_outbox: %w", err)
		}
		events = append(events, evt)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterasi tbl_outbox: %w", err)
	}

	return events, nil
}

func (r *postgresOutboxRepository) MarkSent(ctx context.Context, id string) error {
	if r.db == nil {
		return shared.ErrDatabaseUnavailable
	}

	const query = `
		UPDATE tbl_outbox
		SET status = 'SENT',
		    sent_at = NOW(),
		    last_error = NULL
		WHERE id = $1
	`
	_, err := r.db.ExecContext(ctx, query, id)
	return err
}

func (r *postgresOutboxRepository) MarkRetryOrFailed(
	ctx context.Context,
	id string,
	nextRetryCount, maxRetries int,
	retryDelay time.Duration,
	errMsg string,
) error {
	if r.db == nil {
		return shared.ErrDatabaseUnavailable
	}

	if nextRetryCount >= maxRetries {
		const failQuery = `
			UPDATE tbl_outbox
			SET status = 'FAILED',
			    retry_count = $2,
			    last_error = $3
			WHERE id = $1
		`
		_, err := r.db.ExecContext(ctx, failQuery, id, nextRetryCount, errMsg)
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
	_, err := r.db.ExecContext(ctx, retryQuery, id, nextRetryCount, nextRetryAt, errMsg)
	return err
}
