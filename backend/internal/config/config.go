package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/MRashedHossain/pocket/internal/mail"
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

	// AdminEmails are promoted to admin on every start (see db.EnsureAdmins).
	// Removing an address does not demote the account.
	AdminEmails []string
	// AdminRatePerMin limits each admin's calls to /api/v1/admin (0 disables).
	AdminRatePerMin int
	// ActiveDays: a user seen within this many days counts as active.
	ActiveDays int
	// PublicURL (e.g. https://pocket.example.com) makes admin password-reset
	// links absolute. Empty: the API returns a path and the web app adds its
	// own origin.
	PublicURL string

	// AdminNotifyPerMin / AdminNotifyPerDay cap the messages each admin
	// sends to users (0 disables that limit).
	AdminNotifyPerMin int
	AdminNotifyPerDay int

	// Web Push: off unless both VAPID keys are set (`make vapid`).
	// VAPIDSubject is a mailto: address or an https URL the push services
	// can contact.
	VAPIDPublicKey  string
	VAPIDPrivateKey string
	VAPIDSubject    string

	// SMTPURL, e.g. smtp://user:pass@smtp.example.com:587?from=Pocket%20%3Cno-reply%40example.com%3E,
	// lets admins email reset links. Empty: copy-the-link only.
	SMTPURL string
	// Mailer is built from SMTPURL by main (nil: no email). Tests set a fake.
	Mailer mail.Mailer

	// The daily notification job (IOU reminders, clean-up) runs at
	// NotifyDailyAt ("HH:MM") in AppTimezone. NotifyDailyAt "off" disables it.
	NotifyDailyAt string
	AppTimezone   string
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
		AdminEmails:              splitList(os.Getenv("ADMIN_EMAILS")),
		AdminRatePerMin:          getInt("ADMIN_RATE_PER_MIN", 120),
		ActiveDays:               getInt("ACTIVE_DAYS", 30),
		PublicURL:                strings.TrimRight(os.Getenv("PUBLIC_URL"), "/"),
		AdminNotifyPerMin:        getInt("ADMIN_NOTIFY_PER_MIN", 30),
		AdminNotifyPerDay:        getInt("ADMIN_NOTIFY_PER_DAY", 300),
		VAPIDPublicKey:           strings.TrimSpace(os.Getenv("VAPID_PUBLIC_KEY")),
		VAPIDPrivateKey:          strings.TrimSpace(os.Getenv("VAPID_PRIVATE_KEY")),
		VAPIDSubject:             strings.TrimSpace(os.Getenv("VAPID_SUBJECT")),
		SMTPURL:                  strings.TrimSpace(os.Getenv("SMTP_URL")),
		NotifyDailyAt:            getEnv("NOTIFY_DAILY_AT", "09:00"),
		AppTimezone:              getEnv("APP_TIMEZONE", "Asia/Dhaka"),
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
	if c.NotifyDailyAt != "" && c.NotifyDailyAt != "off" {
		if _, err := time.Parse("15:04", c.NotifyDailyAt); err != nil {
			return fmt.Errorf("NOTIFY_DAILY_AT: %q is not a time like 09:00 (or \"off\")", c.NotifyDailyAt)
		}
	}
	if c.AppTimezone != "" {
		if _, err := time.LoadLocation(c.AppTimezone); err != nil {
			return fmt.Errorf("APP_TIMEZONE: %q is not a known time zone, e.g. Asia/Dhaka", c.AppTimezone)
		}
	}
	if (c.VAPIDPublicKey == "") != (c.VAPIDPrivateKey == "") {
		return errors.New("VAPID_PUBLIC_KEY and VAPID_PRIVATE_KEY must be set together (generate them with: make vapid)")
	}
	if c.PushEnabled() && !strings.HasPrefix(c.VAPIDSubject, "mailto:") && !strings.HasPrefix(c.VAPIDSubject, "https://") {
		return fmt.Errorf("VAPID_SUBJECT: %q must be a mailto: address or an https:// URL", c.VAPIDSubject)
	}
	if c.SMTPURL != "" {
		if _, err := mail.Parse(c.SMTPURL); err != nil {
			return fmt.Errorf("%w (e.g. smtp://user:pass@host:587?from=no-reply%%40example.com, smtps:// for implicit TLS)", err)
		}
		if c.PublicURL == "" {
			return errors.New("PUBLIC_URL is required with SMTP_URL: emailed reset links must be absolute")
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

// PushEnabled reports whether Web Push is configured.
func (c *Config) PushEnabled() bool { return c.VAPIDPublicKey != "" && c.VAPIDPrivateKey != "" }
