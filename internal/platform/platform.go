package platform

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"github.com/Xe/amigo/internal/core"
	"github.com/a-h/templ"
	"github.com/wader/gormstore/v2"
	"gorm.io/gorm"
	"html/template"
	"io"
	"net/http"
	"time"
)

type Identity struct {
	Phone  string `gorm:"primaryKey"`
	UserID string `gorm:"uniqueIndex"`
}

type SessionRef struct {
	Digest    string `gorm:"primaryKey"`
	UserID    string `gorm:"index"`
	ExpiresAt time.Time
}

type Invitation struct {
	ID, GroupID       string
	Digest            string `gorm:"uniqueIndex"`
	ExpiresAt         time.Time
	Reusable, Revoked bool
}

type session struct {
	ID, Data                        string
	CreatedAt, UpdatedAt, ExpiresAt time.Time
}

func Migrate(db *gorm.DB) error {
	return db.AutoMigrate(&Identity{}, &Invitation{}, &SessionRef{}, &session{})
}

func Seed(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		var count int64
		if err := tx.Model(&core.Group{}).Where("id = ?", "silva").Count(&count).Error; err != nil || count > 0 {
			return err
		}
		g := core.Group{ID: "silva", Name: "Família Silva"}
		e := core.Event{ID: "christmas", GroupID: g.ID, Name: "Christmas 2026", Zone: "America/Toronto", Date: "2026-12-24", Delivery: "in-person", Status: "open"}
		if err := tx.Create(&g).Error; err != nil {
			return err
		}
		if err := tx.Create(&e).Error; err != nil {
			return err
		}
		for i, id := range []string{"xe", "marina", "lucas", "ana", "pedro", "bia"} {
			u := core.User{ID: core.ID(), LastGroupID: g.ID, Zone: e.Zone, Theme: "system"}
			p := core.Profile{ID: id, Name: []string{"Xe", "Marina Costa", "Lucas Silva", "Ana Silva", "Pedro Costa", "Bia Silva"}[i], UserID: u.ID}
			role := "member"
			if i == 0 {
				role = "owner"
			}
			for _, v := range []any{&u, &p, &Identity{Phone: fmt.Sprintf("+1613555010%d", i+1), UserID: u.ID}, &core.GroupMember{GroupID: g.ID, ProfileID: id, Role: role, Status: "active"}, &core.Participant{EventID: e.ID, ProfileID: id, RSVP: "accepted"}} {
				if err := tx.Create(v).Error; err != nil {
					return err
				}
			}
		}
		return nil
	})
}

type server struct {
	*core.App
	key   []byte
	otp   OTPProvider
	inbox *developmentInbox
}

func Register(a *core.App) {
	d := newInbox()
	s := &server{App: a, key: []byte(rand.Text() + rand.Text()), otp: d, inbox: d}
	s.register()
}

func (s *server) register() {
	a := s.App
	a.Authenticate = s.authenticate
	for pattern, h := range map[string]http.HandlerFunc{
		"GET /{$}": s.home, "GET /auth/start": s.start, "POST /auth/start": s.start,
		"GET /auth/verify": s.verify, "POST /auth/verify": s.verify, "POST /logout": s.logout,
		"GET /account": s.account, "POST /account": s.account, "POST /preferences": s.preferences,
		"GET /groups": s.groups, "POST /groups": s.groups, "GET /groups/{group}": s.group,
		"POST /groups/{group}": s.manage, "GET /join/{token}": s.join, "POST /join": s.join,
		"POST /events/{event}/rsvp": s.rsvp,
	} {
		a.Mux.HandleFunc(pattern, h)
	}
}

func digest(value string) string {
	b := sha256.Sum256([]byte(value))
	return hex.EncodeToString(b[:])
}

func redirect(w http.ResponseWriter, r *http.Request, path string) {
	http.Redirect(w, r, path, http.StatusSeeOther)
}
func deny(w http.ResponseWriter, r *http.Request) {
	http.Error(w, core.T(r, "error.forbidden"), http.StatusForbidden)
}

var unavailable = errors.New("unavailable")

type data map[string]any

func (s *server) page(w http.ResponseWriter, r *http.Request, title, body string, d data) {
	t := template.Must(template.New("page").Funcs(template.FuncMap{"t": func(id string) string { return core.T(r, id) }, "csrf": func() string { return core.CSRF(r) }}).Parse(`{{define "csrf"}}<input type="hidden" name="csrf" value="{{csrf}}">{{end}}<section class="box"><h1>{{.Title}}</h1>` + body + `</section>`))
	if d == nil {
		d = data{}
	}
	d["Title"] = title
	s.Page(w, r, title, templ.ComponentFunc(func(_ context.Context, w io.Writer) error { return t.Execute(w, d) }))
}

// gormstore mutates MaxAge on load. Keep codecs local to each request.
func (s *server) store() *gormstore.Store {
	encryption := sha256.Sum256(append([]byte("amigo/session/encryption/"), s.key...))
	st := gormstore.NewOptions(s.DB, gormstore.Options{SkipCreateTable: true}, s.key, encryption[:])
	st.SessionOpts.Secure = s.inbox == nil
	st.SessionOpts.HttpOnly = true
	st.SessionOpts.SameSite = http.SameSiteLaxMode
	st.MaxAge(90 * 86400)
	return st
}
