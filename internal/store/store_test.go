package store_test

import (
	"os"
	"path/filepath"
	"testing"

	"go.laravel.com/db"

	"github.com/WendellAdriel/mailnook/internal/store"
)

func TestDiskDatabaseKeepsRowsAcrossRestarts(t *testing.T) {
	// The storage setting is a folder, which may already exist or not.
	path := filepath.Join(t.TempDir(), "nested")
	if err := os.MkdirAll(path, 0o700); err != nil {
		t.Fatal(err)
	}

	conn, err := store.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	ctx := conn.Context(t.Context())
	if _, err := db.Exec(ctx, "create table notes (body text not null)"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, "insert into notes (body) values (?)", "kept"); err != nil {
		t.Fatal(err)
	}
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := store.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = reopened.Close() })

	got, err := db.SelectOne[string](reopened.Context(t.Context()), "select body from notes")
	if err != nil {
		t.Fatal(err)
	}
	if got != "kept" {
		t.Errorf("body = %q, want %q", got, "kept")
	}
}

func TestMemoryDatabaseKeepsRowsAcrossQueries(t *testing.T) {
	conn, err := store.Open(t.Context(), "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	ctx := conn.Context(t.Context())

	if _, err := db.Exec(ctx, "create table notes (body text not null)"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, "insert into notes (body) values (?)", "kept"); err != nil {
		t.Fatal(err)
	}

	got, err := db.SelectOne[string](ctx, "select body from notes")
	if err != nil {
		t.Fatal(err)
	}
	if got != "kept" {
		t.Errorf("body = %q, want %q", got, "kept")
	}
}
