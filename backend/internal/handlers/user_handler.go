package handlers

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	altcha "github.com/altcha-org/altcha-lib-go/v2"

	subteauth "subte.cc/internal/auth"
	"subte.cc/internal/config"
	"subte.cc/internal/email"
	"subte.cc/internal/models"
	"subte.cc/internal/repository"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
)

type RegisterRequest struct {
	Email      string `json:"email" binding:"required"`
	Password   string `json:"password" binding:"required"`
	InviteCode string `json:"invite_code"`
	Altcha     string `json:"altcha" binding:"required"`
}

type LoginRequest struct {
	Email    string `json:"email" binding:"required"`
	Password string `json:"password" binding:"required"`
	Altcha   string `json:"altcha" binding:"required"`
}

type LoginResponse struct {
	Token string `json:"token"`
}

type AuthConfigResponse struct {
	InviteRequired       bool `json:"invite_required"`
	OAuthCodebergEnabled bool `json:"oauth_codeberg_enabled"`
	OAuthGithubEnabled   bool `json:"oauth_github_enabled"`
	OAuthGoogleEnabled   bool `json:"oauth_google_enabled"`
}

type PasswordUpdateRequest struct {
	CurrentPassword string `json:"current_password" binding:"required"`
	NewPassword     string `json:"new_password" binding:"required"`
}

const (
	sessionDuration = 30 * time.Minute
)

func setAuthCookies(c *gin.Context, cfg *config.Config, token string, expires time.Time) {
	maxAge := int(time.Until(expires).Seconds())
	c.SetSameSite(http.SameSiteStrictMode)
	c.SetCookie("token", token, maxAge, "/", "", cfg.CookieSecure, true)
	c.SetCookie("auth_status", strconv.FormatInt(expires.Unix(), 10), maxAge, "/", "", cfg.CookieSecure, false)
}

func clearAuthCookies(c *gin.Context, cfg *config.Config) {
	c.SetSameSite(http.SameSiteStrictMode)
	c.SetCookie("token", "", -1, "/", "", cfg.CookieSecure, true)
	c.SetCookie("auth_status", "", -1, "/", "", cfg.CookieSecure, false)
}

func verifyAltcha(payload string, cfg *config.Config) (bool, error) {
	decoded, err := base64.StdEncoding.DecodeString(payload)
	if err != nil {
		return false, err
	}

	var p altcha.Payload
	if err := json.Unmarshal(decoded, &p); err != nil {
		return false, err
	}

	result, err := altcha.VerifySolution(altcha.VerifySolutionOptions{
		Challenge:           p.Challenge,
		Solution:            p.Solution,
		DeriveKey:           altcha.DeriveKeyPBKDF2(),
		HMACSignatureSecret: cfg.AltchaHMACKey,
	})
	if err != nil {
		return false, err
	}

	return result.Verified, nil
}

func GetAuthConfigHandler(cfg *config.Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		log.Printf("Serving Auth Config: InviteRequired=%v", cfg.InviteRequired)
		c.JSON(http.StatusOK, AuthConfigResponse{
			InviteRequired:       cfg.InviteRequired,
			OAuthCodebergEnabled: cfg.OAuthCodebergEnabled,
			OAuthGithubEnabled:   cfg.OAuthGithubEnabled,
			OAuthGoogleEnabled:   cfg.OAuthGoogleEnabled,
		})
	}
}

func CreateUserHandler(pool *pgxpool.Pool, cfg *config.Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		var registerRequest RegisterRequest

		if err := c.BindJSON(&registerRequest); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request format"})
			return
		}

		if len(registerRequest.Password) < 6 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Password must be at least 6 characters long!"})
			return
		}

		if len(registerRequest.Password) > 72 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Password must not exceed 72 characters!"})
			return
		}

		ok, err := verifyAltcha(registerRequest.Altcha, cfg)
		if err != nil || !ok {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid or expired captcha, please try again"})
			return
		}

		// Load invite codes and determine the max uses for this code (0 = unrestricted)
		var inviteCode string
		var maxUses int
		if cfg.InviteRequired {
			if registerRequest.InviteCode == "" {
				c.JSON(http.StatusBadRequest, gin.H{"error": "Invite code is required"})
				return
			}

			invites, err := subteauth.LoadInviteCodes(cfg.InviteCodesPath)
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to load invite codes"})
				return
			}

			uses, exists := invites[registerRequest.InviteCode]
			if !exists {
				c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid invite code"})
				return
			}

			inviteCode = registerRequest.InviteCode
			maxUses = uses
		}

		hashedPassword, err := bcrypt.GenerateFromPassword([]byte(registerRequest.Password), bcrypt.DefaultCost)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to hash password"})
			return
		}

		tokenBytes := make([]byte, 16)
		if _, err := rand.Read(tokenBytes); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to generate verification token"})
			return
		}
		verificationToken := hex.EncodeToString(tokenBytes)

		user := &models.User{
			Email:             registerRequest.Email,
			Password:          string(hashedPassword),
			InviteCode:        registerRequest.InviteCode,
			VerificationToken: verificationToken,
			Status:            0,
		}

		var createdUser *models.User
		if cfg.InviteRequired {
			createdUser, err = repository.CreateUserAtomic(pool, user, inviteCode, maxUses)
		} else {
			createdUser, err = repository.CreateUser(pool, user)
		}

		if err != nil {
			errStr := err.Error()
			if strings.Contains(errStr, "duplicate") || strings.Contains(errStr, "unique") {
				c.JSON(http.StatusBadRequest, gin.H{"error": "Email already registered"})
				return
			}
			if strings.Contains(errStr, "maximum uses") {
				c.JSON(http.StatusBadRequest, gin.H{"error": errStr})
				return
			}
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create user"})
			return
		}

		// Send verification email
		if cfg.ResendAPIKey != "" {
			err = email.SendVerificationEmail(cfg.ResendAPIKey, cfg.ResendFromEmail, createdUser.Email, createdUser.VerificationToken, cfg.BaseURL)
			if err != nil {
				log.Printf("Failed to send verification email: %v", err)
			}
		}

		c.JSON(http.StatusCreated, gin.H{"message": "Account created successfully! Please check your email to verify your account."})
	}
}

func LoginHandler(pool *pgxpool.Pool, cfg *config.Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		var loginRequest LoginRequest

		if err := c.BindJSON(&loginRequest); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}

		ok, err := verifyAltcha(loginRequest.Altcha, cfg)
		if err != nil || !ok {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid or expired captcha, please try again"})
			return
		}

		user, err := repository.GetUserByEmail(pool, loginRequest.Email)
		if err != nil {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid credentials"})
			return
		}

		if user.Status == 0 {
			c.JSON(http.StatusForbidden, gin.H{"error": "Please verify your email first"})
			return
		}

		err = bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(loginRequest.Password))
		if err != nil {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid credentials"})
			return
		}

		expires := time.Now().Add(sessionDuration)
		claims := jwt.MapClaims{
			"user_id": user.ID,
			"email":   user.Email,
			"exp":     expires.Unix(),
		}

		token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)

		tokenString, err := token.SignedString([]byte(cfg.JWTSecret))
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to generate token: " + err.Error()})
			return
		}

		setAuthCookies(c, cfg, tokenString, expires)
		c.JSON(http.StatusOK, gin.H{"message": "Login successful"})
	}
}

func LogoutHandler(cfg *config.Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		clearAuthCookies(c, cfg)

		c.JSON(http.StatusOK, gin.H{"message": "Logged out"})
	}
}

func GetMeHandler(pool *pgxpool.Pool) gin.HandlerFunc {
	return func(c *gin.Context) {
		userID, exists := c.Get("user_id")
		if !exists {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "user not found in token"})
			return
		}

		summary, err := repository.GetUserSummary(pool, userID.(string))
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch user summary"})
			return
		}

		c.JSON(http.StatusOK, summary)
	}
}

func GenerateKeyHandler(pool *pgxpool.Pool) gin.HandlerFunc {
	return func(c *gin.Context) {
		userID, exists := c.Get("user_id")
		if !exists {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "user not found in token"})
			return
		}

		user, err := repository.GetUserByID(pool, userID.(string))
		if err != nil || user.Status != 1 {
			c.JSON(http.StatusForbidden, gin.H{"error": "Account must be verified to generate API keys"})
			return
		}

		rawKey, err := repository.GenerateAPIKey(pool, userID.(string))
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to generate key"})
			return
		}

		c.JSON(http.StatusOK, gin.H{"token": rawKey})
	}
}

func VerifyAccountHandler(pool *pgxpool.Pool, cfg *config.Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		token := c.Query("token")
		if token == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Token is required"})
			return
		}

		err := repository.VerifyUserByToken(pool, token)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}

		c.Redirect(http.StatusFound, "https://subte.cc/login?verified=true")
	}
}

func UserDeleteHandler(pool *pgxpool.Pool, cfg *config.Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		userID, exists := c.Get("user_id")
		if !exists {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "user not found in token"})
			return
		}

		err := repository.DeleteUser(pool, userID.(string))
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to delete user"})
			return
		}

		clearAuthCookies(c, cfg)

		c.JSON(http.StatusOK, gin.H{"message": "User account deleted successfully"})
	}
}

func UpdateUserPasswordHandler(pool *pgxpool.Pool, cfg *config.Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req PasswordUpdateRequest

		if err := c.BindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request format"})
			return
		}

		if len(req.NewPassword) < 6 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "New password must be at least 6 characters long!"})
			return
		}

		if len(req.NewPassword) > 72 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "New password must not exceed 72 characters!"})
			return
		}

		userID, exists := c.Get("user_id")
		if !exists {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "user not found in token"})
			return
		}

		user, err := repository.GetUserByID(pool, userID.(string))
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch user"})
			return
		}

		err = bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(req.CurrentPassword))
		if err != nil {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid credentials"})
			return
		}

		hashedPassword, err := bcrypt.GenerateFromPassword([]byte(req.NewPassword), bcrypt.DefaultCost)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to hash password"})
			return
		}

		err = repository.UpdateUserPassword(pool, string(hashedPassword), userID.(string))
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update password"})
			return
		}

		clearAuthCookies(c, cfg)

		c.JSON(http.StatusOK, gin.H{"message": "Password updated successfully"})
	}
}
