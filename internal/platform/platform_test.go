package platform

import (
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/Xe/amigo/internal/core"
	"github.com/a-h/templ"
)

func TestNumbers(t *testing.T) {
	for _, tt := range []struct{ name, country, input, want string }{
		{"Canada", "+1", "(613) 555-0101", "+16135550101"},
		{"Brazil", "+55", "11 99999-1234", "+5511999991234"},
		{"short", "+1", "123", ""},
		{"text", "+1", "613-555-xxxx", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := normalize(tt.country, tt.input); got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestOTP(t *testing.T) {
	d := newInbox()
	sid, ok := d.Start(t.Context(), "a", "ip", "en-CA")
	if _, again := d.Start(t.Context(), "a", "ip", "en-CA"); !ok || again {
		t.Fatal("cooldown")
	}
	code := d.read("a")
	if !d.Verify(t.Context(), "a", "ip", sid, code) || d.Verify(t.Context(), "a", "ip", sid, code) {
		t.Fatal("single use")
	}
	d.codes["a"] = challenge{sid: sid, sent: time.Now().Add(-6 * time.Minute), code: code}
	if d.Verify(t.Context(), "a", "ip", sid, code) {
		t.Fatal("expired")
	}
}

func TestLogin(t *testing.T) {
	db, err := core.Open("sqlite", t.TempDir()+"/test.db")
	if err != nil {
		t.Fatal(err)
	}
	pool, _ := db.DB()
	defer pool.Close()
	for _, err := range []error{core.Migrate(db), Migrate(db), Seed(db)} {
		if err != nil {
			t.Fatal(err)
		}
	}
	a := &core.App{DB: db, Mux: http.NewServeMux(), Page: func(w http.ResponseWriter, r *http.Request, title string, c templ.Component) {
		if err := c.Render(r.Context(), w); err != nil {
			t.Error(err)
		}
	}}
	Register(a)
	ts := httptest.NewServer(a.Handler())
	defer ts.Close()
	jar, _ := cookiejar.New(nil)
	client := ts.Client()
	client.Jar = jar
	req := func(path string, form url.Values) string {
		t.Helper()
		var resp *http.Response
		if form != nil {
			u, _ := url.Parse(ts.URL)
			for _, c := range jar.Cookies(u) {
				if c.Name == "csrf" {
					form.Set("csrf", c.Value)
				}
			}
			resp, err = client.PostForm(ts.URL+path, form)
		} else {
			resp, err = client.Get(ts.URL + path)
		}
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != 200 {
			t.Fatalf("path %s code %d body %s", path, resp.StatusCode, b)
		}
		return string(b)
	}
	req("/", nil)
	b := req("/auth/start", url.Values{"phone": {"+16135550101"}})
	code := regexp.MustCompile(`<code>([0-9]{6})</code>`).FindStringSubmatch(b)
	if len(code) != 2 {
		t.Fatal("missing local code")
	}
	a.Mux.HandleFunc("GET /groups/{group}/events/{event}", func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, core.Viewer(r).Name) })
	if got := req("/auth/verify", url.Values{"code": {code[1]}}); got != "Xe" {
		t.Fatalf("got %q", got)
	}
	req("/account", nil)
	req("/groups", nil)
	b = req("/groups/silva", url.Values{"action": {"invite"}})
	if !strings.Contains(b, "/join/") {
		t.Fatal("invite missing")
	}
	req("/events/christmas/rsvp", url.Values{"rsvp": {"declined"}})
	req("/logout", url.Values{})
	if got := req("/account", nil); !strings.Contains(got, "/auth/start") {
		t.Fatal("logout failed")
	}
}
