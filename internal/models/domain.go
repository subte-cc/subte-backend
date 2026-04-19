package models

import "time"

type Domain struct {
	ID        int        `json:"id" db:"id"`
	UserID    string     `json:"user_id" db:"user_id"`
	Subdomain string     `json:"subdomain" db:"subdomain"`
	IP        string     `json:"ip" db:"ip"`
	Status    int        `json:"status" db:"status"`
	CreatedAt time.Time  `json:"created_at" db:"created_at"`
	UpdatedAt *time.Time `json:"updated_at" db:"updated_at"`
}
