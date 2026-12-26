package sqlitekit

import (
	"fmt"
	"io/fs"
	"os"

	"github.com/Des1red/gosqlitekit/internal/db"
	"github.com/Des1red/gosqlitekit/internal/logs"
	"github.com/Des1red/gosqlitekit/internal/models"
	"github.com/Des1red/gosqlitekit/internal/schema"
)

func Initialize(
	dbPath string,
	schemaDir string,
) error {
	return initialize(
		dbPath,
		os.DirFS(schemaDir),
		false,
	)
}

func InitializeEmbedded(
	dbPath string,
	migrations fs.FS,
) error {
	return initialize(
		dbPath,
		migrations,
		true,
	)
}

func initialize(
	path string,
	files fs.FS,
	embedded bool,
) error {
	cfg := models.GetConfig()

	list, err := schema.Read(files, embedded)
	if err != nil {
		logs.Failed(cfg, "read")
		return err
	}

	previous := db.DB

	if err := db.Open(path, cfg); err != nil {
		logs.Failed(cfg, "open")
		return err
	}

	results, err := schema.Apply(
		db.DB,
		list,
		cfg.AutoAddColumns,
	)

	if err != nil {
		_ = db.DB.Close()

		db.DB = previous

		logs.Failed(cfg, "migrate")

		return fmt.Errorf(
			"sqlitekit: migrate: %w",
			err,
		)
	}

	models.LockConfig()

	logs.Ready(cfg, path, results)

	return nil
}
