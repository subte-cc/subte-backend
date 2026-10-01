package main

import (
	"log"
	"net/http"
	"time"

	"subte.cc/internal/config"
	"subte.cc/internal/database"
	"subte.cc/internal/handlers"
	"subte.cc/internal/middleware"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	var cfg *config.Config
	var err error
	cfg, err = config.Load()

	if err != nil {
		log.Fatal("Failed to load configuration:", err)
	}

	var pool *pgxpool.Pool
	pool, err = database.Connect(cfg.DatabaseURL)

	if err != nil {
		log.Fatal("Failed to connect to database:", err)
	}

	defer pool.Close()

	var router *gin.Engine = gin.Default()
	router.SetTrustedProxies([]string{"127.0.0.1", "172.16.0.0/12"})

	router.Use(cors.New(cors.Config{
		AllowOrigins:     []string{cfg.AllowedOrigin},
		AllowMethods:     []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Content-Type", "X-API-Key"},
		AllowCredentials: true,
		MaxAge:           12 * time.Hour,
	}))

	// Global Rate Limiter and Body Size Limiter
	router.Use(func(c *gin.Context) {
		// Limit request body size to 1MB max to prevent memory exhaustion
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1048576)
		c.Next()
	})
	router.Use(middleware.GlobalRateLimiter(cfg))

	router.GET("/", func(c *gin.Context) {
		c.JSON(200, gin.H{
			"message":  "subte.cc API is running",
			"status":   "success",
			"database": "connected",
		})
	})

	router.GET("/api/auth/config", handlers.GetAuthConfigHandler(cfg))
	router.GET("/api/auth/challenge", handlers.GetAltchaChallengeHandler(cfg))
	// Auth endpoints get their own stricter rate limiter, as a treat.
	authRL := middleware.AuthRateLimiter(cfg)
	router.POST("/api/auth/register", authRL, handlers.CreateUserHandler(pool, cfg))
	router.POST("/api/auth/login", authRL, handlers.LoginHandler(pool, cfg))
	router.GET("/api/auth/verify", handlers.VerifyAccountHandler(pool, cfg))
	router.POST("/api/auth/logout", handlers.LogoutHandler(cfg))

	apiRL := middleware.APIRateLimiter(cfg)

	domainRoutes := router.Group("/api/domains")
	domainRoutes.Use(middleware.AuthMiddleware(cfg), apiRL)
	{
		domainRoutes.POST("", handlers.CreateDomainHandler(pool))
		domainRoutes.GET("", handlers.GetDomainsHandler(pool))
		domainRoutes.PUT("/:id", handlers.UpdateDomainHandler(pool))
		domainRoutes.DELETE("/:id", handlers.DeleteDomainHandler(pool))
	}

	userRoutes := router.Group("/api/user")
	userRoutes.Use(middleware.AuthMiddleware(cfg), apiRL)
	{
		userRoutes.DELETE("/delete", handlers.UserDeleteHandler(pool, cfg))
		userRoutes.PUT("/password", authRL, handlers.UpdateUserPasswordHandler(pool, cfg))
		userRoutes.GET("/me", handlers.GetMeHandler(pool))
		userRoutes.POST("/key", handlers.GenerateKeyHandler(pool))
	}

	// Dedicated rate limiter for /up endpoint
	upRL := middleware.AccountRateLimiter(cfg)

	router.GET("/up", middleware.RequireApiKeyMiddleware(pool), upRL, handlers.UpdateIPEndpoint(pool))

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	log.Printf("Starting server on port %s", cfg.Port)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("Server error: %s\n", err)
	}
}
