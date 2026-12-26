package logs

import (
	"bytes"
	"strings"
	"testing"

	"github.com/Des1red/gosqlitekit/internal/models"
	"github.com/Des1red/gosqlitekit/internal/schema"
)

func TestOutput(t *testing.T) {
	var out bytes.Buffer

	cfg := models.ConfigDefaults

	cfg.Output = &out
	cfg.AutoAddColumns = true

	files := []schema.Result{
		{
			Name:    "001.sql",
			Applied: true,
		},
		{
			Name:         "002.sql",
			Applied:      true,
			AddedColumns: 2,
		},
		{
			Name: "003.sql",
		},
	}

	Ready(cfg, "app.db?token=private", files)

	for _, want := range []string{
		"app.db",
		"APPLY",
		"ALTER +2",
		"SKIP",
		"[SUCCESS]",
		"applied=2 skipped=1 columns_added=2",
	} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf(
				"missing %q in %s",
				want,
				out.String(),
			)
		}
	}

	if strings.Contains(out.String(), "private") ||
		strings.Contains(out.String(), "\x1b") {

		t.Fatal(
			"unexpected query parameters or ANSI output",
		)
	}

	out.Reset()

	Failed(cfg, "migrate")

	if !strings.Contains(out.String(), "[ERROR]") ||
		strings.Contains(out.String(), "[SUCCESS]") {

		t.Fatal(out.String())
	}

	out.Reset()

	cfg.Silent = true

	Ready(cfg, "app.db", files)
	Failed(cfg, "open")

	if out.Len() != 0 {
		t.Fatal("silent mode produced output")
	}
}
