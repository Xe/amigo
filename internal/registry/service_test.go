package registry

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/Xe/amigo/internal/core"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func setup(t *testing.T, driver, dsn string) (Service, Service, Service, string, string) {
	t.Helper()
	db, err := core.Open(driver, dsn)
	must(t, err)
	pool, err := db.DB()
	must(t, err)
	t.Cleanup(func() { pool.Close() })
	must(t, core.Migrate(db))
	g, e := core.ID(), core.ID()
	must(t, db.Create(&core.Group{ID: g}).Error)
	must(t, db.Create(&core.Event{ID: e, GroupID: g, Date: "2026-12-24", Status: "open"}).Error)
	makeService := func(name string) Service {
		id := core.ID()
		must(t, db.Create(&core.User{ID: id}).Error)
		must(t, db.Create(&core.Profile{ID: id, UserID: id, Name: name}).Error)
		must(t, db.Create(&core.GroupMember{GroupID: g, ProfileID: id, Status: "active", Role: "owner"}).Error)
		must(t, db.Create(&core.Participant{EventID: e, ProfileID: id, RSVP: "accepted"}).Error)
		return Service{DB: db, Viewer: id}
	}
	owner := makeService("Marina")
	id, err := owner.Save(e, "", Input{Title: " Mug ", Price: "35,00"})
	must(t, err)
	return owner, makeService("Xe"), makeService("Lucas"), e, id
}
func fixture(t *testing.T) (Service, Service, Service, string, string) {
	t.Helper()
	return setup(t, "sqlite", filepath.Join(t.TempDir(), "test.db"))
}

func TestSurprise(t *testing.T) {
	owner, buyer, other, e, id := fixture(t)
	get := func(s Service) Card { t.Helper(); c, err := s.Get(id); must(t, err); return c }
	must(t, buyer.Heart(id, true))
	must(t, buyer.Heart(id, true))
	must(t, buyer.Comment(id, "Green?"))
	before := get(owner)
	if before.Hearts != 1 || len(before.Comments) != 1 || before.Owner != "Marina" {
		t.Fatal(before)
	}
	if err := other.DeleteComment(id, before.Comments[0].ID); !errors.Is(err, ErrDenied) {
		t.Fatal(err)
	}
	must(t, buyer.Purchase(id))
	must(t, buyer.Purchase(id))
	if !reflect.DeepEqual(before, get(owner)) {
		t.Fatal("owner projection changed")
	}
	p := get(buyer)
	if p.State != "bought" || p.PurchaseID == "" || get(other).State != "taken" || get(other).PurchaseID != "" {
		t.Fatal("wrong audience")
	}
	if err := owner.Purchase(id); !errors.Is(err, ErrDenied) {
		t.Fatal(err)
	}
	if err := other.Undo(id, p.PurchaseID); !errors.Is(err, ErrDenied) {
		t.Fatal(err)
	}
	must(t, buyer.Undo(id, p.PurchaseID))
	must(t, buyer.Purchase(id))
	if err := buyer.Undo(id, p.PurchaseID); !errors.Is(err, ErrDenied) {
		t.Fatal("stale undo")
	}
	_, err := owner.Save(e, id, Input{Title: "Blue mug"})
	must(t, err)
	must(t, deliver(owner.DB, time.Now().UTC()))
	if get(buyer).Alert != "edited" || get(owner).Alert != "" || get(other).Alert != "" {
		t.Fatal("wrong alert", get(buyer), get(owner), get(other))
	}
	must(t, owner.Withdraw(id))
	must(t, deliver(owner.DB, time.Now().UTC()))
	if _, err := other.Get(id); !errors.Is(err, ErrDenied) {
		t.Fatal(err)
	}
	cards, _, err := buyer.List(e, "purchases", "", 1)
	must(t, err)
	if len(cards) != 1 || cards[0].Alert != "withdrawn" {
		t.Fatal(cards)
	}
}

func TestScope(t *testing.T) {
	owner, buyer, other, e, id := fixture(t)
	_, err := owner.Save(e, "", Input{Title: "Secret", WishlistOnly: true})
	must(t, err)
	for mode, n := range map[string]int{"feed": 1, "wishlist": 2} {
		cards, _, err := buyer.List(e, mode, owner.Viewer, 1)
		must(t, err)
		if len(cards) != n {
			t.Fatal(mode, cards)
		}
	}
	must(t, buyer.Purchase(id))
	must(t, owner.DB.Model(&core.GroupMember{}).Where("profile_id = ?", buyer.Viewer).Update("status", "removed").Error)
	if _, err := buyer.Get(id); !errors.Is(err, ErrDenied) {
		t.Fatal(err)
	}
	if err := other.Purchase(id); !errors.Is(err, ErrTaken) {
		t.Fatal(err)
	}
	must(t, owner.DB.Model(&core.Event{}).Where("id = ?", e).Update("status", "archived").Error)
	if err := owner.Withdraw(id); !errors.Is(err, ErrDenied) {
		t.Fatal(err)
	}
}

func TestPostgresRace(t *testing.T) {
	dsn := os.Getenv("TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("set TEST_POSTGRES_DSN to a disposable PostgreSQL database")
	}
	_, a, b, _, id := setup(t, "postgres", dsn)
	start := make(chan struct{})
	results := make(chan error, 2)
	for _, s := range []Service{a, b} {
		go func() { <-start; results <- s.Purchase(id) }()
	}
	close(start)
	x, y := <-results, <-results
	if x != nil {
		x, y = y, x
	}
	if x != nil || !errors.Is(y, ErrTaken) {
		t.Fatalf("got %v and %v", x, y)
	}
}

func TestOutboxWake(t *testing.T) {
	owner, buyer, _, event, id := fixture(t)
	wake := make(chan struct{}, 1)
	owner.OutboxWake = wake
	expectWake := func() {
		t.Helper()
		select {
		case <-wake:
		default:
			t.Fatal("missing wake after commit")
		}
		delay, err := drain(owner.DB)
		must(t, err)
		if delay != 0 {
			t.Fatalf("idle worker scheduled another query in %v", delay)
		}
	}
	_, err := owner.Save(event, id, Input{Title: "Before"})
	must(t, err)
	expectWake()
	must(t, buyer.Purchase(id))
	_, err = owner.Save(event, id, Input{Title: "After"})
	must(t, err)
	expectWake()
	card, err := buyer.Get(id)
	must(t, err)
	if card.Alert != "edited" {
		t.Fatal("missing edit alert")
	}
	must(t, owner.Withdraw(id))
	expectWake()
}
