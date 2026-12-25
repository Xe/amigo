package main

import (
	"crypto/tls"
	"encoding/hex"
	"errors"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
)

type config struct {
	staging, seed, migrate  bool
	addr, host, driver, dsn string
	key                     []byte
	account, token, service string
}

func settings(args []string) (config, error) {
	var c config
	if len(args) > 1 || len(args) == 1 && args[0] != "migrate" {
		return c, errors.New("usage: server [migrate]")
	}
	c.migrate = len(args) > 0
	switch env("APP_ENV", "development") {
	case "development":
		if c.migrate || env("AUTH_PROVIDER", "development") != "development" || env("NOTIFICATION_PROVIDER", "development") != "development" {
			return c, errors.New("invalid development configuration")
		}
		c.addr = "127.0.0.1:8080"
		c.seed = env("SEED_DEMO", "true") == "true"
		c.driver = env("DATABASE_DRIVER", "sqlite")
		c.dsn = env("DATABASE_DSN", "amigo.db")
	case "staging":
		c.staging = true
		c.addr = ":8080"
		c.driver = os.Getenv("DATABASE_DRIVER")
		c.dsn = env("DATABASE_URL", os.Getenv("DATABASE_DSN"))
		if c.driver != "postgres" || c.dsn == "" || env("SEED_DEMO", "false") != "false" {
			return c, errors.New("staging requires PostgreSQL and disabled fixtures")
		}
		if c.migrate {
			return c, nil
		}
		origin, err := url.Parse(os.Getenv("BASE_URL"))
		if err != nil || origin.Scheme != "https" || origin.Hostname() == "" || origin.User != nil || origin.String() != "https://"+origin.Host {
			return c, errors.New("BASE_URL must be an HTTPS origin without a trailing slash")
		}
		c.host = origin.Host
		c.key, err = hex.DecodeString(os.Getenv("SESSION_KEY"))
		if err != nil || len(c.key) != 32 {
			return c, errors.New("SESSION_KEY must encode 32 random bytes as hex")
		}
		c.account = os.Getenv("TWILIO_ACCOUNT_SID")
		c.service = os.Getenv("TWILIO_VERIFY_SERVICE_SID")
		c.token = os.Getenv("TWILIO_AUTH_TOKEN")
		if os.Getenv("AUTH_PROVIDER") != "twilio" || os.Getenv("NOTIFICATION_PROVIDER") != "inapp" || c.account == "" || c.service == "" || c.token == "" {
			return c, errors.New("staging requires Twilio Verify credentials and in-app notifications")
		}
	default:
		return c, errors.New("unsupported APP_ENV")
	}
	return c, nil
}

// Only the ingress proxy can reach the unpublished staging listener from outside Compose.
// The proxy replaces forwarded headers and terminates TLS.
func (c config) proxy(site http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !c.staging {
			if r.Host != "localhost:8080" && r.Host != "127.0.0.1:8080" {
				http.Error(w, "403", 403)
				return
			}
		} else if !(r.Method == "GET" && r.Host == "127.0.0.1:8080" && (r.URL.Path == "/healthz" || r.URL.Path == "/readyz")) {
			if r.Host != c.host || r.Header.Get("X-Forwarded-Proto") != "https" {
				http.Error(w, "403", 403)
				return
			}
			ip := net.ParseIP(strings.TrimSpace(r.Header.Get("X-Forwarded-For")))
			if ip == nil {
				http.Error(w, "403", 403)
				return
			}
			r.RemoteAddr = net.JoinHostPort(ip.String(), "0")
			r.TLS = &tls.ConnectionState{}
		}
		site.ServeHTTP(w, r)
	})
}
