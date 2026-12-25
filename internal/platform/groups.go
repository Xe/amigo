package platform

import (
	"crypto/rand"
	"github.com/Xe/amigo/internal/core"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

func (s *server) home(w http.ResponseWriter, r *http.Request) {
	p := core.Viewer(r)
	if p.ID == "" {
		redirect(w, r, "/auth/start")
		return
	}
	g := core.Account(r).LastGroupID
	var event core.Event
	if member(s.DB, g, p.ID).Status != "active" {
		redirect(w, r, "/groups")
		return
	}
	if s.DB.Model(&core.Event{}).Joins("JOIN participants ON participants.event_id = events.id").Where("events.group_id = ? AND participants.profile_id = ? AND participants.rsvp = ? AND events.status = ?", g, p.ID, "accepted", "open").Order("events.date DESC").First(&event).Error == nil {
		redirect(w, r, "/groups/"+g+"/events/"+event.ID)
		return
	}
	redirect(w, r, "/groups/"+g)
}

func member(db *gorm.DB, g, p string) core.GroupMember {
	var m core.GroupMember
	if db.First(&m, "group_id = ? AND profile_id = ? AND status = ?", g, p, "active").Error != nil {
		return core.GroupMember{}
	}
	return m
}

func (s *server) groups(w http.ResponseWriter, r *http.Request) {
	p := core.Viewer(r)
	if p.ID == "" {
		redirect(w, r, "/auth/start")
		return
	}
	if r.Method == "POST" {
		g := core.Group{ID: core.ID(), Name: strings.TrimSpace(r.FormValue("name"))}
		if g.Name == "" || s.DB.Transaction(func(tx *gorm.DB) error {
			if err := tx.Create(&g).Error; err != nil {
				return err
			}
			return tx.Create(&core.GroupMember{GroupID: g.ID, ProfileID: p.ID, Role: "owner", Status: "active"}).Error
		}) != nil {
			deny(w, r)
			return
		}
		redirect(w, r, "/groups/"+g.ID)
		return
	}
	var groups []core.Group
	if s.DB.Where("id IN (?)", s.DB.Model(&core.GroupMember{}).Select("group_id").Where("profile_id = ? AND status = ?", p.ID, "active")).Order("name").Find(&groups).Error != nil {
		deny(w, r)
		return
	}
	s.page(w, r, core.T(r, "Your groups", "Seus grupos"), `
 {{range .Groups}}<p><a class="btn" href="/groups/{{.ID}}">{{.Name}}</a></p>{{else}}<p>{{t "Open a family invitation or create a group." "Abra um convite da família ou crie um grupo."}}</p>{{end}}
 <form method="post">{{template "csrf"}}<label>{{t "Group name" "Nome do grupo"}}<input name="name" required maxlength="100"></label>
 <button class="btn">{{t "Create group" "Criar grupo"}}</button></form>`, data{"Groups": groups})
}

type person struct{ ProfileID, Name, Status, Role string }
type holiday struct {
	core.Event
	RSVP     string
	Accepted int64
}

func (s *server) group(w http.ResponseWriter, r *http.Request) {
	s.showGroup(w, r, "")
}
func (s *server) showGroup(w http.ResponseWriter, r *http.Request, link string) {
	g := r.PathValue("group")
	p := core.Viewer(r)
	m := member(s.DB, g, p.ID)
	var group core.Group
	if m.Status != "active" || s.DB.First(&group, "id = ?", g).Error != nil {
		deny(w, r)
		return
	}
	if core.Account(r).LastGroupID != g {
		s.DB.Model(&core.User{}).Where("id = ?", p.UserID).Update("last_group_id", g)
	}
	admin := m.Role == "owner" || m.Role == "admin"
	var events []holiday
	query := s.DB.Model(&core.Event{}).Where("group_id = ?", g)
	if !admin {
		query = query.Where("status <> ?", "draft")
	}
	if query.Select("events.*").Order("date DESC").Find(&events).Error != nil {
		deny(w, r)
		return
	}
	d := data{"Events": events, "Admin": admin, "Owner": m.Role == "owner", "Group": g, "Link": link}
	for i := range events {
		e := &events[i]
		var participant core.Participant
		e.RSVP = "pending"
		if s.DB.First(&participant, "event_id = ? AND profile_id = ?", e.ID, p.ID).Error == nil {
			e.RSVP = participant.RSVP
		}
		if admin {
			s.DB.Model(&core.Participant{}).Joins("JOIN group_members gm ON gm.profile_id = participants.profile_id").Where("gm.group_id = ? AND gm.status = ? AND event_id = ? AND rsvp = ?", g, "active", e.ID, "accepted").Count(&e.Accepted)
		}
	}
	if admin {
		var people []person
		var invites []Invitation
		s.DB.Table("group_members").Select("profile_id, name, status, role").Joins("JOIN profiles ON profiles.id = group_members.profile_id").Where("group_id = ? AND status <> ?", g, "removed").Order("name").Scan(&people)
		s.DB.Where("group_id = ? AND revoked = ? AND expires_at > ?", g, false, time.Now()).Find(&invites)
		d["People"] = people
		d["Invites"] = invites
	}
	s.page(w, r, group.Name, groupHTML, d)
}

const groupHTML = `
<a href="/groups">{{t "Your groups" "Seus grupos"}}</a>
{{range .Events}}
<article><h2>{{.Name}}</h2><p>{{.Description}}</p>
<p>{{printf "%.10s" .Date}} ({{.Zone}}) {{if eq .Delivery "mail"}}{{t "By mail" "Pelo correio"}}{{else}}{{t "In person" "Presencial"}}{{end}}</p>
{{if .Deadline}}<p>{{t "RSVP by" "Confirme até"}} {{.Deadline}}</p>{{end}}
{{if eq .Status "open"}}<form action="/events/{{.ID}}/rsvp" method="post">{{template "csrf"}}
<label>{{t "Your response" "Sua resposta"}}<select name="rsvp"><option value="pending">{{t "Pending" "Pendente"}}</option><option value="accepted" {{if eq .RSVP "accepted"}}selected{{end}}>{{t "Going" "Vou"}}</option><option value="declined" {{if eq .RSVP "declined"}}selected{{end}}>{{t "Not going" "Não vou"}}</option></select></label>
<button class="btn">{{t "Save response" "Salvar resposta"}}</button></form>
{{else if eq .Status "cancelled"}}{{t "Cancelled" "Cancelado"}}{{else if eq .Status "archived"}}{{t "Archived" "Arquivado"}}{{else}}{{t "Draft" "Rascunho"}}{{end}}
{{if and (eq .RSVP "accepted") (or (eq .Status "open") (eq .Status "archived"))}}<p><a class="btn" href="/groups/{{$.Group}}/events/{{.ID}}">{{t "View feed" "Ver mural"}}</a></p>{{end}}
{{if $.Admin}}<p>{{t "Confirmed" "Presenças confirmadas"}} {{.Accepted}}</p>
{{if or (eq .Status "draft") (eq .Status "open")}}<form method="post">{{template "csrf"}}<input type="hidden" name="event" value="{{.ID}}">
{{if eq .Status "draft"}}<button name="action" value="open">{{t "Open" "Abrir"}}</button>{{else}}<button name="action" value="archived">{{t "Archive" "Arquivar"}}</button>{{end}}
<button name="action" value="cancelled">{{t "Cancel event" "Cancelar evento"}}</button></form>{{end}}{{end}}</article>
{{else}}<p>{{t "No events yet." "Nenhum evento por enquanto."}}</p>{{end}}
{{if .Admin}}
<h2>{{t "Invitations" "Convites"}}</h2>
{{if .Link}}<label>{{t "Copy this private link now" "Copie agora este link privado"}}<input readonly value="{{.Link}}"></label>
<a href="https://wa.me/?text={{.Link}}">{{t "Share via WhatsApp" "Compartilhar pelo WhatsApp"}}</a>{{end}}
<form method="post">{{template "csrf"}}<label><input type="checkbox" name="reusable" value="yes">{{t "Reusable with approval" "Reutilizável com aprovação"}}</label>
<button name="action" value="invite">{{t "Create a 7-day invite" "Criar convite de 7 dias"}}</button></form>
{{range .Invites}}<form method="post">{{template "csrf"}}<input type="hidden" name="invite" value="{{.ID}}">{{t "Expires" "Expira em"}} {{.ExpiresAt.Format "2006-01-02 15:04 MST"}} <button name="action" value="revoke">{{t "Revoke" "Revogar"}}</button></form>{{end}}
<h2>{{t "Members" "Membros"}}</h2>
{{range .People}}<form method="post">{{template "csrf"}}<input type="hidden" name="profile" value="{{.ProfileID}}">{{.Name}}
{{if eq .Role "owner"}}{{t "Owner" "Proprietário"}}{{else}}
{{if eq .Status "pending"}}<button name="action" value="approve">{{t "Approve" "Aprovar"}}</button>
{{else if $.Owner}}{{if eq .Role "admin"}}<button name="action" value="member">{{t "Remove admin role" "Remover função de administrador"}}</button>{{else}}<button name="action" value="admin">{{t "Make admin" "Tornar administrador"}}</button>{{end}}{{end}}
{{if or $.Owner (eq .Role "member")}}<button name="action" value="remove">{{t "Remove" "Remover"}}</button>{{end}}{{end}}</form>{{end}}
<details><summary>{{t "Create event" "Criar evento"}}</summary>
<form method="post">{{template "csrf"}}
<label>{{t "Event name" "Nome do evento"}}<input required name="name"></label>
<label>{{t "Description" "Descrição"}}<textarea name="description"></textarea></label>
<label>{{t "Date" "Data"}}<input required type="date" name="date"></label>
<label>{{t "Time zone" "Fuso horário"}}<input required name="zone" value="America/Toronto"></label>
<label>{{t "RSVP deadline" "Prazo para confirmar presença"}}<input type="date" name="deadline"></label>
<label>{{t "Suggested limit (CAD)" "Limite sugerido (CAD)"}}<input inputmode="decimal" name="budget"></label>
<label>{{t "Minimum (CAD)" "Mínimo (CAD)"}}<input inputmode="decimal" name="minimum"></label>
<label>{{t "Delivery" "Entrega"}}<select name="delivery"><option value="in-person">{{t "In person" "Presencial"}}</option><option value="mail">{{t "By mail" "Pelo correio"}}</option></select></label>
<button name="action" value="event">{{t "Create draft" "Criar rascunho"}}</button></form></details>{{end}}`

var decimal = regexp.MustCompile(`^[0-9]+([.,][0-9]{1,2})?$`)

func amount(v string) (*int64, error) {
	if v == "" {
		return nil, nil
	}
	if !decimal.MatchString(v) {
		return nil, unavailable
	}
	whole, frac, _ := strings.Cut(strings.ReplaceAll(v, ",", "."), ".")
	n, err := strconv.ParseInt(whole+(frac + "00")[:2], 10, 64)
	return &n, err
}

func createEvent(tx *gorm.DB, g string, r *http.Request) error {
	e := core.Event{ID: core.ID(), GroupID: g, Name: strings.TrimSpace(r.FormValue("name")), Description: r.FormValue("description"), Zone: r.FormValue("zone"), Date: r.FormValue("date"), Deadline: r.FormValue("deadline"), Delivery: r.FormValue("delivery"), Status: "draft"}
	if _, err := time.LoadLocation(e.Zone); err != nil || e.Zone == "" || e.Name == "" || (e.Delivery != "mail" && e.Delivery != "in-person") {
		return unavailable
	}
	if _, err := time.Parse(time.DateOnly, e.Date); err != nil {
		return unavailable
	}
	if e.Deadline != "" {
		if _, err := time.Parse(time.DateOnly, e.Deadline); err != nil || e.Deadline > e.Date {
			return unavailable
		}
	}
	var err error
	if e.BudgetCents, err = amount(r.FormValue("budget")); err != nil {
		return err
	}
	if e.MinCents, err = amount(r.FormValue("minimum")); err != nil {
		return err
	}
	if e.MinCents != nil && e.BudgetCents != nil && *e.MinCents > *e.BudgetCents {
		return unavailable
	}
	return tx.Create(&e).Error
}

func (s *server) manage(w http.ResponseWriter, r *http.Request) {
	p := core.Viewer(r)
	g := r.PathValue("group")
	action := r.FormValue("action")
	link := ""
	err := s.DB.Transaction(func(tx *gorm.DB) error {
		m := member(tx.Clauses(clause.Locking{Strength: "UPDATE"}), g, p.ID)
		if m.Role != "owner" && m.Role != "admin" {
			return unavailable
		}
		switch action {
		case "event":
			return createEvent(tx, g, r)
		case "open", "cancelled", "archived":
			q := tx.Model(&core.Event{}).Where("id = ? AND group_id = ?", r.FormValue("event"), g)
			switch action {
			case "open":
				q = q.Where("status = ?", "draft")
			case "archived":
				q = q.Where("status = ?", "open")
			default:
				q = q.Where("status IN ?", []string{"draft", "open"})
			}
			return q.Update("status", action).Error
		case "invite":
			token := rand.Text()
			scheme := "http"
			if r.TLS != nil {
				scheme = "https"
			}
			link = scheme + "://" + r.Host + "/join/" + token
			return tx.Create(&Invitation{ID: core.ID(), GroupID: g, Digest: digest(token), Reusable: r.FormValue("reusable") == "yes", ExpiresAt: time.Now().Add(7 * 24 * time.Hour)}).Error
		case "revoke":
			return tx.Model(&Invitation{}).Where("group_id = ? AND id = ?", g, r.FormValue("invite")).Update("revoked", true).Error
		case "remove", "admin", "member", "approve":
			q := tx.Model(&core.GroupMember{}).Where("group_id = ? AND profile_id = ? AND role <> ?", g, r.FormValue("profile"), "owner")
			if m.Role != "owner" {
				q = q.Where("role = ?", "member")
			}
			if action == "remove" {
				return q.Update("status", "removed").Error
			}
			if action == "approve" {
				return q.Where("status = ?", "pending").Update("status", "active").Error
			}
			if m.Role == "owner" {
				return q.Where("status = ?", "active").Update("role", action).Error
			}
		}
		return unavailable
	})
	if err != nil {
		deny(w, r)
		return
	}
	if link != "" {
		s.showGroup(w, r, link)
		return
	}
	redirect(w, r, "/groups/"+g)
}

func (s *server) join(w http.ResponseWriter, r *http.Request) {
	p := core.Viewer(r)
	if r.Method == "GET" {
		s.page(w, r, core.T(r, "Family invitation", "Convite da família"), `{{if .Signed}}<form action="/join" method="post">{{template "csrf"}}<input type="hidden" name="token" value="{{.Token}}"><button class="btn">{{t "Accept invitation" "Aceitar convite"}}</button></form>{{else}}<a class="btn" href="/auth/start?join={{.Token}}">{{t "Sign in to join" "Entrar para participar"}}</a>{{end}}`, data{"Token": r.PathValue("token"), "Signed": p.ID != ""})
		return
	}
	if p.ID == "" {
		deny(w, r)
		return
	}
	var inv Invitation
	err := s.DB.Transaction(func(tx *gorm.DB) error {
		if tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&inv, "digest = ? AND revoked = ? AND expires_at > ?", digest(r.FormValue("token")), false, time.Now()).Error != nil {
			return unavailable
		}
		if member(tx, inv.GroupID, p.ID).Status == "active" {
			return nil
		}
		status := "pending"
		if !inv.Reusable {
			status = "active"
			if err := tx.Model(&inv).Update("revoked", true).Error; err != nil {
				return err
			}
		}
		return tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&core.GroupMember{GroupID: inv.GroupID, ProfileID: p.ID, Role: "member", Status: status}).Error
	})
	if err != nil {
		deny(w, r)
		return
	}
	if member(s.DB, inv.GroupID, p.ID).Status != "active" {
		s.page(w, r, core.T(r, "Waiting for approval", "Aguardando aprovação"), `<a href="/groups">{{t "Your groups" "Seus grupos"}}</a>`, nil)
		return
	}
	redirect(w, r, "/groups/"+inv.GroupID)
}

func (s *server) rsvp(w http.ResponseWriter, r *http.Request) {
	p := core.Viewer(r)
	value := r.FormValue("rsvp")
	var e core.Event
	if value != "accepted" && value != "pending" && value != "declined" {
		deny(w, r)
		return
	}
	err := s.DB.Transaction(func(tx *gorm.DB) error {
		if tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&e, "id = ? AND status = ?", r.PathValue("event"), "open").Error != nil || member(tx, e.GroupID, p.ID).Status != "active" {
			return unavailable
		}
		return tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "event_id"}, {Name: "profile_id"}}, DoUpdates: clause.AssignmentColumns([]string{"rsvp"})}).Create(&core.Participant{EventID: e.ID, ProfileID: p.ID, RSVP: value}).Error
	})
	if err != nil {
		deny(w, r)
		return
	}
	redirect(w, r, "/groups/"+e.GroupID)
}
