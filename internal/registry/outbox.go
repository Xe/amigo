package registry

import (
	"context"
	"github.com/Xe/amigo/internal/core"
	"gorm.io/gorm"
	"log/slog"
	"time"
)

// Enqueue without coupling the owner's response to buyer identity or delivery.
func notify(tx *gorm.DB, w *core.Wish, kind string) error {
	now := time.Now().UTC()
	return tx.Exec("INSERT INTO outboxes (id,buyer_id,purchase_id,kind,created_at,next_at,attempts) SELECT ?,buyer_id,id,?,?,?,0 FROM purchases WHERE wish_id = ? AND buyer_id <> ?", core.ID(), kind, now, now, w.ID, w.OwnerID).Error
}

// Run drains persisted work on startup, after edits and when retries fall due.
// A single application replica owns this queue.
func Run(ctx context.Context, db *gorm.DB, wake <-chan struct{}) {
	db = db.WithContext(ctx)
	for ctx.Err() == nil {
		delay, err := drain(db)
		if err != nil && ctx.Err() == nil {
			slog.Warn("buyer alert delivery failed")
			delay = time.Minute
		}
		var retry <-chan time.Time
		if delay > 0 {
			retry = time.After(delay)
		}
		select {
		case <-ctx.Done():
			return
		case <-wake:
		case <-retry:
		}
	}
}

func drain(db *gorm.DB) (time.Duration, error) {
	for {
		if err := deliver(db, time.Now().UTC()); err != nil {
			return 0, err
		}
		var next []core.Outbox
		if err := db.Select("next_at").Where("sent_at IS NULL").Order("next_at").Limit(1).Find(&next).Error; err != nil {
			return 0, err
		}
		if len(next) == 0 {
			return 0, nil
		}
		if delay := time.Until(next[0].NextAt); delay > 0 {
			return delay, nil
		}
	}
}

func deliver(db *gorm.DB, now time.Time) error {
	var pending []core.Outbox
	if err := db.Where("sent_at IS NULL AND next_at <= ?", now).Order("next_at").Limit(50).Find(&pending).Error; err != nil {
		return err
	}
	for _, job := range pending {
		// Drop obsolete jobs after undo or access revocation.
		var n int64
		err := db.Model(&core.Purchase{}).Joins("JOIN events e ON e.id = purchases.event_id").
			Joins("JOIN participants p ON p.event_id = e.id AND p.profile_id = purchases.buyer_id").
			Joins("JOIN group_members m ON m.group_id = e.group_id AND m.profile_id = p.profile_id").
			Where("purchases.id = ? AND purchases.buyer_id = ? AND purchases.owner_id <> purchases.buyer_id AND p.rsvp = ? AND m.status = ? AND e.status IN ?", job.PurchaseID, job.BuyerID, "accepted", "active", []string{"open", "archived"}).Count(&n).Error
		q := db.Model(&job).Where("sent_at IS NULL")
		switch {
		case err != nil:
			if retry := q.Updates(map[string]any{"attempts": job.Attempts + 1, "next_at": now.Add(time.Second << min(job.Attempts, 10))}).Error; retry != nil {
				return retry
			}
			return err
		case n == 0:
			if err := q.Delete(&job).Error; err != nil {
				return err
			}
		default:
			if err := q.Update("sent_at", now).Error; err != nil {
				return err
			}
		}
	}
	return nil
}
