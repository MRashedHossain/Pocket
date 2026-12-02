package middleware

import (
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"regexp"
	"time"

	"github.com/MRashedHossain/pocket/internal/models"
	"github.com/gin-gonic/gin"
)

// RequestIDKey is the gin context key holding the request's ID.
const RequestIDKey = "request_id"

// RequestIDHeader carries the ID in and out. An incoming value from a proxy
// is kept when it looks sane, so one ID follows a request through the stack.
const RequestIDHeader = "X-Request-ID"

var validRequestID = regexp.MustCompile(`^[A-Za-z0-9._-]{8,64}$`)

func newRequestID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// RequestID tags every request with an ID (context + response header) and
// writes one structured access-log line per request when it finishes.
func RequestID(log *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.GetHeader(RequestIDHeader)
		if !validRequestID.MatchString(id) {
			id = newRequestID()
		}
		c.Set(RequestIDKey, id)
		c.Header(RequestIDHeader, id)

		start := time.Now()
		c.Next()

		status := c.Writer.Status()
		level := slog.LevelInfo
		switch {
		case status >= 500:
			level = slog.LevelError
		case status >= 400:
			level = slog.LevelWarn
		}
		attrs := []any{
			"request_id", id,
			"method", c.Request.Method,
			"path", c.Request.URL.Path,
			"status", status,
			"duration_ms", time.Since(start).Milliseconds(),
			"bytes", c.Writer.Size(),
			"ip", c.ClientIP(),
		}
		if uid := userID(c); uid != "" {
			attrs = append(attrs, "user_id", uid)
		}
		log.Log(c.Request.Context(), level, "request", attrs...)
	}
}

func userID(c *gin.Context) string {
	if u, ok := c.Get("user"); ok {
		if user, ok := u.(*models.User); ok {
			return user.ID
		}
	}
	return ""
}
