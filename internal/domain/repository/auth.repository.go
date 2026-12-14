package repository

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"be-terramesh-auth-service/internal/domain/entity"
	"be-terramesh-auth-service/internal/shared"

	"github.com/jackc/pgx/v5/pgconn"
)

type AuthRepository interface {
	Create(ctx context.Context, auth *entity.Auth) (*entity.Auth, error)
	ExistsByUsername(ctx context.Context, username string) (bool, error)
	ExistsByEmail(ctx context.Context, email string) (bool, error)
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
