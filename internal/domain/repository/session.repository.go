package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"be-terramesh-auth-service/internal/shared"

	"github.com/redis/go-redis/v9"
)

const (
	refreshSessionKeyPrefix = "auth:refresh:"
	blacklistTokenKeyPrefix = "auth:blacklist:"
)

type RefreshSessionData struct {
	SessionID     string `json:"sid"`
	LastAccessJTI string `json:"last_jti"`
	ClientType    string `json:"client_type"`
	UpdatedAt     int64  `json:"updated_at"`
}

type SessionCacheRepository interface {
	SaveSessionAndRevokePrevious(
		ctx context.Context,
		userID, clientType, sessionID, accessJTI string,
		refreshTTL, accessBlacklistTTL time.Duration,
	) error
	GetSession(ctx context.Context, userID, clientType string) (*RefreshSessionData, error)
	UpdateSessionAccessJTI(ctx context.Context, userID, clientType, expectedSessionID, newAccessJTI string) error
	DeleteSession(ctx context.Context, userID, clientType string) (*RefreshSessionData, error)
	BlacklistAccessToken(ctx context.Context, jti string, ttl time.Duration) error
	IsAccessTokenBlacklisted(ctx context.Context, jti string) (bool, error)
}

type redisSessionRepository struct {
	rdb *redis.Client
}

func NewRedisSessionRepository(rdb *redis.Client) SessionCacheRepository {
	return &redisSessionRepository{rdb: rdb}
}

func refreshSessionKey(userID, clientType string) string {
	return fmt.Sprintf("%s%s:%s", refreshSessionKeyPrefix, userID, clientType)
}

func blacklistKey(jti string) string {
	return blacklistTokenKeyPrefix + jti
}

func (r *redisSessionRepository) SaveSessionAndRevokePrevious(
	ctx context.Context,
	userID, clientType, sessionID, accessJTI string,
	refreshTTL, accessBlacklistTTL time.Duration,
) error {
	if r.rdb == nil {
		return shared.ErrCacheUnavailable
	}

	key := refreshSessionKey(userID, clientType)

	// Cek apakah ada sesi device sebelumnya di tipe client yang sama (web/mobile)
	var oldJTI string
	oldRaw, err := r.rdb.Get(ctx, key).Result()
	if err != nil && !errors.Is(err, redis.Nil) {
		return shared.NewInternalError("Gagal memeriksa sesi login sebelumnya di Redis", err)
	}
	if oldRaw != "" {
		var oldData RefreshSessionData
		if jsonErr := json.Unmarshal([]byte(oldRaw), &oldData); jsonErr == nil {
			oldJTI = oldData.LastAccessJTI
		}
	}

	newData := RefreshSessionData{
		SessionID:     sessionID,
		LastAccessJTI: accessJTI,
		ClientType:    clientType,
		UpdatedAt:     time.Now().Unix(),
	}
	payload, err := json.Marshal(newData)
	if err != nil {
		return shared.NewInternalError("Gagal memformat data sesi login", err)
	}

	pipe := r.rdb.TxPipeline()
	// Otomatis blacklist access_token milik device ke-1 agar langsung ter-logout
	if oldJTI != "" && oldJTI != accessJTI && accessBlacklistTTL > 0 {
		pipe.Set(ctx, blacklistKey(oldJTI), "1", accessBlacklistTTL)
	}
	pipe.Set(ctx, key, payload, refreshTTL)

	if _, err := pipe.Exec(ctx); err != nil {
		return shared.NewInternalError("Gagal menyimpan sesi login ke Redis", err)
	}

	return nil
}

func (r *redisSessionRepository) GetSession(ctx context.Context, userID, clientType string) (*RefreshSessionData, error) {
	if r.rdb == nil {
		return nil, shared.ErrCacheUnavailable
	}

	raw, err := r.rdb.Get(ctx, refreshSessionKey(userID, clientType)).Result()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return nil, nil
		}
		return nil, shared.NewInternalError("Gagal membaca sesi login dari Redis", err)
	}

	var data RefreshSessionData
	if err := json.Unmarshal([]byte(raw), &data); err != nil {
		return nil, shared.NewInternalError("Data sesi login di Redis tidak valid", err)
	}

	return &data, nil
}

func (r *redisSessionRepository) UpdateSessionAccessJTI(
	ctx context.Context,
	userID, clientType, expectedSessionID, newAccessJTI string,
) error {
	if r.rdb == nil {
		return shared.ErrCacheUnavailable
	}

	existing, err := r.GetSession(ctx, userID, clientType)
	if err != nil {
		return err
	}
	if existing == nil || existing.SessionID != expectedSessionID {
		return shared.ErrSessionExpired
	}

	existing.LastAccessJTI = newAccessJTI
	existing.UpdatedAt = time.Now().Unix()

	payload, err := json.Marshal(existing)
	if err != nil {
		return shared.NewInternalError("Gagal memperbarui data sesi login", err)
	}

	key := refreshSessionKey(userID, clientType)
	if err := r.rdb.SetArgs(ctx, key, payload, redis.SetArgs{KeepTTL: true}).Err(); err != nil {
		return shared.NewInternalError("Gagal memperbarui sesi login di Redis", err)
	}

	// Pastikan key belum kedaluwarsa tepat saat SetArgs dijalankan
	ttl, err := r.rdb.TTL(ctx, key).Result()
	if err == nil && ttl <= 0 {
		_ = r.rdb.Del(ctx, key).Err()
		return shared.ErrSessionExpired
	}

	return nil
}

func (r *redisSessionRepository) DeleteSession(ctx context.Context, userID, clientType string) (*RefreshSessionData, error) {
	if r.rdb == nil {
		return nil, shared.ErrCacheUnavailable
	}

	existing, err := r.GetSession(ctx, userID, clientType)
	if err != nil {
		return nil, err
	}

	key := refreshSessionKey(userID, clientType)
	if err := r.rdb.Del(ctx, key).Err(); err != nil {
		return nil, shared.NewInternalError("Gagal menghapus sesi login dari Redis", err)
	}

	return existing, nil
}

func (r *redisSessionRepository) BlacklistAccessToken(ctx context.Context, jti string, ttl time.Duration) error {
	if jti == "" || ttl <= 0 {
		return nil
	}
	if r.rdb == nil {
		return shared.ErrCacheUnavailable
	}

	if err := r.rdb.Set(ctx, blacklistKey(jti), "1", ttl).Err(); err != nil {
		return shared.NewInternalError("Gagal mem-blacklist access token di Redis", err)
	}
	return nil
}

func (r *redisSessionRepository) IsAccessTokenBlacklisted(ctx context.Context, jti string) (bool, error) {
	if jti == "" {
		return false, nil
	}
	if r.rdb == nil {
		return false, shared.ErrCacheUnavailable
	}

	exists, err := r.rdb.Exists(ctx, blacklistKey(jti)).Result()
	if err != nil {
		return false, shared.NewInternalError("Gagal memeriksa status blacklist token di Redis", err)
	}
	return exists > 0, nil
}
