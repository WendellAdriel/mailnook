// Package store keeps Mailnook's messages in SQLite, in memory by default or
// in a file when the user asks to keep mail across restarts.
package store

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
)

// Open opens the database at path, creating its folder when needed, and runs
// the embedded migrations. An empty path opens an in-memory database that
// lives as long as the returned pool.
func Open(ctx context.Context, path string) (*db.DB, error) {
	url := "sqlite::memory:"
	if path != "" {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return nil, fmt.Errorf("store: creating the folder for %s: %w", path, err)
		}
		url = "sqlite://" + filepath.ToSlash(path)
	}

	conn, err := db.Open(db.Config{URL: url, Name: "mailnook"}, sqlite.Driver)
	if err != nil {
		return nil, fmt.Errorf("store: opening %s: %w", url, err)
	}
	if _, err := (db.Migrator{DB: conn, Migrations: migrations}).Migrate(ctx); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("store: migrating %s: %w", url, err)
	}

	return conn, nil
}
