package models

import "time"

type User struct {
	ID                string     `json:"id" db:"id"`
	Email             string     `json:"email" db:"email"`
	Password          string     `json:"-" db:"password"`
	InviteCode        string     `json:"invite_code" db:"invite_code"`
	Status            int        `json:"status" db:"status"`
	VerificationToken string     `json:"verification_token,omitempty" db:"verification_token"`
	CreatedAt         time.Time  `json:"created_at" db:"created_at"`
	UpdatedAt         *time.Time `json:"updated_at" db:"updated_at"`
}

type UserSummary struct {
	Email            string     `json:"email"`
	Status           int        `json:"status"`
	DomainCount      int        `json:"domain_count"`
	CreatedAt        time.Time  `json:"created_at"`
	TokenGeneratedAt *time.Time `json:"token_generated_at"`
}
