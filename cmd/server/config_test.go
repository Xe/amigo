package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestStagingConfig(t *testing.T) {
	good := map[string]string{
		"DATABASE_URL": "", "APP_ENV": "staging", "BASE_URL": "https://localhost:8443",
		"AUTH_PROVIDER": "twilio", "NOTIFICATION_PROVIDER": "inapp", "DATABASE_DRIVER": "postgres",
		"DATABASE_DSN": "postgres://localhost/amigo", "SESSION_KEY": strings.Repeat("ab", 32),
		"TWILIO_ACCOUNT_SID": "AC" + strings.Repeat("0", 32), "TWILIO_AUTH_TOKEN": "fake",
		"TWILIO_VERIFY_SERVICE_SID": "VA" + strings.Repeat("0", 32), "SEED_DEMO": "false",
	}
	for k, v := range good {
		t.Setenv(k, v)
	}
	c, err := settings(nil)
	if err != nil || !c.staging || c.seed || c.host != "localhost:8443" {
		t.Fatal("valid staging configuration rejected", err)
	}
	t.Run("Peat migration and app", func(t *testing.T) {
		t.Setenv("DATABASE_DSN", "")
		const dsn = "postgres://amigo.peat-db.svc/amigo?sslmode=verify-full"
		t.Setenv("DATABASE_URL", dsn)
		for _, args := range [][]string{nil, {"migrate"}} {
			cfg, err := settings(args)
			if err != nil || cfg.dsn != dsn {
				t.Fatal("Peat URL not used", err)
			}
		}
	})
	for _, tt := range []struct{ name, value string }{
		{"APP_ENV", "production"}, {"BASE_URL", "http://localhost"}, {"AUTH_PROVIDER", "development"},
		{"NOTIFICATION_PROVIDER", "development"}, {"DATABASE_DRIVER", "sqlite"}, {"DATABASE_DSN", ""},
		{"SESSION_KEY", "short"}, {"TWILIO_AUTH_TOKEN", ""}, {"SEED_DEMO", "true"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(tt.name, tt.value)
			if _, err := settings(nil); err == nil {
				t.Fatal("unsafe configuration accepted")
			}
		})
	}
}
func TestProxy(t *testing.T) {
	handler := config{staging: true, host: "localhost:8443"}.proxy(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.TLS == nil || r.RemoteAddr != "192.0.2.5:0" {
			t.Error("missing trusted transport information")
		}
		w.WriteHeader(204)
	}))
	for _, tt := range []struct {
		name, host, proto, ip string
		status                int
	}{
		{"caddy", "localhost:8443", "https", "192.0.2.5", 204},
		{"untrusted host", "example.org", "https", "192.0.2.5", 403},
		{"plaintext", "localhost:8443", "http", "192.0.2.5", 403},
		{"ambiguous address", "localhost:8443", "https", "192.0.2.5,127.0.0.1", 403},
	} {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest("GET", "http://"+tt.host+"/auth/start", nil)
			req.Header.Set("X-Forwarded-Proto", tt.proto)
			req.Header.Set("X-Forwarded-For", tt.ip)
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, req)
			if w.Code != tt.status {
				t.Fatalf("got %d, want %d", w.Code, tt.status)
			}
		})
	}
}
