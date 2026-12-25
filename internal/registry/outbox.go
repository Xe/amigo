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

// Run delivers buyer-only in-app alerts. Language is resolved at render time.
func Run(ctx context.Context, db *gorm.DB) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			if err := deliver(db.WithContext(ctx), now.UTC()); err != nil && ctx.Err() == nil {
				slog.Warn("buyer alert delivery failed")
			}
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
