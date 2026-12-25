// Package web renders the family registry and shared HTML shell.
package web

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Xe/amigo/internal/core"
	"github.com/Xe/amigo/internal/registry"
	"github.com/a-h/templ"
	"gorm.io/gorm"
)

//go:embed assets
var files embed.FS

type handler struct{ *core.App }

func Register(a *core.App) {
	h := handler{a}
	a.Page = func(w http.ResponseWriter, r *http.Request, title string, body templ.Component) {
		var b bytes.Buffer
		if err := layout(r, title, body).Render(r.Context(), &b); err != nil {
			http.Error(w, core.T(r, "Unable to load the page.", "Não foi possível carregar a página."), 500)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(b.Bytes())
	}
	a.Mux.Handle("GET /assets/", http.FileServerFS(files))
	a.Mux.HandleFunc("GET /groups/{group}/events/{event}", h.list("feed"))
	a.Mux.HandleFunc("GET /wishlist", h.list("wishlist"))
	a.Mux.HandleFunc("GET /events/{event}/members/{member}/wishlist", h.list("wishlist"))
	a.Mux.HandleFunc("GET /purchases", h.list("purchases"))
	a.Mux.HandleFunc("GET /wishes/{wish}", h.detail)
	a.Mux.HandleFunc("GET /events/{event}/wishes/new", h.editor)
	a.Mux.HandleFunc("POST /events/{event}/wishes", h.editor)
	a.Mux.HandleFunc("GET /wishes/{wish}/edit", h.editor)
	a.Mux.HandleFunc("POST /wishes/{wish}/edit", h.editor)
	for _, action := range []string{"purchase", "undo", "withdraw", "heart", "comments", "comments/{comment}/delete"} {
		a.Mux.HandleFunc("POST /wishes/{wish}/"+action, h.change(action))
	}
}

func service(a *core.App, r *http.Request) registry.Service {
	return registry.Service{DB: a.DB.WithContext(r.Context()), Viewer: core.Viewer(r).ID}
}

type board struct {
	Group       core.Group
	Event       core.Event
	Members     []core.Profile
	Cards       []registry.Card
	Title, Mode string
	Page        int
	More        bool
}

func (b board) feed() string { return "/groups/" + b.Group.ID + "/events/" + b.Event.ID }
func (b board) open() bool   { return b.Event.Status == "open" }

func eventID(r *http.Request) string {
	if id := r.PathValue("event"); id != "" {
		return id
	}
	return r.URL.Query().Get("event")
}

func load(s registry.Service, r *http.Request, id string) (board, error) {
	var b board
	if id == "" {
		err := s.DB.Table("events AS e").Select("e.id").Joins("JOIN participants p ON p.event_id=e.id JOIN group_members m ON m.group_id=e.group_id AND m.profile_id=p.profile_id").Where("p.profile_id=? AND p.rsvp=? AND m.status=? AND e.status IN ?", s.Viewer, "accepted", "active", []string{"open", "archived"}).Order("e.status DESC, e.date DESC, e.id").Limit(1).Scan(&id).Error
		if err != nil {
			return b, err
		}
	}
	if id == "" {
		return b, registry.ErrDenied
	}
	members, err := s.Members(id)
	if err != nil {
		return b, err
	}
	b.Members = members
	if err := s.DB.First(&b.Event, "id=?", id).Error; err != nil {
		return b, err
	}
	if group := r.PathValue("group"); group != "" && group != b.Event.GroupID {
		return b, registry.ErrDenied
	}
	if err := s.DB.First(&b.Group, "id=?", b.Event.GroupID).Error; err != nil {
		return b, err
	}
	r.SetPathValue("event", id)
	r.SetPathValue("group", b.Group.ID)
	return b, nil
}

func (h handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	code, msg := http.StatusInternalServerError, core.T(r, "Something went wrong. Please try again.", "Algo deu errado. Tente novamente.")
	switch {
	case errors.Is(err, registry.ErrDenied), errors.Is(err, gorm.ErrRecordNotFound):
		code, msg = 403, core.T(r, "This item is unavailable. Check your group and RSVP.", "Item indisponível. Confira o grupo e sua confirmação.")
	case errors.Is(err, registry.ErrInvalid):
		code, msg = 422, core.T(r, "Check your entry and try again.", "Confira os dados e tente novamente.")
	case errors.Is(err, registry.ErrTaken):
		code, msg = 409, core.T(r, "Already purchased", "Já comprado")
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(code)
	h.Page(w, r, msg, problem(r, msg))
}

func (h handler) list(mode string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s := service(h.App, r)
		b, err := load(s, r, eventID(r))
		if err != nil {
			h.fail(w, r, err)
			return
		}
		b.Page, _ = strconv.Atoi(r.URL.Query().Get("page"))
		if b.Page < 1 || b.Page > 100000 {
			b.Page = 1
		}
		b.Mode = mode
		member := r.PathValue("member")
		switch mode {
		case "feed":
			b.Title = core.T(r, "Family feed", "Feed da família")
		case "wishlist":
			if member == "" {
				member = s.Viewer
			}
			b.Title = core.T(r, "My wishlist", "Minha lista")
			if member != s.Viewer {
				b.Title = core.T(r, "Wishlist", "Lista de desejos")
				for _, p := range b.Members {
					if p.ID == member {
						b.Title += " / " + p.Name
					}
				}
			}
		case "purchases":
			b.Title = core.T(r, "Gifts I bought", "Presentes que comprei")
		}
		b.Cards, b.More, err = s.List(b.Event.ID, mode, member, b.Page)
		if err != nil {
			h.fail(w, r, err)
			return
		}
		h.Page(w, r, b.Title, listing(r, b))
	}
}

func (h handler) detail(w http.ResponseWriter, r *http.Request) {
	s := service(h.App, r)
	c, err := s.Get(r.PathValue("wish"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	b, err := load(s, r, c.Wish.EventID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	b.Mode = "detail"
	b.Title = core.T(r, "Gift request", "Pedido de presente")
	b.Cards = []registry.Card{c}
	h.Page(w, r, b.Title, listing(r, b))
}

func (h handler) editor(w http.ResponseWriter, r *http.Request) {
	s := service(h.App, r)
	id, event := r.PathValue("wish"), r.PathValue("event")
	var in registry.Input
	title := core.T(r, "Request a gift", "Pedir um presente")
	if id != "" {
		c, err := s.Get(id)
		if err != nil {
			h.fail(w, r, err)
			return
		}
		if !c.Mine {
			h.fail(w, r, registry.ErrDenied)
			return
		}
		v := c.Wish
		event = v.EventID
		in = registry.Input{Title: v.Title, Price: decimal(r, v.PriceCents), URL: v.URL, Notes: v.Notes, WishlistOnly: v.WishlistOnly}
		title = core.T(r, "Edit request", "Editar pedido")
	}
	b, err := load(s, r, event)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	if !b.open() {
		h.fail(w, r, registry.ErrDenied)
		return
	}
	var invalid map[string]bool
	if r.Method == http.MethodPost {
		in = registry.Input{Title: r.PostFormValue("title"), Price: r.PostFormValue("price"), URL: r.PostFormValue("url"), Notes: r.PostFormValue("notes"), WishlistOnly: r.PostFormValue("wishlist_only") == "on"}
		invalid = registry.Validate(in)
		if len(invalid) == 0 {
			wish, err := s.Save(event, id, in)
			if err != nil {
				h.fail(w, r, err)
				return
			}
			http.Redirect(w, r, "/wishes/"+wish, http.StatusSeeOther)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusUnprocessableEntity)
	}
	action := "/events/" + event + "/wishes"
	if id != "" {
		action = "/wishes/" + id + "/edit"
	}
	h.Page(w, r, title, form(r, b, title, action, in, invalid))
}

func (h handler) change(action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s := service(h.App, r)
		id := r.PathValue("wish")
		to := "/wishes/" + id
		var err error
		switch action {
		case "purchase":
			err = s.Purchase(id)
		case "undo":
			err = s.Undo(id, r.PostFormValue("purchase_id"))
			to = "/purchases?event=" + r.PostFormValue("event")
		case "withdraw":
			err = s.Withdraw(id)
			to = "/wishlist?event=" + r.PostFormValue("event")
		case "heart":
			err = s.Heart(id, r.PostFormValue("set") == "true")
		case "comments":
			err = s.Comment(id, r.PostFormValue("body"))
			to += "#discussion-" + id
		case "comments/{comment}/delete":
			err = s.DeleteComment(id, r.PathValue("comment"))
			to += "#discussion-" + id
		}
		if err != nil {
			h.fail(w, r, err)
			return
		}
		http.Redirect(w, r, to, http.StatusSeeOther)
	}
}

func decimal(r *http.Request, c *int64) string {
	if c == nil {
		return ""
	}
	sep := "."
	if core.Locale(r) == "pt-BR" {
		sep = ","
	}
	return fmt.Sprintf("%d%s%02d", *c/100, sep, *c%100)
}
func money(r *http.Request, c *int64) string {
	if c == nil {
		return ""
	}
	currency := "CA$"
	if core.Locale(r) == "pt-BR" {
		currency += "\u00a0"
	}
	return currency + decimal(r, c)
}

func date(r *http.Request, raw string) string {
	d, err := time.Parse("2006-01-02", strings.Split(raw, "T")[0])
	if err != nil {
		return raw
	}
	if core.Locale(r) == "pt-BR" {
		return d.Format("02/01/2006")
	}
	return d.Format("Jan 2, 2006")
}

func timestamp(r *http.Request, t time.Time) string {
	if zone, err := time.LoadLocation(core.Account(r).Zone); err == nil {
		t = t.In(zone)
	}
	return date(r, t.Format("2006-01-02")) + t.Format(" 15:04")
}

func avatarURL(id string) string {
	for i, fixture := range []string{"xe", "marina", "lucas", "ana", "pedro", "bia"} {
		if id == fixture {
			return fmt.Sprintf("/assets/%d.svg", i)
		}
	}
	return ""
}

func illustration(v core.Wish) string {
	if v.EventID == "christmas" {
		switch {
		case v.Title == "Handmade ceramic mug":
			return "/assets/mug.svg"
		case strings.HasPrefix(v.Title, "Dom Casmurro"):
			return "/assets/book.svg"
		}
	}
	return ""
}

func initial(name string) string {
	for _, ch := range strings.TrimSpace(name) {
		return strings.ToUpper(string(ch))
	}
	return "?"
}
func pageURL(r *http.Request, page int) string {
	q := r.URL.Query()
	q.Set("page", strconv.Itoa(page))
	return r.URL.Path + "?" + q.Encode()
}
func isRegistry(r *http.Request) bool {
	return r.PathValue("wish") != "" || r.URL.Path == "/purchases" || r.URL.Path == "/wishlist" || r.Pattern == "GET /groups/{group}/events/{event}" || strings.HasPrefix(r.Pattern, "GET /events/{event}/")
}
func feedURL(r *http.Request) string {
	if r.PathValue("group") != "" && r.PathValue("event") != "" {
		return "/groups/" + r.PathValue("group") + "/events/" + r.PathValue("event")
	}
	return "/"
}
func nextTheme(r *http.Request) string {
	switch core.Theme(r) {
	case "dark":
		return "light"
	case "light":
		return "system"
	default:
		return "dark"
	}
}
func themeLabel(r *http.Request) string {
	switch nextTheme(r) {
	case "light":
		return core.T(r, "Use light theme", "Usar tema claro")
	case "dark":
		return core.T(r, "Use dark theme", "Usar tema escuro")
	default:
		return core.T(r, "Use system theme", "Usar tema do sistema")
	}
}
func memberCount(r *http.Request, n int) string {
	if n == 1 {
		return core.T(r, "1 participant", "1 participante")
	}
	return strconv.Itoa(n) + " " + core.T(r, "participants", "participantes")
}
func commentCount(r *http.Request, n int) string {
	if n == 1 {
		return core.T(r, "1 comment", "1 comentário")
	}
	return strconv.Itoa(n) + " " + core.T(r, "comments", "comentários")
}
