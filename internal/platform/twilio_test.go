package platform

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Xe/amigo/internal/core"
	"github.com/a-h/templ"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestWhatsApp(t *testing.T) {
	const phone = "+16135550123"
	sid := "VE" + strings.Repeat("a", 32)
	calls := 0
	provider := twilio{limiter: newLimiter(), account: "account", token: "token", service: "service"}
	provider.client = &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		calls++
		user, pass, ok := r.BasicAuth()
		if !ok || user != "account" || pass != "token" || r.Method != "POST" || r.URL.Host != "verify.twilio.com" || r.URL.Scheme != "https" {
			t.Fatal("bad provider request")
		}
		status := "pending"
		switch r.URL.Path {
		case "/v2/Services/service/Verifications":
			if r.FormValue("To") != phone || r.FormValue("Channel") != "whatsapp" || r.FormValue("Locale") != "pt-BR" {
				t.Fatal("bad send")
			}
		case "/v2/Services/service/VerificationCheck":
			if r.FormValue("VerificationSid") != sid {
				t.Fatal("wrong verification")
			}
			if r.FormValue("Code") == "123456" {
				status = "approved"
			}
		default:
			t.Fatal("unrecognized endpoint")
		}
		b := fmt.Sprintf(`{"status":%q,"sid":%q,"to":%q}`, status, sid, phone)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(b))}, nil
	})}
	ctx := t.Context()
	if got, ok := provider.Start(ctx, phone, "ip", "pt-BR"); !ok || got != sid {
		t.Fatal("start failed")
	}
	if _, ok := provider.Start(ctx, phone, "ip", "pt-BR"); ok {
		t.Fatal("no cooldown")
	}
	if provider.Verify(ctx, phone, "ip", sid, "111111") || !provider.Verify(ctx, phone, "ip", sid, "123456") || provider.Verify(ctx, phone, "ip", sid, "123456") || calls != 3 {
		t.Fatal("check or replay failure")
	}
}

func TestStagingSessions(t *testing.T) {
	db, err := core.Open("sqlite", t.TempDir()+"/auth.db")
	if err != nil {
		t.Fatal(err)
	}
	pool, _ := db.DB()
	defer pool.Close()
	if err := Migrate(db); err != nil {
		t.Fatal(err)
	}
	a := &core.App{DB: db, Mux: http.NewServeMux(), Page: func(w http.ResponseWriter, r *http.Request, title string, c templ.Component) {
		if err := c.Render(r.Context(), w); err != nil {
			t.Fatal(err)
		}
	}}
	key := []byte(strings.Repeat("K", 32))
	if RegisterStaging(a, nil, "", "", "") == nil {
		t.Fatal("missing config accepted")
	}
	if err := RegisterStaging(a, key, "AC"+strings.Repeat("0", 32), "mock", "VA"+strings.Repeat("0", 32)); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	a.Handler().ServeHTTP(w, httptest.NewRequest("GET", "https://localhost/auth/start", nil))
	if w.Code != 200 || strings.Contains(w.Body.String(), "555") || !strings.Contains(w.Body.String(), "name=\"phone\"") {
		t.Fatal("staging sign in")
	}
	s := server{App: a, key: key}
	r := httptest.NewRequest("GET", "https://localhost/auth/start", nil)
	auth, _ := s.store().New(r, "amigo")
	auth.Values["phone"] = "+16135550123"
	w = httptest.NewRecorder()
	if err := auth.Save(r, w); err != nil {
		t.Fatal(err)
	}
	c := w.Result().Cookies()[0]
	if !c.Secure || !c.HttpOnly || c.SameSite != http.SameSiteLaxMode {
		t.Fatal("unsafe cookie")
	}
	r = httptest.NewRequest("GET", "https://localhost/auth/verify", nil)
	r.RemoteAddr = "127.0.0.1:8000"
	r.AddCookie(c)
	w = httptest.NewRecorder()
	a.Handler().ServeHTTP(w, r)
	if w.Code != 200 || strings.Contains(w.Body.String(), "<code>") || !strings.Contains(w.Body.String(), "one-time-code") {
		t.Fatal("session did not persist or inbox exposed")
	}
}
