package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"be-terramesh-auth-service/internal/shared"

	"github.com/redis/go-redis/v9"
)

const (
	activationTokenKeyPrefix    = "auth:activation:token:"
	activationUserKeyPrefix     = "auth:activation:user:"
	activationCooldownKeyPrefix = "auth:activation:cooldown:"
)

type ActivationCacheRepository interface {
	SaveActivationToken(ctx context.Context, token, userID string, ttl time.Duration) error
	GetUserIDByToken(ctx context.Context, token string) (string, error)
	DeleteActivationToken(ctx context.Context, token, userID string) error
	GetResendCooldownTTL(ctx context.Context, userID string) (time.Duration, error)
	SetResendCooldown(ctx context.Context, userID string, cooldown time.Duration) error
}

type redisActivationRepository struct {
	rdb *redis.Client
}

func NewRedisActivationRepository(rdb *redis.Client) ActivationCacheRepository {
	return &redisActivationRepository{rdb: rdb}
}

func tokenKey(token string) string {
	return activationTokenKeyPrefix + token
}

func userTokenKey(userID string) string {
	return activationUserKeyPrefix + userID
}

func cooldownKey(userID string) string {
	return activationCooldownKeyPrefix + userID
}

func (r *redisActivationRepository) SaveActivationToken(ctx context.Context, token, userID string, ttl time.Duration) error {
	if r.rdb == nil {
		return shared.ErrCacheUnavailable
	}

	// Jika user masih memiliki token lama yang belum dipakai, hapus token lama agar hanya 1 token yang aktif
	oldToken, err := r.rdb.Get(ctx, userTokenKey(userID)).Result()
	if err != nil && !errors.Is(err, redis.Nil) {
		return shared.NewInternalError("Gagal memeriksa token aktivasi sebelumnya di Redis", err)
	}

	pipe := r.rdb.TxPipeline()
	if oldToken != "" && oldToken != token {
		pipe.Del(ctx, tokenKey(oldToken))
	}
	pipe.Set(ctx, tokenKey(token), userID, ttl)
	pipe.Set(ctx, userTokenKey(userID), token, ttl)

	if _, err := pipe.Exec(ctx); err != nil {
		return shared.NewInternalError("Gagal menyimpan token aktivasi ke Redis", err)
	}

	return nil
}

func (r *redisActivationRepository) GetUserIDByToken(ctx context.Context, token string) (string, error) {
	if r.rdb == nil {
		return "", shared.ErrCacheUnavailable
	}

	userID, err := r.rdb.Get(ctx, tokenKey(token)).Result()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return "", shared.ErrInvalidOrExpiredToken
		}
		return "", shared.NewInternalError("Gagal membaca token aktivasi dari Redis", err)
	}

	if userID == "" {
		return "", shared.ErrInvalidOrExpiredToken
	}

	return userID, nil
}

func (r *redisActivationRepository) DeleteActivationToken(ctx context.Context, token, userID string) error {
	if r.rdb == nil {
		return shared.ErrCacheUnavailable
	}

	keys := []string{tokenKey(token)}
	if userID != "" {
		keys = append(keys, userTokenKey(userID), cooldownKey(userID))
	}

	if err := r.rdb.Del(ctx, keys...).Err(); err != nil {
		return fmt.Errorf("gagal menghapus token aktivasi di Redis: %w", err)
	}
	return nil
}

func (r *redisActivationRepository) GetResendCooldownTTL(ctx context.Context, userID string) (time.Duration, error) {
	if r.rdb == nil {
		return 0, shared.ErrCacheUnavailable
	}

	ttl, err := r.rdb.TTL(ctx, cooldownKey(userID)).Result()
	if err != nil {
		return 0, shared.NewInternalError("Gagal memeriksa status cooldown aktivasi di Redis", err)
	}
	if ttl < 0 {
		return 0, nil
	}
	return ttl, nil
}

func (r *redisActivationRepository) SetResendCooldown(ctx context.Context, userID string, cooldown time.Duration) error {
	if r.rdb == nil {
		return shared.ErrCacheUnavailable
	}

	if err := r.rdb.Set(ctx, cooldownKey(userID), "1", cooldown).Err(); err != nil {
		return shared.NewInternalError("Gagal menyimpan status cooldown aktivasi di Redis", err)
	}
	return nil
}
