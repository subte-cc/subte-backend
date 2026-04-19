package handlers

import (
	"net"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"subte.cc/internal/models"
	"subte.cc/internal/repository"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
)

var subdomainRegex = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)

var blockedSubdomains = map[string]bool{
	"admin":      true,
	"api":        true,
	"auth":       true,
	"dashboard":  true,
	"ftp":        true,
	"home":       true,
	"imap":       true,
	"login":      true,
	"mail":       true,
	"metrics":    true,
	"ns1":        true,
	"ns2":        true,
	"ns3":        true,
	"ns4":        true,
	"validate":   true,
	"hostmaster": true,
	"staging":    true,
	"testing":    true,
	"dev":        true,
	"docs":       true,
	"powerdns":   true,
	"policy":     true,
	"pop3":       true,
	"contact":    true,
	"abuse":      true,
	"privacy":    true,
	"register":   true,
	"root":       true,
	"smtp":       true,
	"subte":      true,
	"terms":      true,
	"www":        true,
}

type CreateDomainRequest struct {
	Subdomain string `json:"subdomain" binding:"required"`
	IP        string `json:"ip" binding:"required"`
}

type UpdateDomainRequest struct {
	IP string `json:"ip" binding:"required"`
}

func CreateDomainHandler(pool *pgxpool.Pool) gin.HandlerFunc {
	return func(c *gin.Context) {
		userID, exists := c.Get("user_id")
		if !exists {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "user not found in token"})
			return
		}

		user, err := repository.GetUserByID(pool, userID.(string))
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch user data"})
			return
		}
		if user.Status != 1 {
			c.JSON(http.StatusForbidden, gin.H{"error": "Account must be verified to claim domains"})
			return
		}

		var req CreateDomainRequest
		if err := c.BindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request payload"})
			return
		}

		req.Subdomain = strings.ToLower(strings.TrimSpace(req.Subdomain))
		if !subdomainRegex.MatchString(req.Subdomain) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid subdomain format. Use only lowercase letters, numbers, and hyphens."})
			return
		}

		if blockedSubdomains[req.Subdomain] {
			c.JSON(http.StatusBadRequest, gin.H{"error": "This subdomain is reserved and cannot be registered."})
			return
		}

		if ip := net.ParseIP(req.IP); ip == nil || ip.To4() == nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid IP address format. Please enter a valid IPv4 address."})
			return
		}

		existingDomains, err := repository.GetDomainsByUserID(pool, userID.(string))
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to check domain limits"})
			return
		}
		if len(existingDomains) >= 5 {
			c.JSON(http.StatusForbidden, gin.H{"error": "You have reached the maximum limit of 5 domains."})
			return
		}

		domain := &models.Domain{
			UserID:    userID.(string),
			Subdomain: req.Subdomain,
			IP:        req.IP,
		}

		createdDomain, err := repository.CreateDomain(pool, domain)
		if err != nil {
			if strings.Contains(err.Error(), "unique constraint") || strings.Contains(err.Error(), "domains_subdomain_key") {
				c.JSON(http.StatusConflict, gin.H{"error": "Subdomain already taken"})
				return
			}
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create domain"})
			return
		}

		c.JSON(http.StatusCreated, createdDomain)
	}
}

func GetDomainsHandler(pool *pgxpool.Pool) gin.HandlerFunc {
	return func(c *gin.Context) {
		userID, exists := c.Get("user_id")
		if !exists {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "user not found in token"})
			return
		}

		domains, err := repository.GetDomainsByUserID(pool, userID.(string))
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch domains"})
			return
		}

		c.JSON(http.StatusOK, domains)
	}
}

func UpdateDomainHandler(pool *pgxpool.Pool) gin.HandlerFunc {
	return func(c *gin.Context) {
		userID, exists := c.Get("user_id")
		if !exists {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "user not found in token"})
			return
		}

		idParam := c.Param("id")
		domainID, err := strconv.Atoi(idParam)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid domain ID"})
			return
		}

		var req UpdateDomainRequest
		if err := c.BindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request payload"})
			return
		}

		if ip := net.ParseIP(req.IP); ip == nil || ip.To4() == nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid IP address format. Please enter a valid IPv4 address."})
			return
		}

		updatedDomain, err := repository.UpdateDomainIP(pool, domainID, userID.(string), req.IP)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update domain"})
			return
		}

		c.JSON(http.StatusOK, updatedDomain)
	}
}

func DeleteDomainHandler(pool *pgxpool.Pool) gin.HandlerFunc {
	return func(c *gin.Context) {
		userID, exists := c.Get("user_id")
		if !exists {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "user not found in token"})
			return
		}

		idParam := c.Param("id")
		domainID, err := strconv.Atoi(idParam)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid domain ID"})
			return
		}

		err = repository.DeleteDomain(pool, domainID, userID.(string))
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to delete domain"})
			return
		}

		c.JSON(http.StatusOK, gin.H{"message": "Domain deleted successfully"})
	}
}
