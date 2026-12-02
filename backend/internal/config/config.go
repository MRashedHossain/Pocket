package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

// MinSecretKeyLen is the shortest SECRET_KEY accepted in release mode. JWTs are
// signed with HS256, so the key should carry at least 256 bits.
const MinSecretKeyLen = 32

// knownDefaultSecrets are placeholder keys shipped in config defaults, compose
// files and .env.example. Anyone can read them, so they must never sign real
// tokens.
var knownDefaultSecrets = []string{"change-this", "secret", "changeme"}

type Config struct {
	DatabaseURL              string
	SecretKey                string
	AccessTokenExpireMinutes int
	Port                     string
	BcryptCost               int
	CacheTTL                 time.Duration
	StaticDir                string
	// Release is true when GIN_MODE=release, i.e. a real deployment.
	Release bool

	// Rate limits, in requests per minute (0 disables). Auth endpoints are
	// limited per client IP and, for login, per email address too.
	AuthRatePerIP    int
	LoginRatePerUser int
	// TrustedProxies are the reverse proxies whose X-Forwarded-For is
	// believed when working out the client IP for rate limiting.
	TrustedProxies []string
	// CORSOrigins may call the API from another origin, e.g.
	// https://app.example.com. Empty (the default) means same-origin only.
	CORSOrigins []string
}

func Load() *Config {
	// One day. GET /auth/me re-issues a token, so an app opened daily stays
	// signed in while a stolen token is only good for a day.
	expMins, _ := strconv.Atoi(getEnv("ACCESS_TOKEN_EXPIRE_MINUTES", "1440"))
	// bcrypt cost: 10 is the library default (~60ms). Tunable so a slow host can
	// dial it back toward the minimum (4) without a rebuild.
	cost, _ := strconv.Atoi(getEnv("BCRYPT_COST", "10"))
	if cost < 4 || cost > 31 {
		cost = 10
	}
	// In-memory GET response cache TTL. 0 disables caching entirely.
	cacheSecs, _ := strconv.Atoi(getEnv("CACHE_TTL_SECONDS", "30"))
	if cacheSecs < 0 {
		cacheSecs = 0
	}
	return &Config{
		DatabaseURL:              getEnv("DATABASE_URL", "postgres://pocket:pocket@localhost:5432/pocket?sslmode=disable"),
		SecretKey:                getEnv("SECRET_KEY", "change-this-in-production"),
		AccessTokenExpireMinutes: expMins,
		Port:                     getEnv("PORT", "8000"),
		BcryptCost:               cost,
		CacheTTL:                 time.Duration(cacheSecs) * time.Second,
		StaticDir:                getEnv("STATIC_DIR", "./web"),
		Release:                  os.Getenv("GIN_MODE") == "release",
		AuthRatePerIP:            getInt("AUTH_RATE_PER_IP", 20),
		LoginRatePerUser:         getInt("LOGIN_RATE_PER_EMAIL", 5),
		TrustedProxies:           splitList(getEnv("TRUSTED_PROXIES", "127.0.0.1,::1")),
		CORSOrigins:              splitList(os.Getenv("CORS_ORIGINS")),
	}
}

func getInt(key string, def int) int {
	if v, err := strconv.Atoi(os.Getenv(key)); err == nil {
		return v
	}
	return def
}

func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// Validate rejects configuration that is unsafe to run in production. Outside
// release mode the weak development defaults are allowed so local setup stays
// zero-config.
func (c *Config) Validate() error {
	for _, o := range c.CORSOrigins {
		u, err := url.Parse(o)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || strings.TrimRight(u.Path, "/") != "" {
			return fmt.Errorf("CORS_ORIGINS: %q is not an origin like https://app.example.com (no wildcards or paths)", o)
		}
	}
	if !c.Release {
		return nil
	}
	if len(c.SecretKey) < MinSecretKeyLen {
		return errors.New("SECRET_KEY must be at least 32 bytes in release mode (generate one with: openssl rand -hex 32)")
	}
	lower := strings.ToLower(c.SecretKey)
	for _, d := range knownDefaultSecrets {
		if strings.HasPrefix(lower, d) {
			return errors.New("SECRET_KEY is a published placeholder; set a random value (openssl rand -hex 32)")
		}
	}
	return nil
}

func getEnv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
