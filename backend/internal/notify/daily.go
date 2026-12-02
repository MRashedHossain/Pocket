package notify

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/MRashedHossain/pocket/internal/models"
	"gorm.io/gorm"
)

// dailyLockKey keeps the daily job to one server at a time.
const dailyLockKey = "pocket:notify-daily"

// iouInsert raises one IOU notification per open debt matching the WHERE
// fragment, worded for lent or borrowed money. The remaining amount comes from
// the payments; blocked users and users who turned IOU alerts off are
// skipped; the dedupe key makes the statement safe to re-run.
const iouInsert = `
INSERT INTO notifications (id, user_id, kind, title, body, link, source, dedupe_key, created_at)
SELECT gen_random_uuid()::text, d.user_id, @kind,
       left(@titlePrefix || d.person, 120),
       left(CASE WHEN d.kind = 'lent'
                 THEN d.person || @lentMid || m.amt || @tail
                 ELSE @borrowedHead || d.person || ' ' || m.amt || @tail END, 1000),
       '/debts', 'system',
       @kind || ':' || d.id || ':' || to_char(d.due, 'YYYY-MM-DD'),
       now()
  FROM debts d
  JOIN users u ON u.id = d.user_id AND u.blocked_at IS NULL
  LEFT JOIN user_settings s ON s.user_id = d.user_id
  LEFT JOIN LATERAL (SELECT COALESCE(SUM(p.amount), 0) AS paid FROM payments p WHERE p.debt_id = d.id) p ON true
  CROSS JOIN LATERAL (SELECT COALESCE(NULLIF(s.currency_symbol, ''), '৳')
                             || to_char(d.amount - p.paid, 'FM999,999,999,999,990') AS amt) m
 WHERE d.settled = false AND d.due IS NOT NULL AND d.amount - p.paid > 0
   AND COALESCE(s.notify_iou, true)
   AND %s
ON CONFLICT DO NOTHING
RETURNING id, user_id, kind, title, body, link, source, created_at`

// Daily raises IOU reminders for `today` (a date in the app's time zone) and
// deletes old notifications:
//   - iou_due: open IOUs due tomorrow, once per IOU and due date;
//   - iou_overdue: open IOUs past their due date, once per IOU and due date;
//   - read notifications older than 90 days, and any older than a year, go.
//
// It is idempotent, and a transaction-scoped advisory lock means only one
// server runs it at a time. It returns how many notifications it created.
func Daily(ctx context.Context, db *gorm.DB, today time.Time) (int64, error) {
	day := today.Format("2006-01-02")
	var made []models.Notification
	err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var got bool
		if err := tx.Raw(`SELECT pg_try_advisory_xact_lock(hashtext(?))`, dailyLockKey).Scan(&got).Error; err != nil {
			return err
		}
		if !got {
			slog.Info("notify: daily job already running elsewhere")
			return nil
		}
		var due, overdue []models.Notification
		if err := tx.Raw(fmt.Sprintf(iouInsert, `d.due = CAST(@day AS date) + 1`),
			map[string]any{"kind": "iou_due", "titlePrefix": "IOU due tomorrow: ",
				"lentMid": " owes you ", "borrowedHead": "You owe ", "tail": ", due tomorrow.", "day": day}).
			Scan(&due).Error; err != nil {
			return fmt.Errorf("iou due: %w", err)
		}
		if err := tx.Raw(fmt.Sprintf(iouInsert, `d.due < CAST(@day AS date)`),
			map[string]any{"kind": "iou_overdue", "titlePrefix": "IOU overdue: ",
				"lentMid": " still owes you ", "borrowedHead": "You still owe ", "tail": ". It is past its due date.", "day": day}).
			Scan(&overdue).Error; err != nil {
			return fmt.Errorf("iou overdue: %w", err)
		}
		made = append(due, overdue...)
		return tx.Exec(`DELETE FROM notifications
			WHERE (read_at IS NOT NULL AND created_at < ?::timestamptz - INTERVAL '90 days')
			   OR created_at < ?::timestamptz - INTERVAL '1 year'`, today, today).Error
	})
	if err != nil {
		return 0, err
	}
	// Push (if any) only after commit: a rolled-back reminder never reaches a device.
	Stats.Created.Add(int64(len(made)))
	for _, n := range made {
		Deliver(ctx, n)
	}
	return int64(len(made)), nil
}

// NextRun is the next time at hh:mm in loc strictly after now.
func NextRun(now time.Time, hhmm string, loc *time.Location) (time.Time, error) {
	t, err := time.Parse("15:04", hhmm)
	if err != nil {
		return time.Time{}, err
	}
	n := now.In(loc)
	next := time.Date(n.Year(), n.Month(), n.Day(), t.Hour(), t.Minute(), 0, 0, loc)
	if !next.After(n) {
		next = next.AddDate(0, 0, 1)
	}
	return next, nil
}

// StartDaily runs Daily once now (a restart after the scheduled time still
// sends today's reminders; the dedupe keys stop repeats), then every day at
// hhmm in loc, until ctx ends. The returned channel closes when it stops.
func StartDaily(ctx context.Context, db *gorm.DB, hhmm string, loc *time.Location) <-chan struct{} {
	done := make(chan struct{})
	run := func() {
		n, err := Daily(ctx, db, time.Now().In(loc))
		if err != nil && ctx.Err() == nil {
			slog.Error("notify: daily job failed", "err", err)
			return
		}
		slog.Info("notify: daily job done", "created", n)
	}
	go func() {
		defer close(done)
		run()
		for {
			next, err := NextRun(time.Now(), hhmm, loc)
			if err != nil {
				slog.Error("notify: bad NOTIFY_DAILY_AT", "value", hhmm, "err", err)
				return
			}
			timer := time.NewTimer(time.Until(next))
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
				run()
			}
		}
	}()
	return done
}
