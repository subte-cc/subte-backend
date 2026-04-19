package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"subte.cc/internal/models"

	"github.com/jackc/pgx/v5/pgxpool"
)

// CreateUser inserts a user without invite validation
func CreateUser(pool *pgxpool.Pool, user *models.User) (*models.User, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	err := pool.QueryRow(ctx, `
		INSERT INTO users (email, password, invite_code, status, verification_token, updated_at)
		VALUES ($1, $2, $3, $4, $5, NOW())
		RETURNING id, email, invite_code, status, verification_token, created_at, updated_at
	`, user.Email, user.Password, user.InviteCode, user.Status, user.VerificationToken).Scan(
		&user.ID,
		&user.Email,
		&user.InviteCode,
		&user.Status,
		&user.VerificationToken,
		&user.CreatedAt,
		&user.UpdatedAt,
	)

	if err != nil {
		return nil, err
	}

	return user, nil
}

func CreateUserAtomic(pool *pgxpool.Pool, user *models.User, inviteCode string, maxUses int) (*models.User, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	tx, err := pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	if inviteCode != "" && maxUses > 0 {
		_, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtext($1))", inviteCode)
		if err != nil {
			return nil, fmt.Errorf("failed to acquire invite lock: %w", err)
		}

		var count int
		err = tx.QueryRow(ctx, "SELECT COUNT(*) FROM users WHERE invite_code = $1", inviteCode).Scan(&count)
		if err != nil {
			return nil, fmt.Errorf("failed to query invite code usage: %w", err)
		}

		if count >= maxUses {
			return nil, errors.New("invite code has reached its maximum uses")
		}
	}

	err = tx.QueryRow(ctx, `
		INSERT INTO users (email, password, invite_code, status, verification_token)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, email, invite_code, status, verification_token, created_at, updated_at
	`, user.Email, user.Password, user.InviteCode, user.Status, user.VerificationToken).Scan(
		&user.ID,
		&user.Email,
		&user.InviteCode,
		&user.Status,
		&user.VerificationToken,
		&user.CreatedAt,
		&user.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}

	if err = tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("failed to commit transaction: %w", err)
	}

	return user, nil
}

func DeleteUser(pool *pgxpool.Pool, userID string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// Delete user (rename email to free it up for re-registration)
	result, err := pool.Exec(ctx, `
		UPDATE users
		SET status = -1, 
		    email = 'deleted_' || id || '_' || email,
		    updated_at = now()
		WHERE id = $1 AND status != -1
	`, userID)

	if err != nil {
		return err
	}

	if result.RowsAffected() == 0 {
		return errors.New("user not found or already deleted")
	}

	// Delete api keys
	_, err = pool.Exec(ctx, `
		UPDATE api_keys
		SET status = -1
		WHERE user_id = $1 AND status != -1
	`, userID)

	if err != nil {
		return err
	}

	// Delete domains (and updates via cascade)
	_, err = pool.Exec(ctx, `
		DELETE FROM domains
		WHERE user_id = $1
	`, userID)

	if err != nil {
		return err
	}

	return nil
}

func GetUserByEmail(pool *pgxpool.Pool, email string) (*models.User, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var user models.User
	err := pool.QueryRow(ctx, `
		SELECT id, email, password, status, created_at, updated_at
		FROM users
		WHERE email = $1 AND status != -1
	`, email).Scan(
		&user.ID,
		&user.Email,
		&user.Password,
		&user.Status,
		&user.CreatedAt,
		&user.UpdatedAt,
	)

	if err != nil {
		return nil, err
	}

	return &user, nil
}

func GetUserByID(pool *pgxpool.Pool, id string) (*models.User, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var user models.User
	err := pool.QueryRow(ctx, `
		SELECT id, email, password, status, created_at, updated_at
		FROM users
		WHERE id = $1
	`, id).Scan(
		&user.ID,
		&user.Email,
		&user.Password,
		&user.Status,
		&user.CreatedAt,
		&user.UpdatedAt,
	)

	if err != nil {
		return nil, err
	}

	return &user, nil
}

func UpdateUserPassword(pool *pgxpool.Pool, newPassword string, userID string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_, err := pool.Exec(ctx, `
		UPDATE users
		SET password = $1, updated_at = now()
		WHERE id = $2 AND status != -1
	`, newPassword, userID)

	return err
}
func VerifyUserByToken(pool *pgxpool.Pool, token string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	result, err := pool.Exec(ctx, `
		UPDATE users
		SET status = 1, verification_token = NULL, updated_at = NOW()
		WHERE verification_token = $1 AND status = 0
	`, token)

	if err != nil {
		return err
	}

	if result.RowsAffected() == 0 {
		return errors.New("invalid or expired verification token")
	}

	return nil
}

func GetUserSummary(pool *pgxpool.Pool, userID string) (*models.UserSummary, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var summary models.UserSummary
	query := `
		SELECT u.email, u.status, u.created_at,
			   (SELECT COUNT(*) FROM domains WHERE user_id = u.id) as domain_count,
			   (SELECT created_at FROM api_keys WHERE user_id = u.id ORDER BY created_at DESC LIMIT 1) as token_generated_at
		FROM users u
		WHERE u.id = $1
	`
	err := pool.QueryRow(ctx, query, userID).Scan(
		&summary.Email,
		&summary.Status,
		&summary.CreatedAt,
		&summary.DomainCount,
		&summary.TokenGeneratedAt,
	)
	if err != nil {
		return nil, err
	}

	return &summary, nil
}
