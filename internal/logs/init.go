package logs

import (
	"io"
	"os"
	"strings"
	"unicode"

	"github.com/Des1red/clihelp/logger"

	"github.com/Des1red/gosqlitekit/internal/models"
	"github.com/Des1red/gosqlitekit/internal/schema"
)

func output(cfg models.Config) (io.Writer, *logger.Logger) {
	out := cfg.Output

	if out == nil {
		out = os.Stdout
	}

	color := false

	if f, ok := out.(*os.File); ok {
		info, err := f.Stat()

		color = err == nil &&
			info.Mode()&os.ModeCharDevice != 0
	}

	log := logger.New(logger.Options{
		Output: out,
		Color:  color,
	})

	return out, log
}

func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) {
			return ' '
		}

		return r
	}, s)
}

func Failed(cfg models.Config, stage string) {
	if cfg.Silent {
		return
	}

	_, log := output(cfg)

	_ = log.Error(
		"SQLite initialization failed",
		"stage", stage,
	)
}

func Ready(
	cfg models.Config,
	path string,
	files []schema.Result,
) {
	if cfg.Silent {
		return
	}

	out, log := output(cfg)

	b := databaseBox(cfg, path)

	applied, columns := addMigrations(b, files)

	if _, err := b.WriteTo(out); err != nil {
		_ = log.Warn(
			"Could not write SQLite startup report",
		)
	}

	_ = log.Success(
		"SQLite ready",
		"applied", applied,
		"skipped", len(files)-applied,
		"columns_added", columns,
	)
}
