package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"
)

// LoadInviteCodes reads codes and their max uses from a JSON file.
func LoadInviteCodes(path string) (map[string]int, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read invite codes file: %w", err)
	}

	var invites map[string]int
	if err := json.Unmarshal(data, &invites); err != nil {
		return nil, fmt.Errorf("failed to parse invite codes JSON: %w", err)
	}

	return invites, nil
}

// ValidateInviteCode checks if a code exists in the map and if it has uses left in the database.
func ValidateInviteCode(ctx context.Context, pool *pgxpool.Pool, code string, invites map[string]int) (bool, error) {
	maxUses, exists := invites[code]
	if !exists {
		return false, nil // Code doesnt exist
	}

	var count int
	query := "SELECT COUNT(*) FROM users WHERE invite_code = $1"
	err := pool.QueryRow(ctx, query, code).Scan(&count)
	if err != nil {
		return false, fmt.Errorf("failed to query invite code usage: %w", err)
	}

	if count >= maxUses {
		return false, errors.New("invite code has reached its maximum uses")
	}

	return true, nil
}
