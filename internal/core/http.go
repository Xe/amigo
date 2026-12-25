package core

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"github.com/nicksnyder/go-i18n/v2/i18n"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"golang.org/x/text/language"
	"net/http"
	"strings"
	"time"
)

type key struct{}
type state struct {
	user                 User
	profile              Profile
	token, locale, theme string
	local                *i18n.Localizer
}

func current(r *http.Request) state  { s, _ := r.Context().Value(key{}).(state); return s }
func Viewer(r *http.Request) Profile { return current(r).profile }
func Account(r *http.Request) User   { return current(r).user }
func CSRF(r *http.Request) string    { return current(r).token }
func Locale(r *http.Request) string  { return current(r).locale }
func Theme(r *http.Request) string   { return current(r).theme }

var bundle = i18n.NewBundle(language.MustParse("en-CA"))

func T(r *http.Request, id string) string {
	return translate(r, &i18n.LocalizeConfig{MessageID: id})
}
func Count(r *http.Request, id string, n int) string {
	return translate(r, &i18n.LocalizeConfig{MessageID: id, PluralCount: n, TemplateData: map[string]int{"Count": n}})
}
func translate(r *http.Request, c *i18n.LocalizeConfig) string {
	local := current(r).local
	if local == nil {
		local = i18n.NewLocalizer(bundle, "en-CA")
	}
	msg, err := local.Localize(c)
	if err != nil {
		return c.MessageID
	}
	return msg
}

var latency = promauto.NewHistogramVec(prometheus.HistogramOpts{Name: "amigo_http_seconds", Help: "Request latency by route"}, []string{"route"})

func (a *App) Handler() http.Handler {
	return http.NewCrossOriginProtection().Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		defer func() { latency.WithLabelValues(r.Pattern).Observe(time.Since(start).Seconds()) }()
		h := w.Header()
		h.Set("X-Request-ID", ID())
		h.Set("Cache-Control", "private, no-store")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Content-Security-Policy", "default-src 'self'; script-src 'none'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'; object-src 'none'; img-src 'self' data:")
		if strings.HasPrefix(r.URL.Path, "/assets/") {
			a.Mux.ServeHTTP(w, r)
			return
		}
		cookie := func(name string) string {
			c, e := r.Cookie(name)
			if e != nil {
				return ""
			}
			return c.Value
		}
		s := state{token: cookie("csrf")}
		if r.Method == "POST" {
			r.Body = http.MaxBytesReader(w, r.Body, 128<<10)
			if r.ParseForm() != nil || s.token == "" || subtle.ConstantTimeCompare([]byte(s.token), []byte(r.PostForm.Get("csrf"))) != 1 {
				http.Error(w, "403", 403)
				return
			}
		}
		if s.token == "" {
			s.token = rand.Text()
			http.SetCookie(w, &http.Cookie{Name: "csrf", Value: s.token, Path: "/", Secure: r.TLS != nil, HttpOnly: true, SameSite: http.SameSiteLaxMode})
		}
		if a.Authenticate != nil {
			s.user, s.profile = a.Authenticate(r)
		}
		s.locale = s.user.Locale
		if s.locale == "" {
			s.locale = cookie("locale")
		}
		if s.locale == "" {
			_, i := language.MatchStrings(language.NewMatcher([]language.Tag{language.MustParse("en-CA"), language.BrazilianPortuguese}), r.Header.Get("Accept-Language"))
			s.locale = []string{"en-CA", "pt-BR"}[i]
		}
		s.theme = s.user.Theme
		if s.theme == "" {
			s.theme = cookie("theme")
		}
		if s.theme != "light" && s.theme != "dark" {
			s.theme = "system"
		}
		s.local = i18n.NewLocalizer(bundle, s.locale)
		*r = *r.WithContext(context.WithValue(r.Context(), key{}, s))
		a.Mux.ServeHTTP(w, r)
	}))
}
