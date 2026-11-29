package testutil

import (
	"fmt"
	"sync/atomic"
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/yannick2009/yily/internal/adapter"
	"gorm.io/gorm"
)

// dbCounter makes the DSN unique per call, so two NewDB calls inside the same
// test never share state either.
var dbCounter atomic.Uint64

// NewDB returns an isolated in-memory SQLite database with the production
// schema. The DSN is unique per call and foreign keys are enabled, so tests
// can run in parallel without interfering with each other.
func NewDB(t *testing.T) *gorm.DB {
	t.Helper()

	dsn := fmt.Sprintf(
		"file:test_db_%d?mode=memory&cache=shared&_pragma=foreign_keys(1)",
		dbCounter.Add(1),
	)

	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{TranslateError: true})
	if err != nil {
		t.Fatalf("testutil: open database: %v", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("testutil: get underlying sql.DB: %v", err)
	}
	// A single connection keeps the shared-cache in-memory database alive and
	// guarantees every statement sees the same data.
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() {
		if err := sqlDB.Close(); err != nil {
			t.Errorf("testutil: close database: %v", err)
		}
	})

	if err := adapter.Migrate(db); err != nil {
		t.Fatalf("testutil: migrate schema: %v", err)
	}

	return db
}
