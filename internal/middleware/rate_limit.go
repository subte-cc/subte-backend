package middleware

import (
	"math"
	"net/http"
	"strconv"
	"sync"
	"time"

	"subte.cc/internal/config"

	"github.com/gin-gonic/gin"
	"golang.org/x/time/rate"
)

type ipLimiter struct {
	limiter  *rate.Limiter
	lastSeen time.Time
}

type limiterStore struct {
	mu         sync.RWMutex
	limiters   map[string]*ipLimiter
	rps        rate.Limit
	burst      int
	retryAfter string
}

func newLimiterStore(rps float64, burst int) *limiterStore {
	secs := int(math.Ceil(1 / rps))
	s := &limiterStore{
		limiters:   make(map[string]*ipLimiter),
		rps:        rate.Limit(rps),
		burst:      burst,
		retryAfter: strconv.Itoa(secs),
	}
	go s.cleanupLoop()
	return s
}

func (s *limiterStore) get(ip string) *rate.Limiter {
	s.mu.RLock()
	entry, ok := s.limiters[ip]
	if ok {
		entry.lastSeen = time.Now()
		lim := entry.limiter
		s.mu.RUnlock()
		return lim
	}
	s.mu.RUnlock()

	s.mu.Lock()
	defer s.mu.Unlock()
	if entry, ok = s.limiters[ip]; ok {
		entry.lastSeen = time.Now()
		return entry.limiter
	}
	entry = &ipLimiter{limiter: rate.NewLimiter(s.rps, s.burst), lastSeen: time.Now()}
	s.limiters[ip] = entry
	return entry.limiter
}

func (s *limiterStore) cleanupLoop() {
	ticker := time.NewTicker(2 * time.Minute)
	defer ticker.Stop()
	for range ticker.C {
		cutoff := time.Now().Add(-3 * time.Minute)
		s.mu.Lock()
		for ip, entry := range s.limiters {
			if entry.lastSeen.Before(cutoff) {
				delete(s.limiters, ip)
			}
		}
		s.mu.Unlock()
	}
}

func newHandler(store *limiterStore) gin.HandlerFunc {
	return func(c *gin.Context) {
		var key string
		userID, exists := c.Get("user_id")
		if exists {
			if uid, ok := userID.(string); ok {
				key = "u:" + uid
			}
		}

		if key == "" {
			key = "ip:" + c.ClientIP()
		}

		limiter := store.get(key)
		if !limiter.Allow() {
			c.Header("Retry-After", store.retryAfter)
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{
				"error": "Too many requests. Please slow down and try again later.",
			})
			return
		}
		c.Next()
	}
}

// newAccountHandler creates a rate limiter that ONLY works with authenticated users
func newAccountHandler(store *limiterStore) gin.HandlerFunc {
	return func(c *gin.Context) {
		userID, exists := c.Get("user_id")
		if !exists {
			// This should not happen if RequireApiKeyMiddleware is used first
			c.String(http.StatusUnauthorized, "KO")
			return
		}

		uid, ok := userID.(string)
		if !ok {
			c.String(http.StatusInternalServerError, "KO")
			return
		}

		key := "u:" + uid
		limiter := store.get(key)
		if !limiter.Allow() {
			c.Header("Retry-After", store.retryAfter)
			c.String(http.StatusTooManyRequests, "KO")
			return
		}
		c.Next()
	}
}

var (
	globalStore  *limiterStore
	authStore    *limiterStore
	apiStore     *limiterStore
	accountStore *limiterStore
	mu           sync.Mutex
)

func getStore(cfg *config.Config, storeType string) *limiterStore {
	mu.Lock()
	defer mu.Unlock()

	var rps float64
	var burst int
	var store **limiterStore

	switch storeType {
	case "global":
		rps = cfg.RateLimitGlobalRPS
		burst = cfg.RateLimitGlobalBurst
		store = &globalStore
	case "auth":
		rps = cfg.RateLimitAuthRPS
		burst = cfg.RateLimitAuthBurst
		store = &authStore
	case "api":
		rps = cfg.RateLimitAPIRPS
		burst = cfg.RateLimitAPIBurst
		store = &apiStore
	case "account":
		rps = cfg.RateLimitAPIRPS
		burst = cfg.RateLimitAPIBurst
		store = &accountStore
	}

	if *store == nil {
		*store = newLimiterStore(rps, burst)
	}
	return *store
}

func GlobalRateLimiter(cfg *config.Config) gin.HandlerFunc {
	return newHandler(getStore(cfg, "global"))
}

func AuthRateLimiter(cfg *config.Config) gin.HandlerFunc {
	return newHandler(getStore(cfg, "auth"))
}

func APIRateLimiter(cfg *config.Config) gin.HandlerFunc {
	return newHandler(getStore(cfg, "api"))
}

func AccountRateLimiter(cfg *config.Config) gin.HandlerFunc {
	return newAccountHandler(getStore(cfg, "account"))
}
