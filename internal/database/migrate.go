package database

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"

	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"
)

//go:embed migrations
var migrations embed.FS

// goMigrations are the names of the migrations that SQL cannot express, by version.
var goMigrations = map[int64]string{8: "00008_fill_name_keys.go"} //nolint:gochecknoglobals // a constant list

var (
	// ErrPending is returned when a migration was not applied yet.
	ErrPending = errors.New(`the database needs a migration, run "dxd migrate up"`)
	// ErrNewer is returned when the database was migrated by a newer version of dxd.
	ErrNewer = errors.New("the database was migrated by a newer version of dxd")
)

// Migration is the state of a migration.
type Migration struct {
	Name    string
	Applied bool
}

func (db *DB) provider() (*goose.Provider, error) {
	dialect, folder := goose.DialectPostgres, "migrations/postgres"
	options := []goose.ProviderOption{goose.WithDisableGlobalRegistry(true), goose.WithSlog(slog.New(slog.DiscardHandler))}
	if db.sqlite != "" {
		dialect, folder = goose.DialectSQLite3, "migrations/sqlite"
	} else {
		locker, err := lock.NewPostgresSessionLocker()
		if err != nil {
			return nil, err
		}
		options = append(options, goose.WithSessionLocker(locker))
	}
	files, err := fs.Sub(migrations, folder)
	if err != nil {
		return nil, err
	}
	options = append(options, goose.WithGoMigrations(goose.NewGoMigration(8, &goose.GoFunc{RunTx: db.fillNameKeys}, nil)))
	return goose.NewProvider(dialect, db.bun.DB, files, options...)
}

// migrationName returns the file name of a migration. goose does not know the one of a Go migration.
func migrationName(source *goose.Source) string {
	if name, found := goMigrations[source.Version]; found {
		return name
	}
	return source.Path
}

// Migrate applies the pending migrations and returns their names.
func (db *DB) Migrate(ctx context.Context) ([]string, error) {
	provider, err := db.provider()
	if err != nil {
		return nil, err
	}
	if err := db.checkNotNewer(ctx, provider); err != nil {
		return nil, err
	}
	results, err := provider.Up(ctx)
	if err != nil {
		return nil, fmt.Errorf("migrate: %w", err)
	}
	names := make([]string, 0, len(results))
	for _, result := range results {
		names = append(names, migrationName(result.Source))
	}
	return names, nil
}

// migrated tells whether a migration was ever applied. Without this check, goose creates its table when it reads the version.
func (db *DB) migrated(ctx context.Context) (found bool, err error) {
	query := "SELECT to_regclass('goose_db_version') IS NOT NULL"
	if db.sqlite != "" {
		query = "SELECT EXISTS (SELECT 1 FROM sqlite_master WHERE type = 'table' AND name = 'goose_db_version')"
	}
	if err := db.bun.NewRaw(query).Scan(ctx, &found); err != nil {
		return false, fmt.Errorf("check migrations: %w", err)
	}
	return found, nil
}

// Migrations lists every migration. It changes nothing in the database.
func (db *DB) Migrations(ctx context.Context) ([]Migration, error) {
	provider, err := db.provider()
	if err != nil {
		return nil, err
	}
	migrated, err := db.migrated(ctx)
	if err != nil {
		return nil, err
	}
	if !migrated {
		list := []Migration{}
		for _, source := range provider.ListSources() {
			list = append(list, Migration{Name: migrationName(source)})
		}
		return list, nil
	}
	statuses, err := provider.Status(ctx)
	if err != nil {
		return nil, fmt.Errorf("migration status: %w", err)
	}
	list := make([]Migration, 0, len(statuses))
	for _, status := range statuses {
		list = append(list, Migration{Name: migrationName(status.Source), Applied: status.State == goose.StateApplied})
	}
	return list, nil
}

// CheckVersion returns ErrPending or ErrNewer when the database does not match the binary. It changes nothing in the database.
func (db *DB) CheckVersion(ctx context.Context) error {
	migrated, err := db.migrated(ctx)
	if err != nil {
		return err
	}
	if !migrated {
		return ErrPending
	}
	provider, err := db.provider()
	if err != nil {
		return err
	}
	if err := db.checkNotNewer(ctx, provider); err != nil {
		return err
	}
	pending, err := provider.HasPending(ctx)
	if err != nil {
		return fmt.Errorf("check migrations: %w", err)
	}
	if pending {
		return ErrPending
	}
	return nil
}

func (*DB) checkNotNewer(ctx context.Context, provider *goose.Provider) error {
	current, latest, err := provider.GetVersions(ctx)
	if err != nil {
		return fmt.Errorf("check migrations: %w", err)
	}
	if current > latest {
		return ErrNewer
	}
	return nil
}
