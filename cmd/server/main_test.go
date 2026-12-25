package main

import (
	"github.com/Xe/amigo/internal/core"
	"gorm.io/gorm"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

type browser struct {
	t      *testing.T
	client *http.Client
	base   string
}

func (b browser) visit(path string, data url.Values) string {
	b.t.Helper()
	u, _ := url.Parse(b.base)
	var res *http.Response
	var err error
	if data == nil {
		res, err = b.client.Get(b.base + path)
	} else {
		for _, c := range b.client.Jar.Cookies(u) {
			if c.Name == "csrf" {
				data.Set("csrf", c.Value)
			}
		}
		res, err = b.client.PostForm(b.base+path, data)
	}
	if err != nil {
		b.t.Fatal(err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil || res.StatusCode != 200 || res.Header.Get("Cache-Control") != "private, no-store" {
		b.t.Fatalf("%s returned %d %v", path, res.StatusCode, err)
	}
	return string(body)
}
func family(t *testing.T, seed bool) (*gorm.DB, func(string) browser) {
	db, e := core.Open("sqlite", filepath.Join(t.TempDir(), "demo.db"))
	if e != nil {
		t.Fatal(e)
	}
	pool, _ := db.DB()
	t.Cleanup(func() { pool.Close() })
	a, e := setup(db, seed)
	if e != nil {
		t.Fatal(e)
	}
	server := httptest.NewServer(a.Handler())
	t.Cleanup(server.Close)
	login := func(number string) browser {
		jar, _ := cookiejar.New(nil)
		b := browser{t, &http.Client{Jar: jar}, server.URL}
		b.visit("/auth/start", nil)
		verify := b.visit("/auth/start", url.Values{"country": {"+1"}, "phone": {"613555010" + number}})
		match := regexp.MustCompile(`<code>([0-9]{6})</code>`).FindStringSubmatch(verify)
		if match == nil {
			t.Fatal("missing local OTP")
		}
		b.visit("/auth/verify", url.Values{"code": {match[1]}})
		return b
	}
	return db, login
}
func TestFamily(t *testing.T) {
	db, login := family(t, true)
	xe, marina, lucas := login("1"), login("2"), login("3")
	const feed = "/groups/silva/events/christmas"
	before := map[string]string{}
	for _, path := range []string{feed, "/wishlist?event=christmas", "/wishes/mug"} {
		before[path] = marina.visit(path, nil)
		if !strings.Contains(before[path], "Handmade ceramic mug") || strings.Contains(before[path], "/mug/purchase") {
			t.Fatal("invalid requester view", path)
		}
	}
	buy := func(b browser) { b.visit("/wishes/mug/purchase", url.Values{"event": {"christmas"}}) }
	export := func() string { return marina.visit("/account", url.Values{"action": {"export"}}) }
	original := export()
	buy(xe)
	buy(xe)
	if export() != original {
		t.Fatal("purchase leaked through export")
	}
	for path, want := range before {
		if marina.visit(path, nil) != want {
			t.Fatal("purchase changed recipient HTML", path)
		}
	}
	other := lucas.visit(feed, nil)
	if !strings.Contains(other, "Already purchased") || strings.Contains(other, "/mug/undo") {
		t.Fatal("invalid shopper view")
	}
	mine := xe.visit(feed, nil)
	if !strings.Contains(mine, "You bought this") {
		t.Fatal("buyer cannot see purchase")
	}
	var purchase core.Purchase
	if err := db.First(&purchase, "wish_id = ?", "mug").Error; err != nil {
		t.Fatal(err)
	}
	xe.visit("/wishes/mug/undo", url.Values{"purchase_id": {purchase.ID}, "event": {"christmas"}})
	buy(lucas)
	if !strings.Contains(lucas.visit(feed, nil), "You bought this") {
		t.Fatal("repurchase failed")
	}
}

func TestFamilyInvitations(t *testing.T) {
	db, login := family(t, false)
	owner, guest := login("1"), login("2")
	owner.visit("/groups", url.Values{"name": {"Winter"}})
	var g core.Group
	if e := db.First(&g).Error; e != nil {
		t.Fatal(e)
	}
	group := "/groups/" + g.ID
	invite := owner.visit(group, url.Values{"action": {"invite"}})
	token := regexp.MustCompile(`/join/([a-zA-Z0-9]+)`).FindStringSubmatch(invite)
	if token == nil {
		t.Fatal("no invitation")
	}
	guest.visit("/join/"+token[1], nil)
	guest.visit("/join", url.Values{"token": {token[1]}})
	owner.visit(group, url.Values{"action": {"event"}, "name": {"Holiday"}, "delivery": {"in-person"}, "date": {"2026-12-24"}, "zone": {"America/Toronto"}, "budget": {"50"}})
	var event core.Event
	if err := db.First(&event).Error; err != nil {
		t.Fatal(err)
	}
	owner.visit(group, url.Values{"action": {"open"}, "event": {event.ID}})
	for _, b := range []browser{owner, guest} {
		b.visit("/events/"+event.ID+"/rsvp", url.Values{"rsvp": {"accepted"}})
	}
	feed := group + "/events/" + event.ID
	owner.visit("/events/"+event.ID+"/wishes", url.Values{"title": {"Caneca"}, "price": {"35,50"}, "notes": {"<script>"}})
	var wish core.Wish
	if err := db.First(&wish).Error; err != nil || wish.PriceCents == nil || *wish.PriceCents != 3550 {
		t.Fatal("invalid wish", err)
	}
	before := owner.visit(feed, nil)
	guest.visit("/wishes/"+wish.ID+"/purchase", url.Values{"event": {event.ID}})
	if strings.Contains(before, "<script>") || !strings.Contains(before, "Caneca") || owner.visit(feed, nil) != before {
		t.Fatal("unsafe organizer view")
	}
	var m core.GroupMember
	if err := db.First(&m, "role = ?", "member").Error; err != nil {
		t.Fatal(err)
	}
	owner.visit(group, url.Values{"action": {"remove"}, "profile": {m.ProfileID}})
	res, err := guest.client.Get(guest.base + feed)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != 403 {
		t.Fatal("removed member status", res.StatusCode)
	}
}
