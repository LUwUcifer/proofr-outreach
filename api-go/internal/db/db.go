// Package db opens the SQLite database and applies embedded migrations.
//
// The package depends only on database/sql. The driver is registered by the
// caller (cmd/api blank-imports modernc.org/sqlite), which keeps this package
// buildable and testable without cgo or network access.
package db

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strconv"
	"strings"
)

//go:embed migrations/*.sql
var migrationFS embed.FS

// DriverName is the database/sql driver name used by modernc.org/sqlite.
const DriverName = "sqlite"

// Open opens the database at dsn (a file path or ":memory:") and applies
// per-connection pragmas. Foreign keys are off by default in SQLite, so they
// are enabled through the DSN so that every pooled connection gets them.
func Open(ctx context.Context, driver, path string) (*sql.DB, error) {
	dsn := path
	if driver == DriverName {
		sep := "?"
		if strings.Contains(path, "?") {
			sep = "&"
		}
		dsn = path + sep +
			"_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)"
	}
	d, err := sql.Open(driver, dsn)
	if err != nil {
		return nil, fmt.Errorf("db: open: %w", err)
	}
	// SQLite allows one writer; a single connection avoids SQLITE_BUSY and
	// keeps ":memory:" databases coherent.
	d.SetMaxOpenConns(1)
	if err := d.PingContext(ctx); err != nil {
		err := d.Close()
		if err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("db: ping: %w", err)
	}
	return d, nil
}

type migration struct {
	version int
	name    string
	sql     string
}

// loadMigrations reads migrations/NNN_name.sql files in version order.
func loadMigrations(fsys fs.FS, dir string) ([]migration, error) {
	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return nil, err
	}
	var out []migration
	seen := map[int]string{}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".sql") {
			continue
		}
		prefix, _, ok := strings.Cut(e.Name(), "_")
		if !ok {
			return nil, fmt.Errorf("db: migration %q must be named NNN_name.sql", e.Name())
		}
		v, err := strconv.Atoi(prefix)
		if err != nil || v <= 0 {
			return nil, fmt.Errorf("db: migration %q has invalid version prefix", e.Name())
		}
		if prev, dup := seen[v]; dup {
			return nil, fmt.Errorf("db: duplicate migration version %d (%s, %s)", v, prev, e.Name())
		}
		seen[v] = e.Name()
		b, err := fs.ReadFile(fsys, path.Join(dir, e.Name()))
		if err != nil {
			return nil, err
		}
		out = append(out, migration{version: v, name: e.Name(), sql: string(b)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].version < out[j].version })
	return out, nil
}

// Migrate applies every migration that has not yet been recorded in
// schema_migrations. Each migration runs in its own transaction.
func Migrate(ctx context.Context, d *sql.DB) error {
	return migrate(ctx, d, migrationFS, "migrations")
}

func migrate(ctx context.Context, d *sql.DB, fsys fs.FS, dir string) error {
	if _, err := d.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version    INTEGER PRIMARY KEY,
		name       TEXT NOT NULL,
		applied_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now'))
	)`); err != nil {
		return fmt.Errorf("db: create schema_migrations: %w", err)
	}
	migs, err := loadMigrations(fsys, dir)
	if err != nil {
		return fmt.Errorf("db: load migrations: %w", err)
	}
	for _, m := range migs {
		var n int
		if err := d.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM schema_migrations WHERE version = ?`, m.version).Scan(&n); err != nil {
			return fmt.Errorf("db: check migration %s: %w", m.name, err)
		}
		if n > 0 {
			continue
		}
		tx, err := d.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, m.sql); err != nil {
			err := tx.Rollback()
			if err != nil {
				return err
			}
			return fmt.Errorf("db: apply %s: %w", m.name, err)
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO schema_migrations(version, name) VALUES (?, ?)`, m.version, m.name); err != nil {
			err := tx.Rollback()
			if err != nil {
				return err
			}
			return fmt.Errorf("db: record %s: %w", m.name, err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("db: commit %s: %w", m.name, err)
		}
	}
	return nil
}
