package db

import (
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"strings"

	"github.com/Des1red/gosqlitekit/internal/models"

	_ "github.com/mattn/go-sqlite3"
)

var DB *sql.DB

func Open(path string, cfg models.Config) error {
	name, query, _ := strings.Cut(path, "?")

	if name == "" || strings.ContainsRune(path, '\x00') {
		return fmt.Errorf(
			"sqlitekit: invalid database path",
		)
	}

	params, err := url.ParseQuery(query)
	if err != nil {
		return fmt.Errorf(
			"sqlitekit: invalid database options",
		)
	}

	if cfg.ForeignKeys {
		params.Del("_fk")
		params.Set("_foreign_keys", "on")
	}

	params.Del("_timeout")
	params.Set("_busy_timeout", "5000")

	if cfg.WAL {
		params.Del("_journal")
		params.Del("_journal_mode")
	}

	pool, err := sql.Open(
		"sqlite3",
		name+"?"+params.Encode(),
	)
	if err != nil {
		return fmt.Errorf(
			"sqlitekit: open database: %w",
			err,
		)
	}

	pool.SetMaxOpenConns(cfg.MaxOpenConns)
	pool.SetMaxIdleConns(cfg.MaxIdleConns)

	if err := prepareDatabase(pool, cfg.WAL); err != nil {
		_ = pool.Close()
		return err
	}

	DB = pool

	return nil
}

func prepareDatabase(pool *sql.DB, wal bool) error {
	var seq int
	var name, path string

	err := pool.QueryRow("PRAGMA database_list").Scan(
		&seq,
		&name,
		&path,
	)
	if err != nil {
		return fmt.Errorf("sqlitekit: inspect database: %w", err)
	}

	if seq != 0 || name != "main" {
		return fmt.Errorf("sqlitekit: expected the main database")
	}

	// SQLite reports an empty filename for in-memory databases.
	if path == "" {
		return nil
	}

	info, err := os.Lstat(path)
	if err != nil {
		return fmt.Errorf("sqlitekit: inspect database file: %w", err)
	}

	if !info.Mode().IsRegular() {
		return fmt.Errorf("sqlitekit: expected a regular database file")
	}

	if err := os.Chmod(path, 0o600); err != nil {
		return fmt.Errorf("sqlitekit: set database permissions: %w", err)
	}

	if wal {
		var mode string

		if err := pool.QueryRow(
			"PRAGMA journal_mode = WAL",
		).Scan(&mode); err != nil {
			return fmt.Errorf("sqlitekit: enable WAL: %w", err)
		}

		if mode != "wal" {
			return fmt.Errorf("sqlitekit: requested WAL, got %s", mode)
		}
	}

	return nil
}
