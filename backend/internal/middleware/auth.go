package middleware

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/MRashedHossain/pocket/internal/cache"
	"github.com/MRashedHossain/pocket/internal/models"
	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// TokenClaims is everything an access token carries: who (sub), which token
// (jti) and which session generation (ver). Name and email are not in the
// token; Auth reads them from the database, so a rename shows up at once and
// a deleted account stops working.
//
// ver must equal users.token_version. Logout and a password change bump the
// column, which ends every token issued before, on every server and across
// restarts. Tokens issued before ver existed decode as ver 0, the column's
// starting value, so a deploy doesn't sign anyone out.
type TokenClaims struct {
	Ver int `json:"ver"`
	jwt.RegisteredClaims
}

// IssueToken signs an access token for u, valid for ttl.
func IssueToken(u *models.User, secret string, ttl time.Duration) (string, error) {
	now := time.Now()
	claims := TokenClaims{
		Ver: u.TokenVersion,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   u.ID,
			ID:        uuid.NewString(),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
		},
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(secret))
}

// authUserKey sits in the user's cache namespace, so any write by the user
// (cache.BustUser) also drops it.
func authUserKey(userID string) string { return userID + ":auth:user" }

// ForgetUser drops the cached user row, so the next request re-reads it. Call
// it after changing token_version, name or email.
func ForgetUser(userID string) { cache.Invalidate(authUserKey(userID)) }

func unauthorized(c *gin.Context, msg string) {
	c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": gin.H{"code": "unauthorized", "message": msg}})
}

// Auth requires a valid bearer token whose user still exists and whose ver
// matches the user's token_version. The user row is cached for userTTL (0
// disables) to keep the check off the database on most requests; a version
// bump made by this server is seen immediately (ForgetUser), one made by
// another instance within userTTL.
func Auth(secret string, db *gorm.DB, userTTL time.Duration) gin.HandlerFunc {
	return func(c *gin.Context) {
		header := c.GetHeader("Authorization")
		if !strings.HasPrefix(header, "Bearer ") {
			unauthorized(c, "Missing bearer token")
			return
		}
		var claims TokenClaims
		_, err := jwt.ParseWithClaims(strings.TrimPrefix(header, "Bearer "), &claims,
			func(*jwt.Token) (any, error) { return []byte(secret), nil },
			jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
			jwt.WithExpirationRequired(),
		)
		if err != nil || claims.Subject == "" {
			unauthorized(c, "Invalid token")
			return
		}

		user, err := loadUser(db, claims.Subject, userTTL)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			unauthorized(c, "This account no longer exists")
			return
		}
		if err != nil {
			slog.ErrorContext(c.Request.Context(), "auth: load user", "err", err, "request_id", c.GetString(RequestIDKey))
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": gin.H{"code": "server_error", "message": "Something went wrong on our side. Please try again."}})
			return
		}
		if claims.Ver != user.TokenVersion {
			unauthorized(c, "Your session has ended. Please sign in again.")
			return
		}
		c.Set("user", user)
		c.Next()
	}
}

func loadUser(db *gorm.DB, id string, ttl time.Duration) (*models.User, error) {
	if ttl > 0 {
		if v, ok := cache.Get(authUserKey(id)); ok {
			u := v.(models.User)
			return &u, nil
		}
	}
	var u models.User
	if err := db.Select("id", "name", "email", "token_version", "created_at").Where("id = ?", id).First(&u).Error; err != nil {
		return nil, err
	}
	if ttl > 0 {
		cache.Set(authUserKey(id), u, ttl)
	}
	return &u, nil
}
