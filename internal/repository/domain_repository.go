package repository

import (
	"context"
	"errors"
	"time"

	"subte.cc/internal/models"

	"github.com/jackc/pgx/v5/pgxpool"
)

func CreateDomain(pool *pgxpool.Pool, domain *models.Domain) (*models.Domain, error) {
	var ctx context.Context
	var cancel context.CancelFunc
	ctx, cancel = context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var query string = `
		INSERT INTO domains (user_id, subdomain, ip)
		VALUES ($1, $2, $3)
		RETURNING id, user_id, subdomain, host(ip) as ip, status, created_at, updated_at
	`

	var d models.Domain
	err := pool.QueryRow(ctx, query, domain.UserID, domain.Subdomain, domain.IP).Scan(
		&d.ID,
		&d.UserID,
		&d.Subdomain,
		&d.IP,
		&d.Status,
		&d.CreatedAt,
		&d.UpdatedAt,
	)

	if err != nil {
		return nil, err
	}

	return &d, nil
}

func GetDomainsByUserID(pool *pgxpool.Pool, userID string) ([]models.Domain, error) {
	var ctx context.Context
	var cancel context.CancelFunc
	ctx, cancel = context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var query string = `
		SELECT id, user_id, subdomain, host(ip) as ip, status, created_at, updated_at
		FROM domains
		WHERE user_id = $1
		ORDER BY id ASC
	`

	rows, err := pool.Query(ctx, query, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var domains []models.Domain = []models.Domain{}

	for rows.Next() {
		var d models.Domain
		err := rows.Scan(
			&d.ID,
			&d.UserID,
			&d.Subdomain,
			&d.IP,
			&d.Status,
			&d.CreatedAt,
			&d.UpdatedAt,
		)
		if err != nil {
			return nil, err
		}
		domains = append(domains, d)
	}

	if err = rows.Err(); err != nil {
		return nil, err
	}

	return domains, nil
}

func UpdateDomainIP(pool *pgxpool.Pool, domainID int, userID string, newIP string) (*models.Domain, error) {
	var ctx context.Context
	var cancel context.CancelFunc
	ctx, cancel = context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var currentIP string
	checkQuery := `SELECT host(ip) FROM domains WHERE id = $1 AND user_id = $2`
	err := pool.QueryRow(ctx, checkQuery, domainID, userID).Scan(&currentIP)
	if err != nil {
		return nil, err
	}

	if currentIP == newIP {
		var query string = `
			SELECT id, user_id, subdomain, host(ip) as ip, status, created_at, updated_at
			FROM domains
			WHERE id = $1 AND user_id = $2
		`
		var d models.Domain
		err := pool.QueryRow(ctx, query, domainID, userID).Scan(
			&d.ID,
			&d.UserID,
			&d.Subdomain,
			&d.IP,
			&d.Status,
			&d.CreatedAt,
			&d.UpdatedAt,
		)
		if err != nil {
			return nil, err
		}
		return &d, nil
	}

	var query string = `
		UPDATE domains
		SET ip = $1, updated_at = CURRENT_TIMESTAMP
		WHERE id = $2 AND user_id = $3
		RETURNING id, user_id, subdomain, host(ip) as ip, status, created_at, updated_at
	`

	var d models.Domain
	err = pool.QueryRow(ctx, query, newIP, domainID, userID).Scan(
		&d.ID,
		&d.UserID,
		&d.Subdomain,
		&d.IP,
		&d.Status,
		&d.CreatedAt,
		&d.UpdatedAt,
	)

	if err != nil {
		return nil, err
	}

	return &d, nil
}

func DeleteDomain(pool *pgxpool.Pool, domainID int, userID string) error {
	var ctx context.Context
	var cancel context.CancelFunc
	ctx, cancel = context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var query string = `
		DELETE FROM domains
		WHERE id = $1 AND user_id = $2
	`

	_, err := pool.Exec(ctx, query, domainID, userID)
	return err
}

func UpdateDomainsIP(pool *pgxpool.Pool, subdomains []string, userID string, newIP string) error {
	var ctx context.Context
	var cancel context.CancelFunc
	ctx, cancel = context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var count int
	checkQuery := `
		SELECT COUNT(DISTINCT subdomain)
		FROM domains
		WHERE user_id = $1 AND subdomain = ANY($2)
	`
	err := pool.QueryRow(ctx, checkQuery, userID, subdomains).Scan(&count)
	if err != nil {
		return err
	}

	uniqueCount := 0
	seen := make(map[string]bool)
	for _, sub := range subdomains {
		if sub != "" && !seen[sub] {
			seen[sub] = true
			uniqueCount++
		}
	}

	if count == 0 || count != uniqueCount {
		return errors.New("domain(s) not found or not owned by user")
	}

	var query string = `
		UPDATE domains
		SET ip = $1, updated_at = CURRENT_TIMESTAMP
		WHERE user_id = $2 AND subdomain = ANY($3) AND ip != $1::inet
	`

	_, err = pool.Exec(ctx, query, newIP, userID, subdomains)
	return err
}
