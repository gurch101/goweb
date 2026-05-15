package database

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"log/slog"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"time"
)

var migrationNameRX = regexp.MustCompile(`^([0-9]+)_(.+)\.up\.sql$`)

type Migration struct {
	Version     int64
	Description string
	Path        string
}

type Migrator struct {
	DB     *sql.DB
	FS     fs.FS
	Logger *slog.Logger
}

func DiscoverMigrations(fsys fs.FS) ([]Migration, error) {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, err
	}

	migrations := make([]Migration, 0, len(entries))
	seen := make(map[int64]string)
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}

		name := entry.Name()
		matches := migrationNameRX.FindStringSubmatch(name)
		if matches == nil {
			continue
		}

		version, err := strconv.ParseInt(matches[1], 10, 64)
		if err != nil {
			return nil, fmt.Errorf("parse migration version %q: %w", name, err)
		}
		if previous, exists := seen[version]; exists {
			return nil, fmt.Errorf("duplicate migration version %d in %s and %s", version, previous, name)
		}

		seen[version] = name
		migrations = append(migrations, Migration{
			Version:     version,
			Description: matches[2],
			Path:        filepath.ToSlash(name),
		})
	}

	sort.Slice(migrations, func(i, j int) bool {
		return migrations[i].Version < migrations[j].Version
	})

	return migrations, nil
}

func (m Migrator) MigrateUp(ctx context.Context, dryRun bool) error {
	if err := m.ensureMigrationTable(ctx); err != nil {
		return err
	}

	pending, err := m.Pending(ctx)
	if err != nil {
		return err
	}

	for _, migration := range pending {
		start := time.Now()
		m.logger().Info("migration starting", "version", migration.Version, "description", migration.Description, "dry_run", dryRun)
		if dryRun {
			continue
		}

		if err := m.apply(ctx, migration); err != nil {
			return err
		}
		m.logger().Info("migration finished", "version", migration.Version, "duration", time.Since(start).String())
	}

	return nil
}

func (m Migrator) ValidateSchema(ctx context.Context) error {
	if err := m.ensureMigrationTable(ctx); err != nil {
		return err
	}

	pending, err := m.Pending(ctx)
	if err != nil {
		return err
	}
	if len(pending) > 0 {
		return fmt.Errorf("database schema has %d pending migration(s); run with -migrate=up first", len(pending))
	}

	return nil
}

func (m Migrator) Pending(ctx context.Context) ([]Migration, error) {
	migrations, err := DiscoverMigrations(m.FS)
	if err != nil {
		return nil, err
	}

	applied, err := m.appliedVersions(ctx)
	if err != nil {
		return nil, err
	}

	pending := make([]Migration, 0)
	for _, migration := range migrations {
		if !applied[migration.Version] {
			pending = append(pending, migration)
		}
	}

	return pending, nil
}

func (m Migrator) ensureMigrationTable(ctx context.Context) error {
	_, err := m.DB.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version BIGINT PRIMARY KEY,
			applied_at TIMESTAMP NOT NULL
		);
	`)
	return err
}

func (m Migrator) appliedVersions(ctx context.Context) (map[int64]bool, error) {
	rows, err := m.DB.QueryContext(ctx, `SELECT version FROM schema_migrations`)
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = rows.Close()
	}()

	applied := make(map[int64]bool)
	for rows.Next() {
		var version int64
		if err := rows.Scan(&version); err != nil {
			return nil, err
		}
		applied[version] = true
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return applied, nil
}

func (m Migrator) apply(ctx context.Context, migration Migration) error {
	sqlBytes, err := fs.ReadFile(m.FS, migration.Path)
	if err != nil {
		return err
	}

	tx, err := m.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() {
		_ = tx.Rollback()
	}()

	if _, err := tx.ExecContext(ctx, string(sqlBytes)); err != nil {
		return fmt.Errorf("execute migration %s: %w", migration.Path, err)
	}

	if _, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations (version, applied_at) VALUES (?, datetime('now'))`, migration.Version); err != nil {
		return err
	}

	if err := tx.Commit(); err != nil {
		return err
	}

	return nil
}

func (m Migrator) logger() *slog.Logger {
	if m.Logger != nil {
		return m.Logger
	}

	return slog.New(slog.DiscardHandler)
}
