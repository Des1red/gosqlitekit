package schema

import (
	"database/sql"
	"fmt"
	"strings"
)

type plan struct {
	file   FileState
	fresh  bool
	from   int
	alter  []Statement
	edited []Statement
}

type Result struct {
	Name         string
	Applied      bool
	AddedColumns int
}

func (p plan) changed() bool {
	return p.fresh ||
		len(p.alter) > 0 ||
		p.from < len(p.file.Statements)
}

func Apply(
	pool *sql.DB,
	files []FileState,
	auto bool,
) ([]Result, error) {
	tx, err := pool.Begin()
	if err != nil {
		return nil, err
	}

	defer tx.Rollback()

	if err := syncSchemaVersionMeta(tx); err != nil {
		return nil, err
	}

	var missing int

	err = tx.QueryRow(`
		SELECT count(*)
		FROM schema_migration_files
	`).Scan(&missing)

	if err != nil {
		return nil, err
	}

	plans := make([]plan, len(files))

	// Validate all recorded migrations.
	for i, file := range files {
		p, err := prepare(tx, file, auto)
		if err != nil {
			return nil, fmt.Errorf(
				"%s: %w",
				file.Name,
				err,
			)
		}

		if !p.fresh {
			missing--
		}

		plans[i] = p
	}

	if missing != 0 {
		return nil, fmt.Errorf(
			"missing or renamed migration files: %d",
			missing,
		)
	}

	// Execute the validated migration plan.
	for _, p := range plans {
		if !p.changed() {
			continue
		}

		if err := p.run(tx); err != nil {
			return nil, fmt.Errorf(
				"%s: %w",
				p.file.Name,
				err,
			)
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	// Build results after a successful commit.
	results := make([]Result, len(plans))

	for i, p := range plans {
		results[i] = Result{
			Name:         p.file.Name,
			Applied:      p.changed(),
			AddedColumns: len(p.alter),
		}
	}

	return results, nil
}

func prepare(
	tx *sql.Tx,
	file FileState,
	auto bool,
) (plan, error) {
	p := plan{file: file}

	prev, err := getStoredFile(tx, file.Name)
	if err != nil {
		return p, err
	}

	p.fresh = prev == nil

	if auto {
		for i, stmt := range file.Statements {
			if !p.fresh && i < prev.StmtCount {
				continue
			}

			table := parseCreate(stmt.SQL)

			if table != nil {
				if err := checkTable(tx, table, true); err != nil {
					return p, err
				}
			}
		}
	}

	if p.fresh {
		return p, nil
	}

	old, err := getStoredStatements(tx, file.Name)
	if err != nil {
		return p, err
	}

	p.from = len(old)

	if len(old) != prev.StmtCount ||
		len(file.Statements) < len(old) {

		return p, fmt.Errorf(
			"missing migration statements",
		)
	}

	norms := make([]string, len(old))

	for i, stored := range old {
		norms[i] = normalizeSQL(stored.StmtSQL)

		if stored.StmtIndex != i ||
			stored.StmtHash != hashText(norms[i]) {

			return p, fmt.Errorf(
				"invalid history at statement %d",
				i,
			)
		}

		next := file.Statements[i]

		if canonical(stored.StmtSQL) == canonical(next.SQL) {
			continue
		}

		if !auto {
			return p, fmt.Errorf(
				"statement %d was modified after being applied",
				i,
			)
		}

		adds, err := additions(
			tx,
			stored.StmtSQL,
			next.SQL,
		)

		if err != nil {
			return p, fmt.Errorf(
				"statement %d: %w",
				i,
				err,
			)
		}

		for _, query := range adds {
			p.alter = append(p.alter, Statement{
				Index: i,
				SQL:   query,
			})
		}

		p.edited = append(p.edited, next)
	}

	if prev.Checksum != hashText(strings.Join(norms, ";\n")) {
		return p, fmt.Errorf(
			"invalid migration checksum",
		)
	}

	return p, nil
}

func (p plan) run(tx *sql.Tx) error {
	file := p.file

	if err := execStatements(
		tx,
		file.Name,
		p.alter,
	); err != nil {
		return err
	}

	tail := file.Statements[p.from:]

	if err := execStatements(
		tx,
		file.Name,
		tail,
	); err != nil {
		return err
	}

	if p.fresh {
		if err := insertFileMetadata(tx, file); err != nil {
			return err
		}
	} else {
		if err := updateFileMetadata(tx, file); err != nil {
			return err
		}
	}

	for _, stmt := range p.edited {
		_, err := tx.Exec(`
			UPDATE schema_migration_statements
			SET stmt_sql = ?,
			    stmt_hash = ?
			WHERE file_name = ?
			AND stmt_index = ?
		`,
			stmt.SQL,
			stmt.Hash,
			file.Name,
			stmt.Index,
		)

		if err != nil {
			return err
		}
	}

	return insertStatementMetadata(
		tx,
		file.Name,
		tail,
	)
}
