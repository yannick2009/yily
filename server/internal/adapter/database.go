package adapter

import (
	"errors"
	"os"

	"github.com/glebarez/sqlite"
	"github.com/yannick2009/yily/internal/domain/model"
	"gorm.io/gorm"
)

const (
	DatabaseFile = "instance/database.db" // DatabaseFile is the name of the SQLite database file.
)

var (
	ErrCreateInstanceDir = errors.New("failed to create or access instance directory")
	ErrDBFileNotFound    = errors.New("database file not found")
)

// NewDB initializes and returns a new GORM database connection using SQLite.
// It also performs automatic schema migration for the defined models.
// The database connection is configured to enable foreign key support, set a busy timeout, and use WAL mode for better concurrency.
func NewDB() *gorm.DB {
	if err := ensureDBFile(); err != nil {
		panic("failed to create database file")
	}

	db, err := gorm.Open(sqlite.Open(DatabaseFile+"?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_txlock=immediate"), &gorm.Config{
		TranslateError: true,
	})
	if err != nil {
		panic("failed to connect database")
	}

	// Migrate the schema
	if err := Migrate(db); err != nil {
		panic("failed to migrate database schema")
	}

	return db
}

// Migrate creates or updates the database schema for every persisted model.
// It is the single source of truth shared by the production database and the
// test harness, so keep the list in sync with any new domain model.
func Migrate(db *gorm.DB) error {
	return db.AutoMigrate(
		&model.User{},
		&model.Session{},
		&model.PersonalAccessToken{},
		&model.Project{},
		&model.Environment{},
		&model.Variable{},
		&model.VariableVersion{},
		&model.Tag{},
		&model.AuditEvent{},
	)
}

// ensureDBFile ensures the database file exists with 0600 permissions.
func ensureDBFile() error {
	err := os.MkdirAll("instance", 0o700) // Ensure the instance directory exists
	if err != nil {
		return errors.Join(ErrCreateInstanceDir, err)
	}

	f, err := os.OpenFile(DatabaseFile, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return errors.Join(ErrDBFileNotFound, err)
	}
	return f.Close()
}
