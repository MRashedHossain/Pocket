// Package notify creates in-app notifications: the system's own (budget and
// IOU alerts) and, later, messages from admins. Every notification is a row
// in the notifications table; the web app polls for them. A Deliverer can be
// plugged in to push them further (e.g. Web Push); by default nothing is.
package notify

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/MRashedHossain/pocket/internal/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	MaxTitle = 120
	MaxBody  = 1000
)

// Message is a notification to create.
type Message struct {
	UserID    string
	Kind      string
	Title     string
	Body      string
	Link      string // optional app path, e.g. /budgets
	Source    string // models.SourceSystem (default) or models.SourceAdmin
	SenderID  string // the admin, for admin messages
	DedupeKey string // optional: at most one notification per user and key
}

// Deliverer sends a stored notification somewhere else as well (Web Push).
// It must not block: it is called inline, after the row is committed.
type Deliverer interface {
	Deliver(ctx context.Context, n models.Notification)
}

type noDeliverer struct{}

func (noDeliverer) Deliver(context.Context, models.Notification) {}

var (
	delivererMu sync.RWMutex
	deliverer   Deliverer = noDeliverer{}
)

// SetDeliverer installs d (nil restores the no-op) and returns the one it
// replaced. Call it at start-up; tests use it to swap in a fake.
func SetDeliverer(d Deliverer) Deliverer {
	if d == nil {
		d = noDeliverer{}
	}
	delivererMu.Lock()
	defer delivererMu.Unlock()
	old := deliverer
	deliverer = d
	return old
}

// Deliver hands a stored notification to the installed Deliverer.
func Deliver(ctx context.Context, n models.Notification) {
	delivererMu.RLock()
	d := deliverer
	delivererMu.RUnlock()
	d.Deliver(ctx, n)
}

// ErrInvalid wraps every validation failure from Send.
var ErrInvalid = errors.New("invalid notification")

// ValidLink reports whether link is a path inside the app. "//host" and
// anything with a scheme are refused, so a notification can't send the user
// to another site.
func ValidLink(link string) bool {
	return link == "" || (strings.HasPrefix(link, "/") && !strings.HasPrefix(link, "//") &&
		!strings.ContainsAny(link, "\\\r\n\t ") && utf8.RuneCountInString(link) <= 200)
}

func clean(m Message) (Message, error) {
	m.Title = strings.TrimSpace(m.Title)
	m.Body = strings.TrimSpace(m.Body)
	m.Link = strings.TrimSpace(m.Link)
	if m.Source == "" {
		m.Source = models.SourceSystem
	}
	switch {
	case m.UserID == "":
		return m, fmt.Errorf("%w: no recipient", ErrInvalid)
	case m.Title == "" || utf8.RuneCountInString(m.Title) > MaxTitle:
		return m, fmt.Errorf("%w: title must be 1 to %d characters", ErrInvalid, MaxTitle)
	case m.Body == "" || utf8.RuneCountInString(m.Body) > MaxBody:
		return m, fmt.Errorf("%w: body must be 1 to %d characters", ErrInvalid, MaxBody)
	case !ValidLink(m.Link):
		return m, fmt.Errorf("%w: link must be a path inside the app, like /budgets", ErrInvalid)
	}
	return m, nil
}

// Validate reports whether m would be accepted by Store (ErrInvalid if not).
func Validate(m Message) error {
	_, err := clean(m)
	return err
}

func strPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// Store validates and inserts a notification without delivering it, so a
// caller can do it inside its own transaction and call Deliver after commit.
// With a DedupeKey, a second Store for the same user and key does nothing
// and returns created = false.
func Store(ctx context.Context, db *gorm.DB, m Message) (n models.Notification, created bool, err error) {
	m, err = clean(m)
	if err != nil {
		return n, false, err
	}
	n = models.Notification{
		UserID: m.UserID, Kind: m.Kind, Title: m.Title, Body: m.Body, Link: strPtr(m.Link),
		Source: m.Source, SenderID: strPtr(m.SenderID), DedupeKey: strPtr(m.DedupeKey),
	}
	res := db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&n)
	if res.Error != nil {
		return n, false, res.Error
	}
	if res.RowsAffected == 0 {
		return n, false, nil
	}
	Stats.Created.Add(1)
	return n, true, nil
}

// Send stores a notification and hands it to the Deliverer.
func Send(ctx context.Context, db *gorm.DB, m Message) (created bool, err error) {
	n, created, err := Store(ctx, db, m)
	if created {
		Deliver(ctx, n)
	}
	return created, err
}

// Money formats whole units with grouping: Money(8500, "৳") = "৳8,500".
func Money(n int64, symbol string) string {
	neg := n < 0
	if neg {
		n = -n
	}
	s := strconv.FormatInt(n, 10)
	var b strings.Builder
	for i, r := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	if neg {
		return "−" + symbol + b.String()
	}
	return symbol + b.String()
}

var months = [...]string{"January", "February", "March", "April", "May", "June", "July",
	"August", "September", "October", "November", "December"}

// monthLabel turns "2026-12" into "December 2026".
func monthLabel(ym string) string {
	if len(ym) == 7 {
		if m, err := strconv.Atoi(ym[5:]); err == nil && m >= 1 && m <= 12 {
			return months[m-1] + " " + ym[:4]
		}
	}
	return ym
}

// CheckBudget raises budget_near (90 % used) or budget_over for the user's
// budget in category and month, once each per month and category. It does
// nothing without a budget or when the user turned budget alerts off. Call
// it after an expense is saved.
func CheckBudget(ctx context.Context, db *gorm.DB, userID, category, month string) error {
	var row struct {
		Limit  int64
		Spent  int64
		On     bool
		Symbol string
	}
	res := db.WithContext(ctx).Raw(`
		SELECT b."limit" AS limit,
		       (SELECT COALESCE(SUM(e.amount), 0) FROM expenses e
		         WHERE e.user_id = b.user_id AND e.category = b.category
		           AND e.date >= to_date(b.month, 'YYYY-MM')
		           AND e.date < (to_date(b.month, 'YYYY-MM') + INTERVAL '1 month')::date) AS spent,
		       COALESCE(s.notify_budget, true) AS on,
		       COALESCE(NULLIF(s.currency_symbol, ''), '৳') AS symbol
		  FROM budgets b
		  LEFT JOIN user_settings s ON s.user_id = b.user_id
		 WHERE b.user_id = ? AND b.category = ? AND b.month = ?`, userID, category, month).Scan(&row)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 || !row.On || row.Limit <= 0 {
		return nil
	}
	spent, limit := Money(row.Spent, row.Symbol), Money(row.Limit, row.Symbol)
	when := monthLabel(month)
	var m Message
	switch {
	case row.Spent > row.Limit:
		m = Message{Kind: models.KindBudgetOver,
			Title:     category + " budget is over",
			Body:      fmt.Sprintf("You've spent %s of your %s %s budget for %s.", spent, limit, category, when),
			DedupeKey: "budget_over:" + month + ":" + category}
	case row.Spent*10 >= row.Limit*9:
		m = Message{Kind: models.KindBudgetNear,
			Title:     category + " budget is almost used",
			Body:      fmt.Sprintf("You've spent %s of your %s %s budget for %s (%d%%).", spent, limit, category, when, row.Spent*100/row.Limit),
			DedupeKey: "budget_near:" + month + ":" + category}
	default:
		return nil
	}
	m.UserID, m.Link = userID, "/budgets"
	if utf8.RuneCountInString(m.Title) > MaxTitle {
		m.Title = string([]rune(m.Title)[:MaxTitle])
	}
	_, err := Send(ctx, db, m)
	return err
}

// Log reports a failure of a best-effort notification without failing the
// request that triggered it.
func Log(ctx context.Context, what string, err error, attrs ...any) {
	if err != nil {
		slog.WarnContext(ctx, "notify: "+what, append([]any{"err", err}, attrs...)...)
	}
}
