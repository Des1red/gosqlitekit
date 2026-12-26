package db

import (
	"context"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/Des1red/gosqlitekit/internal/models"
	"github.com/mattn/go-sqlite3"
)

func TestOpenPool(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pool test.db")

	uri := (&url.URL{
		Scheme: "file",
		Path:   filepath.ToSlash(path),
	}).String()

	cfg := models.ConfigDefaults
	cfg.MaxOpenConns = 2

	previous := DB

	if err := Open(
		uri+"?_fk=off&_timeout=1&_journal=delete",
		cfg,
	); err != nil {
		t.Fatal(err)
	}

	pool := DB

	defer func() {
		_ = pool.Close()
		DB = previous
	}()

	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}

	if runtime.GOOS != "windows" &&
		info.Mode().Perm() != 0o600 {

		t.Fatalf(
			"database permissions: %o",
			info.Mode().Perm(),
		)
	}

	_, err = pool.Exec(`
		CREATE TABLE parent (
			id INTEGER PRIMARY KEY
		);

		CREATE TABLE child (
			parent_id INTEGER REFERENCES parent(id)
		);
	`)

	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(
		context.Background(),
		5*time.Second,
	)
	defer cancel()

	// Keep the first connection busy.
	first, err := pool.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()

	// Force subsequent connections to be replaced.
	pool.SetMaxIdleConns(0)

	for i := 0; i < 2; i++ {
		var timeout int
		var mode string

		err := pool.QueryRowContext(ctx, `
			SELECT timeout, journal_mode
			FROM pragma_busy_timeout, pragma_journal_mode
		`).Scan(&timeout, &mode)

		if err != nil {
			t.Fatal(err)
		}

		if timeout != 5000 || mode != "wal" {
			t.Fatalf(
				"timeout=%d mode=%s",
				timeout,
				mode,
			)
		}

		_, err = pool.ExecContext(
			ctx,
			"INSERT INTO child VALUES (42)",
		)

		var sqliteErr sqlite3.Error

		if !errors.As(err, &sqliteErr) ||
			sqliteErr.ExtendedCode != sqlite3.ErrConstraintForeignKey {

			t.Fatalf(
				"expected foreign key rejection, got %v",
				err,
			)
		}
	}
}

func TestOpenFailureKeepsPreviousDB(t *testing.T) {
	previous := DB

	if err := Open(":memory:", models.ConfigDefaults); err != nil {
		t.Fatal(err)
	}

	pool := DB

	defer func() {
		_ = pool.Close()
		DB = previous
	}()

	badPath := filepath.Join(
		t.TempDir(),
		"missing",
		"test.db",
	)

	if err := Open(badPath, models.ConfigDefaults); err == nil {
		t.Fatal("expected open to fail")
	}

	if DB != pool {
		t.Fatal("failed open replaced the working pool")
	}

	if err := pool.Ping(); err != nil {
		t.Fatal(err)
	}
}
