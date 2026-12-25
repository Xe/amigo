package platform

import (
	"errors"
	"github.com/Xe/amigo/internal/core"
	"gorm.io/gorm"
	"net"
	"net/http"
	"strings"
	"time"
)

func (s *server) authenticate(r *http.Request) (core.User, core.Profile) {
	var u core.User
	var p core.Profile
	session, err := s.store().Get(r, "amigo")
	if err == nil && !session.IsNew {
		var ref SessionRef
		if s.DB.First(&ref, "digest = ? AND expires_at > ?", digest(session.ID), time.Now()).Error == nil && s.DB.First(&u, "id = ?", ref.UserID).Error == nil && s.DB.First(&p, "user_id = ?", u.ID).Error == nil {
			return u, p
		}
	}
	return core.User{}, core.Profile{}
}

func (s *server) start(w http.ResponseWriter, r *http.Request) {
	if core.Viewer(r).ID != "" {
		redirect(w, r, "/")
		return
	}
	if r.Method == "GET" {
		s.page(w, r, core.T(r, "auth.sign_in"), `
 <form method="post" action="/auth/start">{{template "csrf"}}<input type="hidden" name="join" value="{{.Join}}">
 <label>{{t "auth.country"}}<select name="country"><option value="+1">Canada +1</option><option value="+55">Brasil +55</option></select></label>
 <label>{{t "auth.phone"}}<input type="tel" required autocomplete="tel" name="phone" {{if .Demo}}placeholder="613 555 0101"{{end}}></label>
 <label>{{t "account.display_name"}}<input name="name" maxlength="100" autocomplete="nickname"></label>
 <button class="btn">{{t "auth.send_code"}}</button></form>
 {{if .Demo}}<p>{{t "auth.demo_numbers"}}</p>
 <ul><li>Xe +1 613 555 0101</li><li>Marina +1 613 555 0102</li><li>Lucas +1 613 555 0103</li></ul>{{end}}`, data{"Demo": s.inbox != nil, "Join": r.URL.Query().Get("join")})
		return
	}
	n := normalize(r.FormValue("country"), r.FormValue("phone"))
	sid, ok := s.otp.Start(r.Context(), n, remoteIP(r), core.Locale(r))
	if !ok {
		http.Error(w, core.T(r, "auth.retry"), 400)
		return
	}
	st := s.store()
	st.Cleanup()
	s.DB.Delete(&SessionRef{}, "expires_at <= ?", time.Now())
	auth, _ := st.New(r, "amigo")
	auth.Values = map[any]any{"sid": sid, "phone": n, "name": strings.TrimSpace(r.FormValue("name")), "join": r.FormValue("join")}
	if auth.Save(r, w) != nil {
		deny(w, r)
		return
	}
	redirect(w, r, "/auth/verify")
}

func (s *server) verify(w http.ResponseWriter, r *http.Request) {
	st := s.store()
	auth, _ := st.Get(r, "amigo")
	phone, _ := auth.Values["phone"].(string)
	name, _ := auth.Values["name"].(string)
	join, _ := auth.Values["join"].(string)
	if phone == "" {
		redirect(w, r, "/auth/start")
		return
	}
	if r.Method == "GET" {
		var code string
		if s.inbox != nil && net.ParseIP(remoteIP(r)).IsLoopback() {
			code = s.inbox.read(phone)
		}
		s.page(w, r, core.T(r, "auth.verify"), `
 <form method="post" action="/auth/verify">{{template "csrf"}}
 <label>{{t "auth.code"}}<input required name="code" pattern="[0-9]{6}" autocomplete="one-time-code" inputmode="numeric"></label>
 <button class="btn">{{t "auth.sign_in"}}</button></form>
 {{if .Code}}<details><summary>{{t "auth.inbox"}}</summary><code>{{.Code}}</code></details>{{end}}
 <a href="/auth/start">{{t "auth.resend"}}</a>`, data{"Code": code})
		return
	}
	sid, _ := auth.Values["sid"].(string)
	if !s.otp.Verify(r.Context(), phone, remoteIP(r), sid, r.PostFormValue("code")) {
		deny(w, r)
		return
	}
	var identity Identity
	err := s.DB.Transaction(func(tx *gorm.DB) error {
		err := tx.First(&identity, "phone = ?", phone).Error
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if name == "" {
			name = core.T(r, "group.family_member")
		}
		if len([]rune(name)) > 100 {
			return unavailable
		}
		u := core.User{ID: core.ID(), Locale: core.Locale(r), Theme: core.Theme(r), Zone: "America/Toronto"}
		identity = Identity{Phone: phone, UserID: u.ID}
		if err := tx.Create(&u).Error; err != nil {
			return err
		}
		if err := tx.Create(&identity).Error; err != nil {
			return err
		}
		return tx.Create(&core.Profile{ID: core.ID(), UserID: u.ID, Name: name}).Error
	})
	if err != nil {
		deny(w, r)
		return
	}
	auth.Options.MaxAge = -1
	if auth.Save(r, w) != nil {
		deny(w, r)
		return
	}
	auth, _ = st.New(r, "amigo")
	if auth.Save(r, w) != nil || s.DB.Create(&SessionRef{Digest: digest(auth.ID), UserID: identity.UserID, ExpiresAt: time.Now().Add(90 * 24 * time.Hour)}).Error != nil {
		deny(w, r)
		return
	}
	if join != "" && !strings.ContainsAny(join, "./?#\\%") {
		redirect(w, r, "/join/"+join)
		return
	}
	redirect(w, r, "/")
}

func (s *server) logout(w http.ResponseWriter, r *http.Request) {
	auth, _ := s.store().Get(r, "amigo")
	auth.Options.MaxAge = -1
	if s.DB.Delete(&SessionRef{}, "digest = ?", digest(auth.ID)).Error != nil || auth.Save(r, w) != nil {
		deny(w, r)
		return
	}
	redirect(w, r, "/auth/start")
}
