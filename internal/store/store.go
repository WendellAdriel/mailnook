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

// FileName is the database file Mailnook keeps in the storage folder.
const FileName = "mailnook.sqlite"

// Open opens the database in folder, creating the folder when needed, and
// runs the embedded migrations. An empty folder opens an in-memory database
// that lives as long as the returned pool.
func Open(ctx context.Context, folder string) (*db.DB, error) {
	url := "sqlite::memory:"
	if folder != "" {
		if err := os.MkdirAll(folder, 0o700); err != nil {
			return nil, fmt.Errorf("store: creating the storage folder %s: %w", folder, err)
		}
		// With WAL, a normal sync can't corrupt the file, and saves no longer
		// wait on the disk. A power cut can lose the mail since the last
		// checkpoint, which a local inbox for tests can afford.
		url = "sqlite://" + filepath.ToSlash(filepath.Join(folder, FileName)) + "?_pragma=synchronous(normal)"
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
