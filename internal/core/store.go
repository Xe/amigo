package core

import (
	"fmt"
	"github.com/ncruces/go-sqlite3/gormlite"
	sg "github.com/orandin/slog-gorm"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"strings"
)

func Open(driver, dsn string) (*gorm.DB, error) {
	var d gorm.Dialector
	switch driver {
	case "sqlite":
		if !strings.HasPrefix(dsn, "file:") {
			dsn = "file:" + dsn
		}
		sep := "?"
		if strings.Contains(dsn, "?") {
			sep = "&"
		}
		d = gormlite.Open(dsn + sep + "_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)")
	case "postgres":
		d = postgres.Open(dsn)
	default:
		return nil, fmt.Errorf("unknown driver")
	}
	db, err := gorm.Open(d, &gorm.Config{Logger: sg.New(sg.WithIgnoreTrace()), DisableAutomaticPing: true})
	if err != nil {
		return nil, err
	}
	pool, err := db.DB()
	if err != nil {
		return nil, err
	}
	if driver == "sqlite" {
		pool.SetMaxOpenConns(1)
	}
	return db, pool.Ping()
}
func Migrate(db *gorm.DB) error {
	return db.AutoMigrate(&User{}, &Profile{}, &Group{}, &GroupMember{}, &Event{}, &Participant{}, &Wish{}, &Post{}, &Heart{}, &Comment{}, &Purchase{}, &Outbox{})
}
