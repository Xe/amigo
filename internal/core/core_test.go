package core

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
)

func TestIntegrity(t *testing.T) {
	db, e := Open("sqlite", filepath.Join(t.TempDir(), "test.db"))
	if e != nil {
		t.Fatal(e)
	}
	pool, _ := db.DB()
	defer pool.Close()
	for range 2 {
		if e = Migrate(db); e != nil {
			t.Fatal(e)
		}
	}
	if db.Create(&Purchase{ID: ID(), WishID: ID(), BuyerID: "a", OwnerID: "b"}).Error == nil {
		t.Fatal("orphan purchase")
	}
}
func TestMiddleware(t *testing.T) {
	a := App{Mux: http.NewServeMux()}
	a.Mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(Locale(r))) })
	for _, tt := range []struct {
		name, method string
		status       int
	}{{"reject missing csrf", "POST", 403}, {"localize", "GET", 200}} {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest(tt.method, "/", nil)
			r.Header.Set("Accept-Language", "pt-BR")
			w := httptest.NewRecorder()
			a.Handler().ServeHTTP(w, r)
			if w.Code != tt.status || w.Header().Get("Cache-Control") != "private, no-store" || tt.status == 200 && w.Body.String() != "pt-BR" {
				t.Fatal(w)
			}
		})
	}
}
func TestUUIDv7(t *testing.T) {
	id := ID()
	if len(id) != 36 || id[14] != '7' || id == ID() {
		t.Fatalf("invalid UUIDv7 %q", id)
	}
}

func TestCatalog(t *testing.T) {
	for _, tt := range []struct{ name, lang, want string }{
		{"English", "en-CA", "Gift title|1 comment|2 comments"},
		{"Portuguese", "pt-BR", "Nome do presente|1 comentário|2 comentários"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			a := App{Mux: http.NewServeMux()}
			a.Mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
				w.Write([]byte(T(r, "wish.title") + "|" + Count(r, "comment.count", 1) + "|" + Count(r, "comment.count", 2)))
			})
			w := httptest.NewRecorder()
			r := httptest.NewRequest("GET", "/", nil)
			r.Header.Set("Accept-Language", tt.lang)
			a.Handler().ServeHTTP(w, r)
			if got := w.Body.String(); got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}
