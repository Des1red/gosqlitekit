package logs

import (
	"fmt"

	"github.com/Des1red/clihelp/box"

	"github.com/Des1red/gosqlitekit/internal/schema"
)

func addMigrations(
	b *box.Box,
	files []schema.Result,
) (applied, columns int) {
	b.Divider()

	for _, file := range files {
		status := "SKIP"

		if file.Applied {
			applied++
			status = "APPLY"

			if file.AddedColumns > 0 {
				columns += file.AddedColumns

				status = fmt.Sprintf(
					"ALTER +%d",
					file.AddedColumns,
				)
			}
		}

		b.Row(status, clean(file.Name))
	}

	return applied, columns
}
