package repository

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func GenerateAPIKey(pool *pgxpool.Pool, userID string) (string, error) {
	var ctx context.Context
	var cancel context.CancelFunc
	ctx, cancel = context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var rawKey string
	err := pool.QueryRow(ctx, "SELECT gen_random_uuid()").Scan(&rawKey)
	if err != nil {
		return "", err
	}

	hashBytes := sha256.Sum256([]byte(rawKey))
	hashedKey := hex.EncodeToString(hashBytes[:])

	_, err = pool.Exec(ctx, "DELETE FROM api_keys WHERE user_id = $1", userID)
	if err != nil {
		return "", err
	}

	_, err = pool.Exec(ctx, `
		INSERT INTO api_keys (user_id, key_hash) VALUES ($1, $2)
	`, userID, hashedKey)
	if err != nil {
		return "", err
	}

	return rawKey, nil
}

func GetUserIDByAPIKey(pool *pgxpool.Pool, rawKey string) (string, error) {
	var ctx context.Context
	var cancel context.CancelFunc
	ctx, cancel = context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	hashBytes := sha256.Sum256([]byte(rawKey))
	hashedKey := hex.EncodeToString(hashBytes[:])

	var userID string
	err := pool.QueryRow(ctx, "SELECT user_id FROM api_keys WHERE key_hash = $1", hashedKey).Scan(&userID)
	if err != nil {
		return "", err
	}

	return userID, nil
}
