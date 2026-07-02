package handlers

import (
	"net"
	"net/http"
	"strings"

	"subte.cc/internal/repository"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
)

func UpdateIPEndpoint(pool *pgxpool.Pool) gin.HandlerFunc {
	return func(c *gin.Context) {
		val, exists := c.Get("user_id")
		if !exists {
			c.String(http.StatusUnauthorized, "KO")
			return
		}
		userID := val.(string)

		domainsStr := c.Query("domains")
		if domainsStr == "" {
			c.String(http.StatusBadRequest, "KO")
			return
		}

		ipParam := c.Query("ip")
		var targetIP string
		if ipParam == "" || ipParam == "clear" {
			targetIP = c.ClientIP()
		} else {
			targetIP = ipParam
		}

		if net.ParseIP(targetIP) == nil {
			c.String(http.StatusBadRequest, "KO")
			return
		}

		subdomains := strings.Split(domainsStr, ",")
		if len(subdomains) > 5 {
			c.String(http.StatusBadRequest, "KO")
			return
		}

		for i := range subdomains {
			subdomains[i] = strings.ToLower(strings.TrimSpace(subdomains[i]))
		}

		err := repository.UpdateDomainsIP(pool, subdomains, userID, targetIP)
		if err != nil {
			c.String(http.StatusInternalServerError, "KO")
			return
		}

		c.String(http.StatusOK, "OK")
	}
}
