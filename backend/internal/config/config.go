package config

import (
	"log"
	"os"
	"strconv"

	"github.com/joho/godotenv"
)

type Config struct {
	DatabaseURL          string
	Port                 string
	JWTSecret            string
	InviteRequired       bool
	InviteCodesPath      string
	OAuthCodebergEnabled bool
	OAuthGithubEnabled   bool
	OAuthGoogleEnabled   bool
	// CookieSecure should be true in production
	CookieSecure  bool
	AllowedOrigin string

	// Rate limiting global
	RateLimitGlobalRPS   float64
	RateLimitGlobalBurst int
	// Rate limiting strict
	RateLimitAuthRPS   float64
	RateLimitAuthBurst int
	// Rate limiting for authenticated API routes (domains, user, /up)
	RateLimitAPIRPS   float64
	RateLimitAPIBurst int

	// ALTCHA
	AltchaHMACKey string

	// Email Verification
	ResendAPIKey    string
	ResendFromEmail string
	BaseURL         string
}

func Load() (*Config, error) {
	var err error = godotenv.Load()

	if err != nil {
		log.Println("Warning: .env file not found, using environment variables")
	}

	allowedOrigin := os.Getenv("ALLOWED_ORIGIN")
	if allowedOrigin == "" {
		allowedOrigin = "http://localhost:3000"
	}

	config := &Config{
		DatabaseURL:          os.Getenv("DATABASE_URL"),
		Port:                 os.Getenv("PORT"),
		JWTSecret:            os.Getenv("JWT_SECRET"),
		InviteRequired:       os.Getenv("INVITE_REQUIRED") == "true",
		InviteCodesPath:      os.Getenv("INVITE_CODES_PATH"),
		OAuthCodebergEnabled: os.Getenv("OAUTH_CODEBERG_ENABLED") == "true",
		OAuthGithubEnabled:   os.Getenv("OAUTH_GITHUB_ENABLED") == "true",
		OAuthGoogleEnabled:   os.Getenv("OAUTH_GOOGLE_ENABLED") == "true",
		CookieSecure:         os.Getenv("COOKIE_SECURE") == "true",
		AllowedOrigin:        allowedOrigin,
		RateLimitGlobalRPS:   envFloat("RATE_LIMIT_GLOBAL_RPS", 30),
		RateLimitGlobalBurst: envInt("RATE_LIMIT_GLOBAL_BURST", 60),
		RateLimitAuthRPS:     envFloat("RATE_LIMIT_AUTH_RPS", 3),
		RateLimitAuthBurst:   envInt("RATE_LIMIT_AUTH_BURST", 5),
		RateLimitAPIRPS:      envFloat("RATE_LIMIT_API_RPS", 10),
		RateLimitAPIBurst:    envInt("RATE_LIMIT_API_BURST", 20),
		AltchaHMACKey:        os.Getenv("ALTCHA_HMAC_KEY"),
		ResendAPIKey:         os.Getenv("RESEND_API_KEY"),
		ResendFromEmail:      os.Getenv("RESEND_FROM_EMAIL"),
		BaseURL:              os.Getenv("BASE_URL"),
	}

	if config.InviteCodesPath == "" {
		config.InviteCodesPath = "invites.json"
	}

	return config, nil
}

func envFloat(key string, def float64) float64 {
	if v := os.Getenv(key); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			return f
		}
	}
	return def
}

func envInt(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		if i, err := strconv.Atoi(v); err == nil {
			return i
		}
	}
	return def
}
