package testutil

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/yannick2009/yily/internal/domain/model"
	"gorm.io/gorm"
)

func Test_NewDB_IsolatesDatabases(t *testing.T) {
	t.Parallel()

	a := NewDB(t)
	b := NewDB(t)

	require.True(t, a.Migrator().HasTable(&model.User{}), "NewDB must run the production migrations")

	require.NoError(t, a.Exec("CREATE TABLE tmp_marker (x INTEGER)").Error)
	require.False(t, b.Migrator().HasTable("tmp_marker"), "two NewDB calls must not share a database")
}

func Test_NewDB_EnablesForeignKeys(t *testing.T) {
	t.Parallel()

	db := NewDB(t)

	var enabled int
	require.NoError(t, db.Raw("PRAGMA foreign_keys").Scan(&enabled).Error)
	require.Equal(t, 1, enabled)

	err := db.Exec(
		"INSERT INTO variables (id, name, environment_id) VALUES (?, ?, ?)",
		"VAR_000000000001", "ORPHAN", "ENV_doesnotexist",
	).Error
	require.ErrorContains(t, err, "foreign key", "an orphan variable must be rejected by the foreign key")
}

func Test_NewDB_TranslatesDuplicateKeys(t *testing.T) {
	t.Parallel()

	db := NewDB(t)

	first := &model.User{Name: "Admin", Email: "admin@example.com", PasswordHash: "hash"}
	require.NoError(t, db.Create(first).Error)

	duplicate := &model.User{Name: "Other", Email: "admin@example.com", PasswordHash: "hash"}
	require.ErrorIs(t, db.Create(duplicate).Error, gorm.ErrDuplicatedKey, "TranslateError must map SQLite unique violations")
}
