package schema

import (
	"database/sql"
	"strings"
	"testing"
	"testing/fstest"

	_ "github.com/mattn/go-sqlite3"
)

func TestAutoAddColumns(t *testing.T) {
	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}

	defer db.Close()

	db.SetMaxOpenConns(1)

	const base = "CREATE TABLE IF NOT EXISTS users " +
		"(id INTEGER PRIMARY KEY, label TEXT, UNIQUE(label))"

	const other = "CREATE TABLE posts (id INTEGER)"

	apply := func(auto bool, users, posts string) error {
		files, err := Read(fstest.MapFS{
			"schema/001.sql": {
				Data: []byte(users),
			},
			"schema/002.sql": {
				Data: []byte(posts),
			},
		}, true)

		if err != nil {
			return err
		}
		_, err = Apply(db, files, auto)
		return err
	}

	if err := apply(false, base, other); err != nil {
		t.Fatal(err)
	}

	if _, err := db.Exec(
		"INSERT INTO users VALUES (1,'Alice')",
	); err != nil {
		t.Fatal(err)
	}

	add := func(def string) string {
		return strings.Replace(
			base,
			"UNIQUE",
			def+", UNIQUE",
			1,
		)
	}

	good := add(
		"bio TEXT, active INTEGER NOT NULL DEFAULT 1",
	)

	if apply(false, good, other) == nil {
		t.Fatal("strict mode allowed an edit")
	}

	for _, bad := range []string{
		add("role TEXT NOT NULL"),
		add("email TEXT UNIQUE"),
		add("when_added TEXT DEFAULT CURRENT_TIMESTAMP"),

		strings.Replace(
			good,
			"label TEXT",
			"label BLOB",
			1,
		),

		strings.Replace(
			good,
			"UNIQUE(label)",
			"UNIQUE(id)",
			1,
		),
	} {
		if apply(true, bad, other) == nil {
			t.Fatalf("accepted %s", bad)
		}
	}

	// Verify validation failures and execution rollback.
	for _, bad := range []string{
		"CREATE TABLE posts (id TEXT)",
		other + "; INSERT INTO missing VALUES (1)",
	} {
		if apply(true, good, bad) == nil {
			t.Fatal("accepted invalid second file")
		}

		var count int

		err := db.QueryRow(`
			SELECT count(*)
			FROM pragma_table_info('users')
		`).Scan(&count)

		if err != nil || count != 2 {
			t.Fatalf(
				"partial migration: columns=%d err=%v",
				count,
				err,
			)
		}
	}

	// Apply the addition and verify the updated history.
	for _, auto := range []bool{true, false} {
		if err := apply(auto, good, other); err != nil {
			t.Fatal(err)
		}
	}

	var name string

	err = db.QueryRow(`
		SELECT label
		FROM users
		WHERE id = 1
		AND bio IS NULL
		AND active = 1
	`).Scan(&name)

	if err != nil || name != "Alice" {
		t.Fatalf("row=%q err=%v", name, err)
	}
}
