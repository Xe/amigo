package registry

import (
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Xe/amigo/internal/core"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Service is scoped to the authenticated profile for one request.
type Service struct {
	OutboxWake chan<- struct{}
	DB         *gorm.DB
	Viewer     string
}

func guarded(err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrDenied
	}
	return err
}

// members restricts the event roster to current, confirmed participants.
func members(db *gorm.DB, event string) *gorm.DB {
	return db.Model(&core.Profile{}).
		Joins("JOIN participants p ON p.profile_id = profiles.id").
		Joins("JOIN events e ON e.id = p.event_id").
		Joins("JOIN group_members m ON m.group_id = e.group_id AND m.profile_id = profiles.id").
		Where("p.event_id = ? AND p.rsvp = ? AND m.status = ?", event, "accepted", "active")
}

func authorize(db *gorm.DB, event, viewer string, write bool) error {
	q := members(db, event).Where("profiles.id = ?", viewer)
	if write {
		q = q.Where("e.status = ?", "open").Clauses(clause.Locking{Strength: "SHARE"})
	} else {
		q = q.Where("e.status IN ?", []string{"open", "archived"})
	}
	return guarded(q.Take(&core.Profile{}).Error)
}

func (s Service) Members(event string) ([]core.Profile, error) {
	if err := authorize(s.DB, event, s.Viewer, false); err != nil {
		return nil, err
	}
	var profiles []core.Profile
	err := members(s.DB, event).Select("profiles.id", "profiles.name").Order("profiles.name, profiles.id").Find(&profiles).Error
	return profiles, err
}

// mutate serializes operations on a single wish. Only undo permits withdrawn items.
func (s Service) mutate(id string, undo bool, fn func(*gorm.DB, *core.Wish) error) error {
	return s.DB.Transaction(func(tx *gorm.DB) error {
		var w core.Wish
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", id).Take(&w).Error; err != nil {
			return guarded(err)
		}
		if !undo && w.WithdrawnAt != nil {
			return ErrDenied
		}
		if err := authorize(tx, w.EventID, s.Viewer, true); err != nil {
			return err
		}
		return fn(tx, &w)
	})
}

func (s Service) Save(event, id string, in Input) (string, error) {
	if len(Validate(in)) != 0 {
		return "", ErrInvalid
	}
	price, _ := ParsePrice(in.Price)
	save := func(tx *gorm.DB, w *core.Wish) error {
		if w.EventID != event || w.OwnerID != s.Viewer {
			return ErrDenied
		}
		w.Title = strings.TrimSpace(in.Title)
		w.URL = strings.TrimSpace(in.URL)
		w.PriceCents = price
		w.Notes = in.Notes
		w.WishlistOnly = in.WishlistOnly
		if id == "" {
			if err := tx.Create(w).Error; err != nil {
				return err
			}
		} else {
			if err := tx.Select("Title", "URL", "PriceCents", "Notes", "WishlistOnly", "UpdatedAt").Updates(w).Error; err != nil {
				return err
			}
			if err := notify(tx, w, "edited"); err != nil {
				return err
			}
		}
		if !w.WishlistOnly {
			post := core.Post{ID: core.ID(), EventID: event, WishID: w.ID, CreatedAt: w.CreatedAt}
			return tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&post).Error
		}
		return nil
	}
	if id != "" {
		return id, s.afterEdit(s.mutate(id, false, save))
	}
	w := core.Wish{ID: core.ID(), EventID: event, OwnerID: s.Viewer, Currency: "CAD"}
	err := s.DB.Transaction(func(tx *gorm.DB) error {
		if err := authorize(tx, event, s.Viewer, true); err != nil {
			return err
		}
		return save(tx, &w)
	})
	return w.ID, err
}

// Signal only after commit, irrespective of whether a buyer exists.
func (s Service) afterEdit(err error) error {
	if err == nil {
		select {
		case s.OutboxWake <- struct{}{}:
		default:
		}
	}
	return err
}

func (s Service) Withdraw(id string) error {
	return s.afterEdit(s.mutate(id, false, func(tx *gorm.DB, w *core.Wish) error {
		if w.OwnerID != s.Viewer {
			return ErrDenied
		}
		if err := tx.Model(w).Update("withdrawn_at", time.Now().UTC()).Error; err != nil {
			return err
		}
		return notify(tx, w, "withdrawn")
	}))
}

func (s Service) Purchase(id string) error {
	return s.mutate(id, false, func(tx *gorm.DB, w *core.Wish) error {
		if w.OwnerID == s.Viewer {
			return ErrDenied
		}
		if err := authorize(tx, w.EventID, w.OwnerID, true); err != nil {
			return err
		}
		p := core.Purchase{ID: core.ID(), WishID: id, EventID: w.EventID, OwnerID: w.OwnerID, BuyerID: s.Viewer}
		inserted := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "wish_id"}}, DoNothing: true}).Create(&p)
		if inserted.Error != nil || inserted.RowsAffected == 1 {
			return inserted.Error
		}
		var n int64
		if err := tx.Model(&core.Purchase{}).Where("wish_id = ? AND buyer_id = ?", id, s.Viewer).Count(&n).Error; err != nil {
			return err
		}
		if n == 0 {
			return ErrTaken
		}
		return nil
	})
}

func (s Service) Undo(id, purchaseID string) error {
	return s.mutate(id, true, func(tx *gorm.DB, w *core.Wish) error {
		if w.OwnerID == s.Viewer {
			return ErrDenied
		}
		result := tx.Where("wish_id = ? AND buyer_id = ? AND id = ?", id, s.Viewer, purchaseID).Delete(&core.Purchase{})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return ErrDenied
		}
		return nil
	})
}

func (s Service) onPost(id string, fn func(*gorm.DB, string) error) error {
	return s.mutate(id, false, func(tx *gorm.DB, w *core.Wish) error {
		if w.WishlistOnly {
			return ErrDenied
		}
		if err := authorize(tx, w.EventID, w.OwnerID, true); err != nil {
			return err
		}
		var post core.Post
		if err := tx.Where("wish_id = ?", id).Take(&post).Error; err != nil {
			return guarded(err)
		}
		return fn(tx, post.ID)
	})
}

func (s Service) Heart(id string, set bool) error {
	return s.onPost(id, func(tx *gorm.DB, post string) error {
		h := core.Heart{PostID: post, ProfileID: s.Viewer}
		if set {
			return tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&h).Error
		}
		return tx.Delete(&h).Error
	})
}

func (s Service) Comment(id, body string) error {
	body = strings.TrimSpace(body)
	if body == "" || utf8.RuneCountInString(body) > 2000 || !safeText(body) {
		return ErrInvalid
	}
	return s.onPost(id, func(tx *gorm.DB, post string) error {
		return tx.Create(&core.Comment{ID: core.ID(), PostID: post, ProfileID: s.Viewer, Body: body}).Error
	})
}

func (s Service) DeleteComment(id, comment string) error {
	return s.onPost(id, func(tx *gorm.DB, post string) error {
		res := tx.Where("id = ? AND post_id = ? AND profile_id = ?", comment, post, s.Viewer).Delete(&core.Comment{})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return ErrDenied
		}
		return nil
	})
}
