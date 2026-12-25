package migrations_test

import (
	"errors"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Xe/amigo/internal/core"
	"github.com/Xe/amigo/internal/migrations"
	"github.com/Xe/amigo/internal/platform"
	"github.com/Xe/amigo/internal/registry"
	"github.com/wader/gormstore/v2"
	"gorm.io/gorm"
)

func require(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func connect(t *testing.T, driver, dsn string) *gorm.DB {
	t.Helper()
	db, err := core.Open(driver, dsn)
	require(t, err)
	pool, err := db.DB()
	require(t, err)
	t.Cleanup(func() { pool.Close() })
	return db
}

func TestRejectSQLite(t *testing.T) {
	db := connect(t, "sqlite", filepath.Join(t.TempDir(), "test.db"))
	if migrations.Apply(db) == nil || migrations.Check(db) == nil {
		t.Fatal("expected PostgreSQL-only migrations")
	}
}

// Restrict every connection to a fresh namespace, including concurrent callers.
func isolated(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := os.Getenv("TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("set TEST_POSTGRES_DSN to a disposable PostgreSQL database")
	}
	base := connect(t, "postgres", dsn)
	schema := "test_" + strings.ReplaceAll(core.ID(), "-", "")
	require(t, base.Exec("CREATE SCHEMA "+schema).Error)
	t.Cleanup(func() {
		if err := base.Exec("DROP SCHEMA " + schema + " CASCADE").Error; err != nil {
			t.Error(err)
		}
	})
	if strings.HasPrefix(dsn, "postgres://") || strings.HasPrefix(dsn, "postgresql://") {
		u, err := url.Parse(dsn)
		require(t, err)
		q := u.Query()
		q.Set("search_path", schema)
		u.RawQuery = q.Encode()
		dsn = u.String()
	} else {
		dsn += " search_path=" + schema
	}
	return connect(t, "postgres", dsn)
}

func TestPostgresApply(t *testing.T) {
	db := isolated(t)
	if migrations.Check(db) == nil {
		t.Fatal("empty schema reported ready")
	}
	results := make(chan error, 2)
	for range 2 {
		go func() { results <- migrations.Apply(db) }()
	}
	require(t, errors.Join(<-results, <-results))
	require(t, migrations.Check(db))
	require(t, platform.Seed(db))
	require(t, registry.Seed(db))
	buyer := registry.Service{DB: db, Viewer: "xe"}
	require(t, buyer.Purchase("mug"))
	require(t, buyer.Heart("mug", true))
	require(t, buyer.Comment("mug", "Green?"))
	owner := registry.Service{DB: db, Viewer: "marina"}
	require(t, owner.Withdraw("mug"))
	cards, _, err := buyer.List("christmas", "purchases", "", 1)
	require(t, err)
	if len(cards) != 1 || cards[0].State != "bought" {
		t.Fatal("buyer history missing")
	}
	require(t, buyer.Undo("mug", cards[0].PurchaseID))
	st := gormstore.NewOptions(db, gormstore.Options{SkipCreateTable: true}, []byte(core.ID()))
	req := httptest.NewRequest("GET", "/", nil)
	session, err := st.New(req, "amigo")
	require(t, err)
	session.Values["demo"] = "test"
	rec := httptest.NewRecorder()
	require(t, session.Save(req, rec))
	next := httptest.NewRequest("GET", "/", nil)
	next.AddCookie(rec.Result().Cookies()[0])
	loaded, err := st.Get(next, "amigo")
	require(t, err)
	if loaded.Values["demo"] != "test" {
		t.Fatal("session did not persist")
	}
	require(t, migrations.Apply(db))

	for _, tt := range []struct{ name, statement string }{
		{"checksum", "UPDATE schema_migrations SET checksum = 'wrong'"},
		{"future", "INSERT INTO schema_migrations (version, checksum) VALUES (99999,'unknown')"},
		{"missing", "DELETE FROM schema_migrations"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			tx := db.Begin()
			require(t, tx.Error)
			defer tx.Rollback()
			require(t, tx.Exec(tt.statement).Error)
			if migrations.Check(tx) == nil || migrations.Apply(tx) == nil {
				t.Fatal("invalid revision history accepted")
			}
		})
	}
}

func TestPostgresRollback(t *testing.T) {
	db := isolated(t)
	require(t, db.Exec("CREATE TABLE purchases (id text)").Error)
	if migrations.Apply(db) == nil {
		t.Fatal("adopted existing unversioned schema")
	}
	if db.Migrator().HasTable("users") || db.Migrator().HasTable("schema_migrations") {
		t.Fatal("partial commit")
	}
}
