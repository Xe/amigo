package registry

import (
	"github.com/Xe/amigo/internal/core"
	"time"
)

type Card struct {
	Wish          core.Wish
	Owner         string
	Mine, Hearted bool
	Hearts        int64
	Comments      []Reply
	State         string `json:",omitempty"`
	PurchaseID    string `json:",omitempty"`
	Alert         string `json:",omitempty"`
}

type Reply struct {
	ID, Author, Body string
	Mine             bool
	CreatedAt        time.Time
}

const pageSize = 10

func (s Service) List(event, mode, member string, page int) ([]Card, bool, error) {
	if page < 1 || page > 1000000 {
		return nil, false, ErrInvalid
	}
	if err := authorize(s.DB, event, s.Viewer, false); err != nil {
		return nil, false, err
	}
	q := s.DB.Where("wishes.event_id = ?", event)
	if mode != "purchases" {
		q = q.Where("wishes.withdrawn_at IS NULL AND wishes.owner_id IN (?)", members(s.DB, event).Select("profiles.id"))
	}
	switch mode {
	case "feed":
		q = q.Where("wishes.wishlist_only = ?", false)
	case "wishlist":
		if member == "" {
			member = s.Viewer
		}
		if err := authorize(s.DB, event, member, false); err != nil {
			return nil, false, err
		}
		q = q.Where("wishes.owner_id = ?", member)
	case "purchases":
		q = q.Joins("JOIN purchases ON purchases.wish_id = wishes.id").Where("purchases.buyer_id = ? AND wishes.owner_id <> ?", s.Viewer, s.Viewer)
	default:
		return nil, false, ErrInvalid
	}
	var wishes []core.Wish
	if err := q.Order("wishes.created_at DESC, wishes.id DESC").Limit(pageSize + 1).Offset((page - 1) * pageSize).Find(&wishes).Error; err != nil {
		return nil, false, err
	}
	more := len(wishes) > pageSize
	if more {
		wishes = wishes[:pageSize]
	}
	cards := make([]Card, 0, len(wishes))
	for _, w := range wishes {
		card, err := s.project(w)
		if err != nil {
			return nil, false, err
		}
		if mode != "purchases" || card.State == "bought" {
			cards = append(cards, card)
		}
	}
	return cards, more, nil
}

func (s Service) Get(id string) (Card, error) {
	var w core.Wish
	if err := s.DB.Where("id = ? AND withdrawn_at IS NULL", id).Take(&w).Error; err != nil {
		return Card{}, guarded(err)
	}
	for _, profile := range []string{s.Viewer, w.OwnerID} {
		if err := authorize(s.DB, w.EventID, profile, false); err != nil {
			return Card{}, err
		}
	}
	return s.project(w)
}

// project never looks up purchases for the person who requested the gift.
func (s Service) project(w core.Wish) (Card, error) {
	c := Card{Wish: w, Mine: s.Viewer == w.OwnerID}
	if err := s.DB.Model(&core.Profile{}).Where("id = ?", w.OwnerID).Pluck("name", &c.Owner).Error; err != nil {
		return Card{}, err
	}
	if !w.WishlistOnly && w.WithdrawnAt == nil {
		if err := s.social(&c); err != nil {
			return Card{}, err
		}
	}
	if c.Mine {
		return c, nil
	}
	var p core.Purchase
	result := s.DB.Where("wish_id = ?", w.ID).Limit(1).Find(&p)
	if result.Error != nil {
		return Card{}, result.Error
	}
	switch {
	case result.RowsAffected == 0:
		c.State = "available"
	case p.BuyerID == s.Viewer:
		c.State = "bought"
		c.PurchaseID = p.ID
		var job core.Outbox
		if err := s.DB.Where("purchase_id = ? AND buyer_id = ? AND sent_at IS NOT NULL", p.ID, s.Viewer).Order("created_at DESC").Limit(1).Find(&job).Error; err != nil {
			return Card{}, err
		}
		c.Alert = job.Kind
	default:
		c.State = "taken"
	}
	return c, nil
}

func (s Service) social(c *Card) error {
	var post core.Post
	if err := s.DB.Where("wish_id = ?", c.Wish.ID).Take(&post).Error; err != nil {
		return err
	}
	var hearts struct{ Total, Own int64 }
	if err := s.DB.Model(&core.Heart{}).Select("COUNT(*) AS total, COUNT(CASE WHEN profile_id = ? THEN 1 END) AS own", s.Viewer).Where("post_id = ?", post.ID).Scan(&hearts).Error; err != nil {
		return err
	}
	c.Hearts = hearts.Total
	c.Hearted = hearts.Own > 0
	return s.DB.Model(&core.Comment{}).Select("comments.id, profiles.name AS author, comments.body, comments.profile_id = ? AS mine, comments.created_at", s.Viewer).Joins("JOIN profiles ON profiles.id = comments.profile_id").Where("comments.post_id = ?", post.ID).Order("comments.created_at, comments.id").Scan(&c.Comments).Error
}
