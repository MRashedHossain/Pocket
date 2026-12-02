package middleware

import (
	"bytes"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/MRashedHossain/pocket/internal/models"
	"github.com/gin-gonic/gin"
)

// Limiter is an in-memory token bucket per key: each key may make `burst`
// requests at once and regains one every `every`. Idle keys are dropped so the
// map stays small. It is per process, which is fine for a single instance.
type Limiter struct {
	mu      sync.Mutex
	burst   float64
	every   time.Duration
	buckets map[string]*bucket
	now     func() time.Time
	sweep   time.Time
}

type bucket struct {
	tokens float64
	last   time.Time
}

// NewLimiter allows `perMinute` requests per minute per key, with bursts of
// the same size. perMinute <= 0 disables limiting.
func NewLimiter(perMinute int) *Limiter {
	if perMinute <= 0 {
		return nil
	}
	return &Limiter{
		burst:   float64(perMinute),
		every:   time.Minute / time.Duration(perMinute),
		buckets: map[string]*bucket{},
		now:     time.Now,
	}
}

// Allow takes a token for key. When none is left it returns false and how
// long until the next one.
func (l *Limiter) Allow(key string) (bool, time.Duration) {
	if l == nil {
		return true, 0
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if now.Sub(l.sweep) > 10*time.Minute {
		for k, b := range l.buckets {
			if now.Sub(b.last) > time.Duration(l.burst)*l.every {
				delete(l.buckets, k)
			}
		}
		l.sweep = now
	}
	b, ok := l.buckets[key]
	if !ok {
		b = &bucket{tokens: l.burst, last: now}
		l.buckets[key] = b
	}
	b.tokens = math.Min(l.burst, b.tokens+float64(now.Sub(b.last))/float64(l.every))
	b.last = now
	if b.tokens >= 1 {
		b.tokens--
		return true, 0
	}
	return false, time.Duration((1 - b.tokens) * float64(l.every))
}

func tooMany(c *gin.Context, wait time.Duration) {
	secs := int(math.Ceil(wait.Seconds()))
	if secs < 1 {
		secs = 1
	}
	c.Header("Retry-After", strconv.Itoa(secs))
	c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{"error": gin.H{
		"code": "rate_limited", "message": "Too many attempts. Please wait a moment and try again.",
	}})
}

// RateLimitByUser limits requests per signed-in user. It must run after Auth.
func RateLimitByUser(l *Limiter) gin.HandlerFunc {
	return func(c *gin.Context) {
		key := "user:" + c.ClientIP()
		if u, ok := c.Get("user"); ok {
			if user, ok := u.(*models.User); ok {
				key = "user:" + user.ID
			}
		}
		if ok, wait := l.Allow(key); !ok {
			tooMany(c, wait)
			return
		}
		c.Next()
	}
}

// RateLimitByIP limits requests per client IP.
func RateLimitByIP(l *Limiter) gin.HandlerFunc {
	return func(c *gin.Context) {
		if ok, wait := l.Allow("ip:" + c.ClientIP()); !ok {
			tooMany(c, wait)
			return
		}
		c.Next()
	}
}

// RateLimitByEmail limits requests per email address found in the JSON body
// (case-insensitive), so one account can't be brute-forced from many IPs.
// The body is restored for the handler.
func RateLimitByEmail(l *Limiter) gin.HandlerFunc {
	return func(c *gin.Context) {
		if l == nil {
			c.Next()
			return
		}
		raw, err := io.ReadAll(io.LimitReader(c.Request.Body, 1<<16))
		if err != nil {
			c.Next()
			return
		}
		c.Request.Body = io.NopCloser(bytes.NewReader(raw))
		var body struct {
			Email string `json:"email"`
		}
		if json.Unmarshal(raw, &body) == nil && body.Email != "" {
			key := "email:" + strings.ToLower(strings.TrimSpace(body.Email))
			if ok, wait := l.Allow(key); !ok {
				tooMany(c, wait)
				return
			}
		}
		c.Next()
	}
}
