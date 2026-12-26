package schema

import (
	"fmt"
	"io/fs"
	"regexp"
	"strings"
)

var outsideTx = regexp.MustCompile(
	`(?i)^(BEGIN|END|COMMIT|ROLLBACK|SAVEPOINT|RELEASE|ATTACH|DETACH|VACUUM)\b`,
)

func Read(files fs.FS, embedded bool) ([]FileState, error) {
	if files == nil {
		return nil, fmt.Errorf("sqlitekit: nil migration filesystem")
	}

	entries, err := fs.ReadDir(files, ".")
	if err != nil {
		return nil, fmt.Errorf(
			"sqlitekit: read migrations: %w",
			err,
		)
	}

	var list []FileState
	nested := false

	for _, entry := range entries {
		if entry.IsDir() {
			if entry.Name() == "schema" {
				nested = true
			}

			continue
		}

		if !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}

		file, err := loadFileState(files, entry.Name())
		if err != nil {
			return nil, err
		}

		for _, stmt := range file.Statements {
			if strings.ContainsAny(stmt.SQL, "\x00\ufeff") ||
				outsideTx.MatchString(stmt.SQL) {

				return nil, fmt.Errorf(
					"sqlitekit: unsupported statement in %s at %d",
					file.Name,
					stmt.Index,
				)
			}
		}

		list = append(list, file)
	}

	if embedded && nested {
		if len(list) != 0 {
			return nil, fmt.Errorf(
				"sqlitekit: ambiguous migration roots, select one with fs.Sub",
			)
		}

		sub, err := fs.Sub(files, "schema")
		if err != nil {
			return nil, err
		}

		return Read(sub, false)
	}

	if len(list) == 0 {
		return nil, fmt.Errorf(
			"sqlitekit: no .sql migrations found",
		)
	}

	return list, nil
}
