package notify

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/MRashedHossain/pocket/internal/models"
	"gorm.io/gorm"
)

// Background jobs started by requests (announcements) run under one
// context that main cancels on shutdown, and main waits for them. A job cut
// short is resumed on the next start (ResumeAnnouncements).
var jobs = struct {
	mu  sync.Mutex
	ctx context.Context
	wg  sync.WaitGroup
}{ctx: context.Background()}

// SetJobsContext sets the context request-started jobs run under.
func SetJobsContext(ctx context.Context) {
	jobs.mu.Lock()
	jobs.ctx = ctx
	jobs.mu.Unlock()
}

// Go runs f in the background under the jobs context.
func Go(f func(ctx context.Context)) {
	jobs.mu.Lock()
	ctx := jobs.ctx
	jobs.wg.Add(1)
	jobs.mu.Unlock()
	go func() {
		defer jobs.wg.Done()
		f(ctx)
	}()
}

// WaitJobs blocks until every job started with Go has returned.
func WaitJobs() { jobs.wg.Wait() }

// Announcement batches: users per INSERT, and the pause between batches that
// keeps the push queue (and the push services) from being flooded.
var (
	AnnounceBatch = 500
	AnnouncePause = 2 * time.Second
)

// ActiveUsersSQL selects the users an announcement goes to: not blocked and
// seen since the cut-off (decision D1).
const activeUsersWhere = `blocked_at IS NULL AND last_seen_at >= ?`

// RunAnnouncement sends announcement id to every user active at its
// creation, in batches, recording progress in announcements.sent. It is safe
// to run again after a crash or shutdown: the dedupe key announce:<id> keeps
// each user to one copy.
func RunAnnouncement(ctx context.Context, db *gorm.DB, id string, activeDays int) {
	var a models.Announcement
	if err := db.WithContext(ctx).Take(&a, "id = ?", id).Error; err != nil {
		Log(ctx, "announcement load", err, "announcement_id", id)
		return
	}
	if a.Status == "done" || a.Status == "failed" {
		return
	}
	cutoff := a.CreatedAt.AddDate(0, 0, -activeDays)
	fail := func(err error) {
		slog.Error("notify: announcement failed", "err", err, "announcement_id", id)
		db.Model(&a).Updates(map[string]any{"status": "failed", "finished_at": time.Now()})
	}
	if err := db.WithContext(ctx).Model(&a).Update("status", "sending").Error; err != nil {
		fail(err)
		return
	}
	after := ""
	sent := 0
	for {
		var ids []string
		if err := db.WithContext(ctx).Raw(`SELECT id FROM users WHERE `+activeUsersWhere+` AND id > ? ORDER BY id LIMIT ?`,
			cutoff, after, AnnounceBatch).Scan(&ids).Error; err != nil {
			if ctx.Err() == nil {
				fail(err)
			}
			return
		}
		if len(ids) == 0 {
			break
		}
		var made []models.Notification
		err := db.WithContext(ctx).Raw(`
			INSERT INTO notifications (id, user_id, kind, title, body, link, source, sender_id, dedupe_key, created_at)
			SELECT gen_random_uuid()::text, u, 'admin', @title, @body, @link, 'admin', @sender, 'announce:' || @id, now()
			  FROM unnest(CAST(@ids AS text[])) AS u
			ON CONFLICT DO NOTHING
			RETURNING id, user_id, kind, title, body, link, source, sender_id, created_at`,
			map[string]any{"title": a.Title, "body": a.Body, "link": a.Link, "sender": a.AdminID, "id": a.ID, "ids": pgTextArray(ids)}).
			Scan(&made).Error
		if err != nil {
			if ctx.Err() == nil {
				fail(err)
			}
			return
		}
		Stats.Created.Add(int64(len(made)))
		for _, n := range made {
			Deliver(ctx, n)
		}
		sent += len(ids)
		after = ids[len(ids)-1]
		if err := db.WithContext(ctx).Model(&a).Update("sent", gorm.Expr("GREATEST(sent, ?)", sent)).Error; err != nil && ctx.Err() == nil {
			fail(err)
			return
		}
		if len(ids) < AnnounceBatch {
			break
		}
		select {
		case <-ctx.Done():
			return // resumed on the next start
		case <-time.After(AnnouncePause):
		}
	}
	db.Model(&a).Updates(map[string]any{"status": "done", "sent": gorm.Expr("GREATEST(sent, total)"), "finished_at": time.Now()})
	slog.Info("notify: announcement sent", "announcement_id", id, "users", sent)
}

// CountActiveUsers is the size of an announcement made now.
func CountActiveUsers(db *gorm.DB, activeDays int) (int64, error) {
	var n int64
	err := db.Model(&models.User{}).Where(activeUsersWhere, time.Now().AddDate(0, 0, -activeDays)).Count(&n).Error
	return n, err
}

// ResumeAnnouncements restarts announcements left queued or sending by a
// shutdown. Call it once at start-up, after SetJobsContext.
func ResumeAnnouncements(db *gorm.DB, activeDays int) {
	var ids []string
	if err := db.Model(&models.Announcement{}).Where("status IN ('queued', 'sending')").Pluck("id", &ids).Error; err != nil {
		Log(context.Background(), "resume announcements", err)
		return
	}
	for _, id := range ids {
		Go(func(ctx context.Context) { RunAnnouncement(ctx, db, id, activeDays) })
	}
}

// pgTextArray renders ids as a Postgres text[] literal. ids are UUIDs (no
// quotes or commas), but each is quoted anyway.
func pgTextArray(ids []string) string {
	b := []byte{'{'}
	for i, id := range ids {
		if i > 0 {
			b = append(b, ',')
		}
		b = append(b, '"')
		for _, r := range []byte(id) {
			if r == '"' || r == '\\' {
				b = append(b, '\\')
			}
			b = append(b, r)
		}
		b = append(b, '"')
	}
	return string(append(b, '}'))
}
