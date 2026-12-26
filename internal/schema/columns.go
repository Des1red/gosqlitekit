package schema

import (
	"database/sql"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// splitSQLStatements already removed comments outside quotes.
const quoted = `'(?:''|[^'])*'|"(?:""|[^"])*"|\[[^\]]*\]` +
	"|`(?:``|[^`])*`"

var (
	spaces = regexp.MustCompile(
		quoted + `|\s+`,
	)

	marks = regexp.MustCompile(
		quoted + `|[(),]`,
	)

	create = regexp.MustCompile(
		`(?is)^(CREATE TABLE (?:IF NOT EXISTS )?([a-z_]\w*)) ?\((.*)\)(.*)$`,
	)

	constraint = regexp.MustCompile(
		`(?i)^(CONSTRAINT|CHECK|FOREIGN|PRIMARY|UNIQUE)\b`,
	)

	column = regexp.MustCompile(
		`(?i)^[a-z_]\w* ` +
			`(?:INTEGER|INT|TEXT|REAL|NUMERIC|BLOB|BOOLEAN|DATE|DATETIME)` +
			`(?: (NOT NULL|NULL))?` +
			`(?: DEFAULT ('(?:''|[^'])*'|[-+]?\d+(?:\.\d+)?|NULL))?$`,
	)
)

type tableDef struct {
	header string
	name   string
	suffix string
	parts  []string
}

func canonical(s string) string {
	return spaces.ReplaceAllStringFunc(
		s,
		func(token string) string {
			if strings.ContainsRune(
				" \t\r\n\f",
				rune(token[0]),
			) {
				return " "
			}

			return token
		},
	)
}

func definitions(body string) []string {
	var parts []string

	start := 0
	depth := 0

	for _, pos := range marks.FindAllStringIndex(body, -1) {
		switch body[pos[0]] {
		case '(':
			depth++

		case ')':
			depth--

		case ',':
			if depth == 0 {
				parts = append(
					parts,
					strings.TrimSpace(body[start:pos[0]]),
				)

				start = pos[1]
			}
		}
	}

	return append(parts, strings.TrimSpace(body[start:]))
}

func parseCreate(s string) *tableDef {
	m := create.FindStringSubmatch(canonical(s))

	if m == nil {
		return nil
	}

	return &tableDef{
		header: m[1],
		name:   m[2],
		parts:  definitions(m[3]),
		suffix: m[4],
	}
}

func additions(
	tx *sql.Tx,
	old string,
	next string,
) ([]string, error) {
	a := parseCreate(old)
	b := parseCreate(next)

	if a == nil ||
		b == nil ||
		a.header != b.header ||
		a.suffix != b.suffix {

		return nil, fmt.Errorf(
			"only additions to an existing CREATE TABLE are supported",
		)
	}

	before := a.parts
	after := b.parts

	extra := len(after) - len(before)

	if extra <= 0 {
		return nil, fmt.Errorf(
			"expected additional columns in %s",
			a.name,
		)
	}

	i := 0

	for i < len(before) && before[i] == after[i] {
		i++
	}

	if !slices.Equal(before[i:], after[i+extra:]) ||
		(i < len(before) && !constraint.MatchString(before[i])) {

		return nil, fmt.Errorf(
			"append columns after existing columns and before table constraints",
		)
	}

	if err := checkTable(tx, a, false); err != nil {
		return nil, err
	}

	var out []string

	for _, def := range after[i : i+extra] {
		m := column.FindStringSubmatch(def)

		if m == nil ||
			(strings.EqualFold(m[1], "NOT NULL") &&
				(m[2] == "" || strings.EqualFold(m[2], "NULL"))) {

			return nil, fmt.Errorf(
				"unsupported column addition in %s",
				a.name,
			)
		}

		out = append(
			out,
			fmt.Sprintf(
				`ALTER TABLE main."%s" ADD COLUMN %s`,
				a.name,
				def,
			),
		)
	}

	// Validate the proposed definition using SQLite itself.
	test, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		return nil, err
	}
	defer test.Close()

	if _, err := test.Exec(next); err != nil {
		return nil, fmt.Errorf(
			"invalid CREATE TABLE: %w",
			err,
		)
	}

	return out, nil
}

func checkTable(
	tx *sql.Tx,
	expected *tableDef,
	allowMissing bool,
) error {
	var live string

	err := tx.QueryRow(`
		SELECT sql
		FROM main.sqlite_master
		WHERE type = 'table'
		AND name = ? COLLATE NOCASE
	`, expected.name).Scan(&live)

	if allowMissing && err == sql.ErrNoRows {
		return nil
	}

	if err != nil {
		return fmt.Errorf(
			"inspect %s: %w",
			expected.name,
			err,
		)
	}

	actual := parseCreate(live)

	if actual == nil ||
		actual.suffix != expected.suffix ||
		!slices.Equal(actual.parts, expected.parts) {

		return fmt.Errorf(
			"live schema for %s differs from the expected definition",
			expected.name,
		)
	}

	return nil
}
