// Command server runs the Amigo locally or behind the staging proxy.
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
	"github.com/Xe/amigo/internal/migrations"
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
	return application(db, config{seed: seed})
}
func application(db *gorm.DB, c config) (*core.App, error) {
	steps := []func(*gorm.DB) error{core.Migrate, platform.Migrate}
	if c.staging {
		steps = []func(*gorm.DB) error{migrations.Check}
	} else if c.seed {
		steps = append(steps, platform.Seed, registry.Seed)
	}
	for _, step := range steps {
		if err := step(db); err != nil {
			return nil, err
		}
	}
	a := &core.App{OutboxWake: make(chan struct{}, 1), Mux: http.NewServeMux(), DB: db}
	if c.staging {
		if err := platform.RegisterStaging(a, c.key, c.account, c.token, c.service); err != nil {
			return nil, err
		}
	} else {
		platform.Register(a)
	}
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
		slog.Error("server stopped", "reason", err)
		os.Exit(1)
	}
}
func run() error {
	c, err := settings(flag.Args())
	if err != nil {
		return err
	}
	if c.staging {
		slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	}
	db, err := core.Open(c.driver, c.dsn)
	if err != nil {
		return errors.New("database unavailable")
	}
	pool, _ := db.DB()
	defer pool.Close()
	if c.staging {
		// Peat sleeps only after the last database session closes.
		pool.SetConnMaxIdleTime(time.Minute)
	}
	if c.migrate {
		if migrations.Apply(db) != nil {
			return errors.New("schema migration failed")
		}
		slog.Info("schema ready")
		return nil
	}
	if err = db.Use(prometheus.New(prometheus.Config{DBName: "amigo", RefreshInterval: 10})); err != nil {
		return err
	}
	a, err := application(db, c)
	if err != nil {
		return errors.New("database initialization failed")
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	done := make(chan struct{})
	go func() { defer close(done); registry.Run(ctx, db, a.OutboxWake) }()
	site := a.Handler()
	servers := []*http.Server{
		{Addr: c.addr, Handler: c.proxy(site)},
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
	slog.Info("Amigo listening", "address", c.addr)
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
