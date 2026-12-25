package registry

import (
	"github.com/Xe/amigo/internal/core"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"time"
)

// Seed installs the two development requests once, preserving subsequent edits.
func Seed(db *gorm.DB) error {
	now := time.Now().UTC()
	mug, book := int64(3500), int64(2200)
	return db.Transaction(func(tx *gorm.DB) error {
		for _, wish := range []core.Wish{
			{ID: "book", EventID: "christmas", OwnerID: "lucas", Title: "Dom Casmurro \u00b7 Machado de Assis", Notes: "I would love a copy in Portuguese.", PriceCents: &book, Currency: "CAD", CreatedAt: now.Add(-4 * time.Hour)},
			{ID: "mug", EventID: "christmas", OwnerID: "marina", Title: "Handmade ceramic mug", Notes: "I would love a big ceramic mug for my morning coffee. Bonus points if it is handmade and green!", PriceCents: &mug, Currency: "CAD", CreatedAt: now.Add(-2 * time.Hour)},
		} {
			res := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&wish)
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected == 0 {
				continue
			}
			if err := tx.Create(&core.Post{ID: core.ID(), EventID: wish.EventID, WishID: wish.ID, CreatedAt: wish.CreatedAt}).Error; err != nil {
				return err
			}
		}
		return nil
	})
}
