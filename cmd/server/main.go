// Command server runs the loopback-only Amigo demo.
package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Xe/amigo/internal/core"
	"github.com/Xe/amigo/internal/platform"
	"github.com/Xe/amigo/internal/registry"
	"github.com/Xe/amigo/internal/web"
	"github.com/facebookgo/flagenv"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"gorm.io/gorm"
	"gorm.io/plugin/prometheus"
)

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
func setup(db *gorm.DB, seed bool) (*core.App, error) {
	steps := []func(*gorm.DB) error{core.Migrate, platform.Migrate}
	if seed {
		steps = append(steps, platform.Seed, registry.Seed)
	}
	for _, step := range steps {
		if err := step(db); err != nil {
			return nil, err
		}
	}
	a := &core.App{Mux: http.NewServeMux(), DB: db}
	platform.Register(a)
	web.Register(a)
	a.Mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })
	a.Mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		pool, _ := db.DB()
		if pool.PingContext(r.Context()) != nil {
			w.WriteHeader(503)
			return
		}
		w.WriteHeader(204)
	})
	return a, nil
}
func main() {
	flagenv.Parse()
	flag.Parse()
	if err := run(); err != nil {
		slog.Error("demo stopped", "reason", err)
		os.Exit(1)
	}
}
func run() error {
	for _, key := range []string{"APP_ENV", "AUTH_PROVIDER", "NOTIFICATION_PROVIDER"} {
		if env(key, "development") != "development" {
			return errors.New("only development mode is supported")
		}
	}
	db, err := core.Open(env("DATABASE_DRIVER", "sqlite"), env("DATABASE_DSN", "amigo.db"))
	if err != nil {
		return errors.New("database unavailable")
	}
	pool, _ := db.DB()
	defer pool.Close()
	if err = db.Use(prometheus.New(prometheus.Config{DBName: "amigo", RefreshInterval: 10})); err != nil {
		return err
	}
	a, err := setup(db, env("SEED_DEMO", "true") == "true")
	if err != nil {
		return errors.New("database initialization failed")
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	done := make(chan struct{})
	go func() { defer close(done); registry.Run(ctx, db) }()
	site := a.Handler()
	servers := []*http.Server{
		{Addr: "127.0.0.1:8080", Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Host != "localhost:8080" && r.Host != "127.0.0.1:8080" {
				http.Error(w, "403", 403)
				return
			}
			site.ServeHTTP(w, r)
		})},
		{Addr: "127.0.0.1:9090", Handler: promhttp.Handler()},
	}
	fail := make(chan error, len(servers))
	for _, s := range servers {
		s.ReadHeaderTimeout = 5 * time.Second
		s.ReadTimeout = 15 * time.Second
		s.WriteTimeout = 30 * time.Second
		s.IdleTimeout = time.Minute
		go func() { fail <- s.ListenAndServe() }()
	}
	slog.Info("Amigo development demo", "url", "http://127.0.0.1:8080")
	select {
	case <-ctx.Done():
	case err = <-fail:
		cancel()
	}
	timeout, stop := context.WithTimeout(context.Background(), 10*time.Second)
	defer stop()
	for _, s := range servers {
		err = errors.Join(err, s.Shutdown(timeout))
	}
	select {
	case <-done:
	case <-timeout.Done():
		return timeout.Err()
	}
	return err
}
