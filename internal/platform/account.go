package platform

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/Xe/amigo/internal/core"
	"gorm.io/gorm"
)

func (s *server) preferences(w http.ResponseWriter, r *http.Request) {
	updates := map[string]any{}
	for field, allowed := range map[string][]string{"locale": {"en-CA", "pt-BR"}, "theme": {"system", "dark", "light"}} {
		for _, v := range allowed {
			if r.PostFormValue(field) == v {
				updates[field] = v
				http.SetCookie(w, &http.Cookie{Name: field, Value: v, HttpOnly: true, Path: "/", MaxAge: 365 * 86400, SameSite: http.SameSiteLaxMode})
			}
		}
	}
	if id := core.Account(r).ID; id != "" && len(updates) > 0 {
		if s.DB.Model(&core.User{}).Where("id = ?", id).Updates(updates).Error != nil {
			deny(w, r)
			return
		}
	}
	next := r.PostFormValue("next")
	if !strings.HasPrefix(next, "/") || strings.HasPrefix(next, "//") || strings.ContainsAny(next, "\\\r\n") {
		next = "/"
	}
	redirect(w, r, next)
}

func (s *server) account(w http.ResponseWriter, r *http.Request) {
	u, p := core.Account(r), core.Viewer(r)
	if p.ID == "" {
		redirect(w, r, "/auth/start")
		return
	}
	if r.Method == "GET" {
		s.page(w, r, core.T(r, "Account", "Conta"), `
 <form method="post">{{template "csrf"}}<label>{{t "Name" "Nome"}}<input name="name" maxlength="100" required value="{{.Name}}"></label>
 <label>{{t "Time zone" "Fuso horário"}}<input name="zone" required value="{{.Zone}}"></label>
 <button class="btn" name="action" value="save">{{t "Save" "Salvar"}}</button></form>
 <form method="post">{{template "csrf"}}
 <button name="action" value="revoke">{{t "Sign out other sessions" "Encerrar outras sessões"}}</button>
 <button name="action" value="export">{{t "Export my data" "Exportar meus dados"}}</button></form>
 <form method="post" action="/logout">{{template "csrf"}}<button>{{t "Sign out" "Sair"}}</button></form>
 <details><summary>{{t "Delete account" "Excluir conta"}}</summary>
 <form method="post">{{template "csrf"}}
 <label><input required type="checkbox" name="confirm" value="yes">{{t "Erase my profile and requests permanently. Group owners must keep their account." "Apagar meu perfil e meus pedidos permanentemente. Proprietários de grupos precisam manter a conta."}}</label>
 <button name="action" value="delete">{{t "Delete account" "Excluir conta"}}</button></form></details>`, data{"Name": p.Name, "Zone": u.Zone})
		return
	}
	var err error
	switch r.PostFormValue("action") {
	case "save":
		zone := r.FormValue("zone")
		name := strings.TrimSpace(r.FormValue("name"))
		if _, e := time.LoadLocation(zone); e != nil || zone == "" || name == "" || len([]rune(name)) > 100 {
			deny(w, r)
			return
		}
		err = s.DB.Transaction(func(tx *gorm.DB) error {
			if e := tx.Model(&p).Update("name", name).Error; e != nil {
				return e
			}
			return tx.Model(&u).Update("zone", zone).Error
		})
	case "revoke":
		session, _ := s.store().Get(r, "amigo")
		err = s.DB.Delete(&SessionRef{}, "user_id = ? AND digest <> ?", u.ID, digest(session.ID)).Error
	case "export":
		var wishes []core.Wish
		var comments []core.Comment
		var identity Identity
		var rsvps []core.Participant
		if s.DB.Where("owner_id = ?", p.ID).Find(&wishes).Error != nil || s.DB.Where("profile_id = ?", p.ID).Find(&comments).Error != nil || s.DB.First(&identity, "user_id = ?", u.ID).Error != nil || s.DB.Where("profile_id = ?", p.ID).Find(&rsvps).Error != nil {
			deny(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Disposition", "attachment; filename=amigo.json")
		json.NewEncoder(w).Encode(data{"account": u, "phone": identity.Phone, "profile": p, "wishes": wishes, "comments": comments, "responses": rsvps})
		return
	case "delete":
		if r.FormValue("confirm") == "yes" && s.erase(u, p) == nil {
			s.logout(w, r)
			return
		}
		err = unavailable
	default:
		err = unavailable
	}
	if err != nil {
		deny(w, r)
		return
	}
	redirect(w, r, "/account")
}

func (s *server) erase(u core.User, p core.Profile) error {
	return s.DB.Transaction(func(tx *gorm.DB) error {
		var n int64
		if tx.Model(&core.GroupMember{}).Where("profile_id = ? AND role = ? AND status = ?", p.ID, "owner", "active").Count(&n).Error != nil || n > 0 {
			return unavailable
		}
		// Keep anonymous identifiers for foreign keys and duplicate prevention.
		for _, v := range []any{&Identity{}, &SessionRef{}} {
			if err := tx.Delete(v, "user_id = ?", u.ID).Error; err != nil {
				return err
			}
		}
		for _, v := range []any{&core.Heart{}, &core.Comment{}} {
			if err := tx.Delete(v, "profile_id = ?", p.ID).Error; err != nil {
				return err
			}
		}
		if err := tx.Model(&core.GroupMember{}).Where("profile_id = ?", p.ID).Update("status", "removed").Error; err != nil {
			return err
		}
		if err := tx.Model(&core.Wish{}).Where("owner_id = ?", p.ID).Updates(map[string]any{"withdrawn_at": time.Now(), "title": "", "notes": "", "url": "", "price_cents": nil}).Error; err != nil {
			return err
		}
		if err := tx.Model(&p).Update("name", "-").Error; err != nil {
			return err
		}
		return tx.Model(&u).Updates(map[string]any{"locale": "", "theme": "", "zone": "", "last_group_id": ""}).Error
	})
}
