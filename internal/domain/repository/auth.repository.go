package repository

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"strings"

	"be-terramesh-auth-service/internal/database"
	"be-terramesh-auth-service/internal/domain/entity"
	"be-terramesh-auth-service/internal/shared"

	"github.com/jackc/pgx/v5/pgconn"
)

type AuthRepository interface {
	Create(ctx context.Context, auth *entity.Auth) (*entity.Auth, error)
	ExistsByUsername(ctx context.Context, username string) (bool, error)
	ExistsByEmail(ctx context.Context, email string) (bool, error)
	FindByEmail(ctx context.Context, email string) (*entity.Auth, error)
	FindByID(ctx context.Context, id string) (*entity.Auth, error)
	ActivateUser(ctx context.Context, id string) (*entity.Auth, error)
	ActivateUserWithOutbox(ctx context.Context, id, topic, producerName string) (*entity.Auth, error)
	DeleteByID(ctx context.Context, id string) error
}

type postgresAuthRepository struct {
	db *sql.DB
}

func NewPostgresAuthRepository(db *sql.DB) AuthRepository {
	return &postgresAuthRepository{db: db}
}

func (r *postgresAuthRepository) ExistsByUsername(ctx context.Context, username string) (bool, error) {
	if r.db == nil {
		return false, shared.ErrDatabaseUnavailable
	}

	const query = `SELECT EXISTS(SELECT 1 FROM tbl_auth WHERE LOWER(username) = LOWER($1))`
	var exists bool
	if err := r.db.QueryRowContext(ctx, query, username).Scan(&exists); err != nil {
		return false, shared.NewInternalError("Gagal memeriksa ketersediaan username", err)
	}
	return exists, nil
}

func (r *postgresAuthRepository) ExistsByEmail(ctx context.Context, email string) (bool, error) {
	if r.db == nil {
		return false, shared.ErrDatabaseUnavailable
	}

	const query = `SELECT EXISTS(SELECT 1 FROM tbl_auth WHERE LOWER(email) = LOWER($1))`
	var exists bool
	if err := r.db.QueryRowContext(ctx, query, email).Scan(&exists); err != nil {
		return false, shared.NewInternalError("Gagal memeriksa ketersediaan email", err)
	}
	return exists, nil
}

func (r *postgresAuthRepository) FindByEmail(ctx context.Context, email string) (*entity.Auth, error) {
	if r.db == nil {
		return nil, shared.ErrDatabaseUnavailable
	}

	const query = `
		SELECT id, event_type, username, email, password, role, provider, is_active, created_at, updated_at
		FROM tbl_auth
		WHERE LOWER(email) = LOWER($1)
		LIMIT 1
	`

	user := &entity.Auth{}
	err := r.db.QueryRowContext(ctx, query, email).Scan(
		&user.ID,
		&user.EventType,
		&user.Username,
		&user.Email,
		&user.Password,
		&user.Role,
		&user.Provider,
		&user.IsActive,
		&user.CreatedAt,
		&user.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, shared.NewInternalError("Gagal mencari data pengguna berdasarkan email", err)
	}

	return user, nil
}

func (r *postgresAuthRepository) FindByID(ctx context.Context, id string) (*entity.Auth, error) {
	if r.db == nil {
		return nil, shared.ErrDatabaseUnavailable
	}

	const query = `
		SELECT id, event_type, username, email, password, role, provider, is_active, created_at, updated_at
		FROM tbl_auth
		WHERE id = $1
		LIMIT 1
	`

	user := &entity.Auth{}
	err := r.db.QueryRowContext(ctx, query, id).Scan(
		&user.ID,
		&user.EventType,
		&user.Username,
		&user.Email,
		&user.Password,
		&user.Role,
		&user.Provider,
		&user.IsActive,
		&user.CreatedAt,
		&user.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, shared.ErrUserNotFound
		}
		return nil, shared.NewInternalError("Gagal mencari data pengguna berdasarkan ID", err)
	}

	return user, nil
}

func (r *postgresAuthRepository) Create(ctx context.Context, auth *entity.Auth) (*entity.Auth, error) {
	if r.db == nil {
		return nil, shared.ErrDatabaseUnavailable
	}

	const query = `
		INSERT INTO tbl_auth (
			event_type,
			username,
			email,
			password,
			role,
			provider,
			is_active
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id, event_type, username, email, role, provider, is_active, created_at, updated_at
	`

	created := &entity.Auth{}
	err := r.db.QueryRowContext(
		ctx,
		query,
		auth.EventType,
		auth.Username,
		auth.Email,
		auth.Password,
		auth.Role,
		auth.Provider,
		auth.IsActive,
	).Scan(
		&created.ID,
		&created.EventType,
		&created.Username,
		&created.Email,
		&created.Role,
		&created.Provider,
		&created.IsActive,
		&created.CreatedAt,
		&created.UpdatedAt,
	)

	log.Printf("[auth.repository.go] activation register: %v", created.IsActive)

	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			switch {
			case pgErr.ConstraintName == "tbl_auth_username_key" || strings.Contains(pgErr.Detail, "(username)"):
				return nil, shared.ErrUsernameAlreadyExists
			case pgErr.ConstraintName == "tbl_auth_email_key" || strings.Contains(pgErr.Detail, "(email)"):
				return nil, shared.ErrEmailAlreadyExists
			default:
				return nil, shared.NewConflictError("DUPLICATE_DATA", "Username atau email sudah terdaftar")
			}
		}
		return nil, shared.NewInternalError("Gagal menyimpan data registrasi pengguna", err)
	}

	return created, nil
}

func (r *postgresAuthRepository) ActivateUser(ctx context.Context, id string) (*entity.Auth, error) {
	if r.db == nil {
		return nil, shared.ErrDatabaseUnavailable
	}

	const query = `
		UPDATE tbl_auth
		SET is_active = TRUE,
		    event_type = $2,
		    updated_at = NOW()
		WHERE id = $1
		RETURNING id, event_type, username, email, role, provider, is_active, created_at, updated_at
	`

	log.Printf("[auth.repository.go] Query: %s", query)

	updated := &entity.Auth{}
	err := r.db.QueryRowContext(ctx, query, id, entity.EventUserActivated).Scan(
		&updated.ID,
		&updated.EventType,
		&updated.Username,
		&updated.Email,
		&updated.Role,
		&updated.Provider,
		&updated.IsActive,
		&updated.CreatedAt,
		&updated.UpdatedAt,
	)

	log.Printf("[auth.repository.go] update: %v", updated.IsActive)

	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, shared.ErrUserNotFound
		}
		return nil, shared.NewInternalError("Gagal mengaktifkan akun pengguna", err)
	}

	return updated, nil
}

// ActivateUserWithOutbox menjalankan UPDATE tbl_auth (is_active = TRUE) dan INSERT tbl_outbox
// dalam 1 transaksi SQL atomik (Transactional Outbox Pattern — bebas Dual-Write Problem).
func (r *postgresAuthRepository) ActivateUserWithOutbox(
	ctx context.Context,
	id, topic, producerName string,
) (*entity.Auth, error) {
	if r.db == nil {
		return nil, shared.ErrDatabaseUnavailable
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, shared.NewInternalError("Gagal memulai transaksi aktivasi pengguna", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	const updateAuthQuery = `
		UPDATE tbl_auth
		SET is_active = TRUE,
		    event_type = $2,
		    updated_at = NOW()
		WHERE id = $1
		RETURNING id, event_type, username, email, role, provider, is_active, created_at, updated_at
	`

	updated := &entity.Auth{}
	err = tx.QueryRowContext(ctx, updateAuthQuery, id, entity.EventUserActivated).Scan(
		&updated.ID,
		&updated.EventType,
		&updated.Username,
		&updated.Email,
		&updated.Role,
		&updated.Provider,
		&updated.IsActive,
		&updated.CreatedAt,
		&updated.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, shared.ErrUserNotFound
		}
		return nil, shared.NewInternalError("Gagal mengaktifkan akun pengguna", err)
	}

	var outboxID string
	if err := tx.QueryRowContext(ctx, `SELECT gen_random_uuid()`).Scan(&outboxID); err != nil {
		return nil, shared.NewInternalError("Gagal membuat ID event outbox", err)
	}

	eventData := entity.UserActivatedEventData{
		ID:        updated.ID,
		Username:  updated.Username,
		Email:     updated.Email,
		Role:      string(updated.Role),
		Provider:  string(updated.Provider),
		IsActive:  updated.IsActive,
		CreatedAt: updated.CreatedAt.UTC(),
		UpdatedAt: updated.UpdatedAt.UTC(),
	}

	payload, err := database.BuildEventEnvelope(
		outboxID,
		entity.EventUserActivated,
		producerName,
		entity.UserActivatedSchemaVersion,
		eventData,
	)
	if err != nil {
		return nil, shared.NewInternalError("Gagal menyiapkan payload event aktivasi", err)
	}

	const insertOutboxQuery = `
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
	if _, err := tx.ExecContext(
		ctx,
		insertOutboxQuery,
		outboxID,
		updated.ID,
		topic,
		entity.EventUserActivated,
		payload,
	); err != nil {
		return nil, shared.NewInternalError("Gagal mencatat event aktivasi ke tbl_outbox", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, shared.NewInternalError("Gagal menyelesaikan transaksi aktivasi pengguna", err)
	}

	return updated, nil
}

func (r *postgresAuthRepository) DeleteByID(ctx context.Context, id string) error {
	if r.db == nil {
		return shared.ErrDatabaseUnavailable
	}

	_, err := r.db.ExecContext(ctx, `DELETE FROM tbl_auth WHERE id = $1`, id)
	return err
}
