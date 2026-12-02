package handlers

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/MRashedHossain/pocket/internal/middleware"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// Healthz reports whether the server can reach its database: 200
// {"status":"ok"}, or 503 when the ping fails or takes over two seconds.
// Deploys and uptime checks poll it, so it needs no token.
func Healthz(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()
		sqlDB, err := db.DB()
		if err == nil {
			err = sqlDB.PingContext(ctx)
		}
		if err != nil {
			slog.ErrorContext(c.Request.Context(), "healthz: database unreachable", "err", err,
				"request_id", c.GetString(middleware.RequestIDKey))
			c.JSON(http.StatusServiceUnavailable, gin.H{"status": "unavailable"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	}
}
