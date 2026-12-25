// Package migrations manages PostgreSQL schema revisions for fresh deployments.
// Existing AutoMigrate databases cannot be adopted implicitly.
package migrations

import (
	"crypto/sha256"
	_ "embed"
	"errors"
	"fmt"

	"gorm.io/gorm"
)

//go:embed 001_initial.sql
var initial string

// Append new revisions only. The one-based position is the version.
var revisions = []string{initial}

type revision struct {
	Version  int
	Checksum string
}

func checksum(sql string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(sql)))
}

func current(db *gorm.DB) (int, error) {
	var applied []revision
	if err := db.Table("schema_migrations").Select("version, checksum").Order("version").Find(&applied).Error; err != nil {
		return 0, fmt.Errorf("read migration history: %w", err)
	}
	for i, row := range applied {
		if i >= len(revisions) || row.Version != i+1 {
			return 0, fmt.Errorf("unexpected migration version %d", row.Version)
		}
		if row.Checksum != checksum(revisions[i]) {
			return 0, fmt.Errorf("migration %d checksum mismatch", row.Version)
		}
	}
	return len(applied), nil
}

var errDialect = errors.New("migrations require PostgreSQL")

// Check validates the recorded version and checksums without changing the database.
func Check(db *gorm.DB) error {
	if db.Dialector.Name() != "postgres" {
		return errDialect
	}
	n, err := current(db)
	if err != nil {
		return err
	}
	if n != len(revisions) {
		return fmt.Errorf("schema version %d, need %d", n, len(revisions))
	}
	return nil
}

// Apply serializes concurrent installers and commits all pending revisions together.
func Apply(db *gorm.DB) error {
	if db.Dialector.Name() != "postgres" {
		return errDialect
	}
	return db.Transaction(func(tx *gorm.DB) error {
		// The transaction-scoped lock is released even if a statement fails.
		if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtext('amigo.schema_migrations'))").Error; err != nil {
			return fmt.Errorf("lock migrations: %w", err)
		}
		if err := tx.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (
 version integer PRIMARY KEY,
 checksum text NOT NULL,
 applied_at timestamptz NOT NULL DEFAULT now()
 )`).Error; err != nil {
			return fmt.Errorf("initialize migration history: %w", err)
		}
		n, err := current(tx)
		if err != nil {
			return err
		}
		for i := n; i < len(revisions); i++ {
			sql := revisions[i]
			if err := tx.Exec(sql).Error; err != nil {
				return fmt.Errorf("apply migration %d: %w", i+1, err)
			}
			if err := tx.Exec("INSERT INTO schema_migrations (version,checksum) VALUES (?,?)", i+1, checksum(sql)).Error; err != nil {
				return fmt.Errorf("record migration %d: %w", i+1, err)
			}
		}
		return nil
	})
}
