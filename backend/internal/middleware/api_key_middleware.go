package middleware

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"subte.cc/internal/repository"
)

func ApiKeyMiddleware(pool *pgxpool.Pool) gin.HandlerFunc {
	return func(c *gin.Context) {
		token := c.GetHeader("X-API-Key")
		if token == "" {
			token = c.Query("token")
		}

		if token == "" {
			// We don't abort here because we want to allow the rate limiter
			// to fall back to IP if authentication is missing.
			// Handlers that REQUIRE authentication should check if "user_id" exists.
			c.Next()
			return
		}

		userID, err := repository.GetUserIDByAPIKey(pool, token)
		if err != nil {
			// If a token was provided but is invalid, we might want to stay unauthenticated
			// or abort. For /up endpoint, it expects a valid token.
			// But to be flexible, we just don't set user_id.
			c.Next()
			return
		}

		c.Set("user_id", userID)
		c.Next()
	}
}

// RequireApiKeyMiddleware enforces that a valid API key is provided.
// It will reject requests with missing or invalid API keys.
func RequireApiKeyMiddleware(pool *pgxpool.Pool) gin.HandlerFunc {
	return func(c *gin.Context) {
		token := c.GetHeader("X-API-Key")
		if token == "" {
			token = c.Query("token")
		}

		if token == "" {
			c.String(http.StatusUnauthorized, "KO")
			return
		}

		userID, err := repository.GetUserIDByAPIKey(pool, token)
		if err != nil {
			c.String(http.StatusUnauthorized, "KO")
			return
		}

		c.Set("user_id", userID)
		c.Next()
	}
}
