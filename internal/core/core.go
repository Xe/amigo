package core

import (
	"github.com/a-h/templ"
	"gorm.io/gorm"
	"net/http"
	"time"
	"uuid"
)

type User struct{ ID, Locale, Theme, Zone, LastGroupID string }
type Profile struct{ ID, UserID, Name string }
type Group struct{ ID, Name string }
type GroupMember struct {
	Group   *Group
	Profile *Profile

	GroupID, ProfileID string `gorm:"primaryKey"`
	Role, Status       string
}
type Event struct {
	Group *Group

	ID, GroupID, Name, Description, Zone, Delivery, Status string
	Date                                                   string `gorm:"type:date"`
	Deadline                                               string
	MinCents                                               *int64
}
type Participant struct {
	Event   *Event
	Profile *Profile

	EventID, ProfileID string `gorm:"primaryKey"`
	RSVP               string
}
type Wish struct {
	Participant *Participant `gorm:"foreignKey:EventID,OwnerID;references:EventID,ProfileID"`

	ID, EventID, OwnerID, Title, URL, Notes, Currency string
	PriceCents                                        *int64
	WishlistOnly                                      bool
	CreatedAt, UpdatedAt                              time.Time
	WithdrawnAt                                       *time.Time
}
type Post struct {
	Wish *Wish

	ID, EventID string
	WishID      string `gorm:"uniqueIndex"`
	CreatedAt   time.Time
}
type Heart struct {
	Post    *Post
	Profile *Profile

	PostID, ProfileID string `gorm:"primaryKey"`
}
type Comment struct {
	Post    *Post
	Profile *Profile

	ID, PostID, ProfileID, Body string
	CreatedAt                   time.Time
}
type Purchase struct {
	Wish  *Wish
	Buyer *Participant `gorm:"foreignKey:EventID,BuyerID;references:EventID,ProfileID"`

	ID               string
	WishID           string `gorm:"uniqueIndex"`
	EventID, BuyerID string
	OwnerID          string `gorm:"check:buyer_id <> owner_id"`
	CreatedAt        time.Time
}
type App struct {
	OutboxWake   chan struct{}
	DB           *gorm.DB
	Mux          *http.ServeMux
	Page         func(http.ResponseWriter, *http.Request, string, templ.Component)
	Authenticate func(*http.Request) (User, Profile)
}

func ID() string { return uuid.NewV7().String() }

type Outbox struct {
	ID, BuyerID, PurchaseID, Kind string
	CreatedAt                     time.Time
	SentAt                        *time.Time
	Attempts                      int
	NextAt                        time.Time
}
