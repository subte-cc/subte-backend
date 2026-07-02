package handlers

import (
	"time"

	altcha "github.com/altcha-org/altcha-lib-go/v2"
	"github.com/gin-gonic/gin"

	"subte.cc/internal/config"
)

func GetAltchaChallengeHandler(cfg *config.Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		expires := time.Now().Add(5 * time.Minute)
		challenge, err := altcha.CreateChallenge(altcha.CreateChallengeOptions{
			Algorithm:           "PBKDF2/SHA-256",
			DeriveKey:           altcha.DeriveKeyPBKDF2(),
			HMACSignatureSecret: cfg.AltchaHMACKey,
			Cost:                5000,
			KeyLength:           32,
			ExpiresAt:           &expires,
		})
		if err != nil {
			c.JSON(500, gin.H{"error": "failed to create challenge"})
			return
		}
		c.JSON(200, challenge)
	}
}
