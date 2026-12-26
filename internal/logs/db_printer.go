package logs

import (
	"strings"

	"github.com/Des1red/clihelp/box"

	"github.com/Des1red/gosqlitekit/internal/models"
)

func databaseBox(
	cfg models.Config,
	path string,
) *box.Box {
	name, _, _ := strings.Cut(path, "?")

	mode := "Strict"

	if cfg.AutoAddColumns {
		mode = "Auto-add columns"
	}

	return box.New("SQLite").
		Row("Database", clean(name)).
		Row("WAL requested", cfg.WAL).
		Row("Foreign keys", cfg.ForeignKeys).
		Row("Max open", cfg.MaxOpenConns).
		Row("Max idle", cfg.MaxIdleConns).
		Row("Mode", mode)
}
