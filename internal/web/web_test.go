package web

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Xe/amigo/internal/core"
	"github.com/Xe/amigo/internal/registry"
)

func TestViewerHTML(t *testing.T) {
	db, err := core.Open("sqlite", filepath.Join(t.TempDir(), "web.db"))
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.Close() })
	if err := core.Migrate(db); err != nil {
		t.Fatal(err)
	}
	create := func(v any) {
		t.Helper()
		if err := db.Create(v).Error; err != nil {
			t.Fatal(err)
		}
	}
	create(&core.Group{ID: "silva", Name: "Smith"})
	create(&core.Event{ID: "christmas", GroupID: "silva", Status: "open", Date: "2026-12-24"})
	for _, id := range []string{"xe", "marina", "lucas"} {
		create(&core.User{ID: id})
		create(&core.Profile{ID: id, UserID: id, Name: id})
		create(&core.GroupMember{GroupID: "silva", ProfileID: id, Status: "active", Role: "member"})
		create(&core.Participant{EventID: "christmas", ProfileID: id, RSVP: "accepted"})
	}
	s := registry.Service{DB: db, Viewer: "marina"}
	id, err := s.Save("christmas", "", registry.Input{Title: "Mug", Price: "35,50", Notes: "<script>danger</script>"})
	if err != nil {
		t.Fatal(err)
	}
	var viewer, locale string
	a := &core.App{DB: db, Mux: http.NewServeMux(), Authenticate: func(*http.Request) (core.User, core.Profile) {
		return core.User{ID: viewer, Locale: locale}, core.Profile{ID: viewer, Name: viewer}
	}}
	Register(a)
	request := func(path string, values url.Values, status int) string {
		t.Helper()
		method := "GET"
		if values != nil {
			method = "POST"
			values.Set("csrf", "token")
		}
		req := httptest.NewRequest(method, path, strings.NewReader(values.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: "csrf", Value: "token"})
		rec := httptest.NewRecorder()
		a.Handler().ServeHTTP(rec, req)
		if rec.Code != status {
			t.Fatalf("%s: got %d, want %d", path, rec.Code, status)
		}
		return rec.Body.String()
	}
	viewer, locale = "marina", "en-CA"
	path := "/wishes/" + id
	before := map[string]string{}
	for _, p := range []string{path, "/groups/silva/events/christmas", "/wishlist", path + "/edit"} {
		before[p] = request(p, nil, 200)
		if strings.Contains(before[p], "<script>") {
			t.Fatal("unescaped markup")
		}
	}
	viewer = "xe"
	request(path+"/purchase", url.Values{}, 303)
	viewer = "marina"
	for p, want := range before {
		if request(p, nil, 200) != want {
			t.Fatalf("%s changed after purchase", p)
		}
	}
	for _, tt := range []struct{ name, profile, lang, want, deny string }{
		{"owner", "marina", "en-CA", "CA$35.50", "purchase_id"},
		{"buyer", "xe", "en-CA", "You bought this", "Already purchased"},
		{"other", "lucas", "en-CA", "Already purchased", "purchase_id"},
		{"localized", "lucas", "pt-BR", "35,50", "Already purchased"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			viewer, locale = tt.profile, tt.lang
			html := request(path, nil, 200)
			if !strings.Contains(html, tt.want) || strings.Contains(html, tt.deny) {
				t.Fatalf("expected %q without %q", tt.want, tt.deny)
			}
		})
	}
	viewer, locale = "marina", "en-CA"
	result := request(path+"/edit", url.Values{"title": {"mug"}, "price": {"7..90"}, "url": {"javascript:alert(1)"}}, 422)
	for _, text := range []string{"7..90", "Use a full HTTP", "Use a nonnegative"} {
		if !strings.Contains(result, text) {
			t.Fatalf("missing %s", text)
		}
	}
}
