package client

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"
)

func TestAutoMigrateDoesNotDropColumnsByDefault(t *testing.T) {
	path := filepath.Join(t.TempDir(), "migration.db")
	config := Config{Type: "sqlite3", Path: path}
	db, err := NewDataBaseClient(config)
	if err != nil {
		t.Fatalf("create database: %v", err)
	}
	if _, err := db.ExecContext(t.Context(), "ALTER TABLE admins ADD COLUMN legacy_value TEXT"); err != nil {
		_ = db.Close()
		t.Fatalf("add legacy column: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close database: %v", err)
	}

	db, err = NewDataBaseClient(config)
	if err != nil {
		t.Fatalf("migrate with safe defaults: %v", err)
	}
	if !hasColumn(t, db, "admins", "legacy_value") {
		_ = db.Close()
		t.Fatal("safe auto-migration dropped a column")
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close database: %v", err)
	}

	config.AutoMigrateDrop = true
	db, err = NewDataBaseClient(config)
	if err != nil {
		t.Fatalf("migrate with destructive option: %v", err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("close database: %v", err)
		}
	})
	if hasColumn(t, db, "admins", "legacy_value") {
		t.Fatal("destructive auto-migration did not drop the legacy column")
	}
}

// TestAutoMigrateKeepsRemovedColumnsOfRebuiltTable covers a renamed field and a
// removed one in the same release: SQLite rebuilds the table to add the new
// column.
func TestAutoMigrateKeepsRemovedColumnsOfRebuiltTable(t *testing.T) {
	config := Config{Type: "sqlite3", Path: filepath.Join(t.TempDir(), "migration.db")}
	db, err := NewDataBaseClient(config)
	if err != nil {
		t.Fatalf("create database: %v", err)
	}
	if _, err := db.Admin.Create().SetUsername("before").SetPassword("x").SetNickname("vip").Save(t.Context()); err != nil {
		t.Fatalf("create admin: %v", err)
	}
	for _, stmt := range []string{
		"ALTER TABLE admins RENAME COLUMN nickname TO old_nickname",
		"ALTER TABLE admins RENAME COLUMN password TO old_password", // NOT NULL without a default
		"ALTER TABLE admins ADD COLUMN password TEXT NOT NULL DEFAULT ''",
		"CREATE INDEX admins_old_nickname ON admins (old_nickname)",
	} {
		if _, err := db.ExecContext(t.Context(), stmt); err != nil {
			t.Fatalf("%s: %v", stmt, err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close database: %v", err)
	}

	for range 2 { // a later start changes nothing
		db, err = NewDataBaseClient(config)
		if err != nil {
			t.Fatalf("migrate: %v", err)
		}
		if !hasColumn(t, db, "admins", "nickname") {
			t.Fatal("the new column is missing")
		}
		for query, want := range map[string]int{
			"SELECT COUNT(*) FROM admins WHERE username = 'before' AND old_nickname = 'vip' AND old_password = 'x'": 1,
			"SELECT COUNT(*) FROM sqlite_master WHERE type = 'index' AND name = 'admins_old_nickname'":              1,
		} {
			if got := queryInt(t, db, query); got != want {
				t.Errorf("%s = %d, want %d", query, got, want)
			}
		}
		if err := db.Close(); err != nil {
			t.Fatalf("close database: %v", err)
		}
	}

	db, err = NewDataBaseClient(config)
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := db.Admin.Create().SetUsername("after").SetPassword("y").Save(t.Context()); err != nil {
		t.Errorf("create admin after the migration: %v", err)
	}
}

func TestNewDataBaseClientCreatesSQLiteDir(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "nested", "db")
	dsn := "file:" + filepath.Join(dir, "app.db") + "?cache=shared&mode=rwc"
	db, err := NewDataBaseClient(Config{Type: "sqlite3", Path: dsn})
	if err != nil {
		t.Fatalf("NewDataBaseClient() error = %v", err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("close database: %v", err)
		}
	})
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		t.Fatalf("expected directory %s to be created, err=%v", dir, err)
	}
}

func TestNewDataBaseClientClosesOnSchemaError(t *testing.T) {
	db, err := NewDataBaseClient(Config{Type: "sqlite3", Path: t.TempDir()})
	if err == nil {
		_ = db.Close()
		t.Fatal("expected Schema.Create error when sqlite path is a directory")
	}
}

func queryInt(t *testing.T, db interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, query string) int {
	t.Helper()
	rows, err := db.QueryContext(t.Context(), query)
	if err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	defer func() {
		if err := rows.Close(); err != nil {
			t.Errorf("close rows: %v", err)
		}
	}()
	var n int
	if rows.Next() {
		if err := rows.Scan(&n); err != nil {
			t.Fatalf("%s: %v", query, err)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return n
}

func hasColumn(t *testing.T, db interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, table, column string) bool {
	t.Helper()
	rows, err := db.QueryContext(t.Context(), "PRAGMA table_info("+table+")")
	if err != nil {
		t.Fatalf("inspect table: %v", err)
	}
	defer func() {
		if err := rows.Close(); err != nil {
			t.Errorf("close table info rows: %v", err)
		}
	}()
	for rows.Next() {
		var cid int
		var name, kind string
		var notNull, primaryKey int
		var defaultValue any
		if err := rows.Scan(&cid, &name, &kind, &notNull, &defaultValue, &primaryKey); err != nil {
			t.Fatalf("scan table info: %v", err)
		}
		if name == column {
			return true
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate table info: %v", err)
	}
	return false
}
