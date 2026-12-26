# sqlitekit

A lightweight SQLite initialization and migration library for Go.

Initialize SQLite databases, manage SQL migrations and automatically
apply supported schema additions.

Built around standard `database/sql` with `go-sqlite3`.

## Features

- SQLite connection initialization
- Configurable connection pooling
- WAL mode and foreign key enforcement
- Automatic database file permissions
- Ordered SQL migrations
- Transactional migration execution
- Per-file and per-statement migration tracking
- Append-only migration support
- Optional automatic column additions
- Migration history validation
- Filesystem and embedded migrations
- Dynamically sized terminal output
- Structured logging
- Custom output writers
- Silent mode

## Installation

```bash
go get github.com/Des1red/gosqlitekit/sqlitekit
```

### Requirements

- Go 1.24.9 or later for the upcoming version
- CGO enabled
- A C compiler

> [!NOTE]
> The latest tagged release, v1.1.2, requires Go 1.23.5 or later.
> Automatic column additions, DefaultConfig, batch-wide rollback
> and clihelp integration are currently unreleased.

## Usage

Create a migration file.

### `schema/001_users.sql`

```sql
CREATE TABLE IF NOT EXISTS users (
    id INTEGER PRIMARY KEY,
    name TEXT NOT NULL
);
```

### `main.go`

```go
package main

import (
	"fmt"
	"log"

	"github.com/Des1red/gosqlitekit/sqlitekit"
)

func main() {
	if err := sqlitekit.Initialize(
		"app.db",
		"schema",
	); err != nil {
		log.Fatal(err)
	}

	db := sqlitekit.DB()
	defer db.Close()

	var count int

	if err := db.QueryRow(
		"SELECT COUNT(*) FROM users",
	).Scan(&count); err != nil {
		log.Print(err)
		return
	}

	fmt.Println("Users:", count)
}
```

The database is created automatically if it does not exist.

Access the initialized database anywhere in your application.

```go
db := sqlitekit.DB()
```

## Configuration

sqlitekit provides sensible defaults.

| Option | Type | Default | Description |
|---|---|---|---|
| `WAL` | `bool` | `true` | Request write-ahead logging |
| `ForeignKeys` | `bool` | `true` | Enable foreign key enforcement |
| `MaxOpenConns` | `int` | `1` | Maximum open connections |
| `MaxIdleConns` | `int` | `1` | Maximum idle connections |
| `AutoAddColumns` | `bool` | `false` | Allow supported column additions |
| `Output` | `io.Writer` | `os.Stdout` | Logging destination |
| `Silent` | `bool` | `false` | Disable library output |

Additional defaults include a five-second busy timeout and
`0600` database file permissions on Unix-like systems.

### Custom configuration

Modify only the settings you need.

```go
cfg := sqlitekit.DefaultConfig()

cfg.MaxOpenConns = 5
cfg.MaxIdleConns = 2
cfg.AutoAddColumns = true

if err := sqlitekit.SetConfig(cfg); err != nil {
	log.Fatal(err)
}

if err := sqlitekit.Initialize(
	"app.db",
	"schema",
); err != nil {
	log.Fatal(err)
}
```

Configuration must be set before initialization.

Both connection limits must be positive, and `MaxIdleConns`
cannot exceed `MaxOpenConns`.

Initialize the database during application startup before starting
concurrent workers.

## Logging

sqlitekit uses [clihelp](https://github.com/Des1red/clihelp)
for terminal rendering and structured logging.

- Dynamically calculated box dimensions
- Automatic column alignment
- Unicode-aware text measurement
- Colored severity labels
- Migration status reporting
- Configurable output destination
- Optional silent mode

### Example output

```text
╭─────────────────────────────────╮
│             SQLite              │
├─────────────────────────────────┤
│ Database       app.db           │
│ WAL requested  true             │
│ Foreign keys   true             │
│ Max open       1                │
│ Max idle       1                │
│ Mode           Auto-add columns │
├─────────────────────────────────┤
│ ALTER +2       001_users.sql    │
╰─────────────────────────────────╯
[SUCCESS] SQLite ready applied=1 skipped=0 columns_added=2
```

The success message is emitted after the migration transaction
commits successfully.

### Migration statuses

| Status | Description |
|---|---|
| `APPLY` | New migration or appended statements executed |
| `SKIP` | Previously applied migration remains unchanged |
| `ALTER +N` | Automatically added N columns |

### Initialization errors

```text
[ERROR]   SQLite initialization failed stage=migrate
```

| Stage | Description |
|---|---|
| `read` | Migration discovery or parsing failed |
| `open` | Database connection or configuration failed |
| `migrate` | Migration validation or execution failed |

Detailed errors are returned to the calling application.

Database connection query parameters are excluded from the
startup report.

### Silent mode

Disable all library-generated output.

```go
cfg := sqlitekit.DefaultConfig()
cfg.Silent = true

if err := sqlitekit.SetConfig(cfg); err != nil {
	log.Fatal(err)
}
```

Silent mode preserves normal initialization behavior and error returns.

### Custom output

Redirect the startup report and log messages to another writer.

```go
cfg := sqlitekit.DefaultConfig()
cfg.Output = os.Stderr

if err := sqlitekit.SetConfig(cfg); err != nil {
	log.Fatal(err)
}
```

Any `io.Writer` is supported, including files and buffers.

### Terminal colors

Color output is automatically enabled for terminal-like destinations.

The logger respects the `NO_COLOR` environment variable and
`TERM=dumb`.

## Migrations

Place SQL migration files in a dedicated directory.

```text
schema/
├── 001_tokens.sql
├── 002_users.sql
├── 003_posts.sql
└── 004_comments.sql
```

Migrations execute in filename order.

sqlitekit tracks each migration file and its individual SQL statements
using checksums and stored migration metadata.

The updated migration engine validates recorded changes before
execution and commits the migration batch in a single transaction.

If execution fails, schema changes and migration metadata updates
are rolled back together.

### Strict mode

Strict mode is enabled by default.

Supported operations include:

- Adding new migration files
- Appending SQL statements to existing migration files
- Creating additional tables and indexes
- Writing explicit SQL migrations

Previously applied statements must remain unchanged.

Removing, modifying or reordering recorded statements is rejected.

Keep previously applied migration files in the migration directory.

### Automatic column additions

Enable automatic column additions before initialization.

```go
cfg := sqlitekit.DefaultConfig()
cfg.AutoAddColumns = true

if err := sqlitekit.SetConfig(cfg); err != nil {
	log.Fatal(err)
}
```

You can now add supported columns directly to an existing
`CREATE TABLE` statement.

#### Original definition

```sql
CREATE TABLE IF NOT EXISTS users (
    id INTEGER PRIMARY KEY,
    name TEXT NOT NULL
);
```

#### Updated definition

```sql
CREATE TABLE IF NOT EXISTS users (
    id INTEGER PRIMARY KEY,
    name TEXT NOT NULL,
    avatar TEXT,
    active INTEGER NOT NULL DEFAULT 1
);
```

On the next initialization, sqlitekit automatically generates
the equivalent SQL.

```sql
ALTER TABLE users ADD COLUMN avatar TEXT;
ALTER TABLE users ADD COLUMN active INTEGER NOT NULL DEFAULT 1;
```

Existing records are preserved.

Successfully applied additions are recorded in migration history
and skipped on subsequent startups.

### Supported migration changes

| Change | Strict mode | Automatic mode |
|---|:---:|:---:|
| Add migration file | Yes | Yes |
| Append SQL statements | Yes | Yes |
| Add nullable column to existing definition | No | Yes |
| Add multiple columns to existing definition | No | Yes |
| Add column with supported literal default | No | Yes |
| Add NOT NULL column with non-null literal default | No | Yes |
| Remove existing column | No | No |
| Rename existing column | No | No |
| Change existing column type | No | No |
| Modify existing constraints | No | No |
| Add primary key or unique constraint to existing definition | No | No |
| Add foreign key constraint to existing definition | No | No |
| Add generated column to existing definition | No | No |
| Add expression default to existing definition | No | No |
| Remove previously applied migration file | No | No |

These restrictions apply to edits of previously recorded migrations.
Explicit new SQL migrations remain available for intentional schema changes.

### Supported automatic column types

- `INTEGER`
- `INT`
- `TEXT`
- `REAL`
- `NUMERIC`
- `BLOB`
- `BOOLEAN`
- `DATE`
- `DATETIME`

Automatic additions support simple unquoted table and column names.

Supported defaults include numeric literals, single-quoted strings
and `NULL` where permitted.

Append new columns after existing columns and before table-level
constraints.

Existing column definitions and their order must remain unchanged.

### Migration safeguards

Before automatically adding columns, sqlitekit checks:

- Previously recorded SQL statements
- Updated migration definitions
- Existing SQLite table definitions
- Migration metadata integrity
- Supported column declarations
- Proposed table definition syntax

Unsupported edits cause initialization to fail.

Use explicit migration files for more complex schema changes.

> [!IMPORTANT]
> Migration files are trusted application code.
> Back up important databases before deploying schema changes.

## Embedded migrations

Embed SQL files directly into your application binary using Go's
standard `embed` package.

```go
package main

import (
	"embed"
	"io/fs"
	"log"

	"github.com/Des1red/gosqlitekit/sqlitekit"
)

//go:embed schema/*.sql
var migrations embed.FS

func main() {
	files, err := fs.Sub(migrations, "schema")
	if err != nil {
		log.Fatal(err)
	}

	if err := sqlitekit.InitializeEmbedded(
		"app.db",
		files,
	); err != nil {
		log.Fatal(err)
	}

	defer sqlitekit.DB().Close()
}
```

This allows distributing a single executable without requiring
an external migration directory.

The updated migration engine also automatically detects an embedded
`schema/` directory, allowing direct initialization.

```go
err := sqlitekit.InitializeEmbedded("app.db", migrations)
```

If multiple migration roots are present, explicitly select the
required directory using `fs.Sub`.

## Migration metadata

sqlitekit maintains three internal tables.

| Table | Purpose |
|---|---|
| `schema_meta` | Library and schema format information |
| `schema_migration_files` | Migration file checksums and statement counts |
| `schema_migration_statements` | Individual SQL statements and hashes |

These tables are managed automatically.

Avoid modifying or deleting them manually.

The updated migration engine rejects incomplete or incompatible
migration metadata.

## Example

A runnable example is included in the repository.

```bash
go run ./example
```

The example initializes `socialnet.db` using migration files
from `example/database/schema/`.

Run it again to see previously applied migrations being skipped.

## Testing

```bash
go test ./...
go test -race ./...
go vet ./...
go build ./...
```

## Dependencies

| Package | Purpose |
|---|---|
| [go-sqlite3](https://github.com/mattn/go-sqlite3) | SQLite database driver |
| [clihelp](https://github.com/Des1red/clihelp) | Structured logging and terminal rendering in the upcoming version |

## Design goals

- Minimal dependencies
- Predictable behavior
- Explicit configuration
- Reusable database initialization
- Transactional schema migrations
- Consistent terminal output
- Standard SQL
- No ORM
- No query builder

## License

[MIT License](LICENSE)

## Author

[Des1red](https://github.com/Des1red)