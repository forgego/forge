package stores

import (
	"context"
	"embed"
	"errors"
	"io/fs"

	"github.com/forgego/forge/db"
	"github.com/forgego/forge/internal/embeddedmigrate"
)

// MigrationsTable records which framework store migrations are applied. It
// is separate from the application's gosaz_migrations table, so framework
// and application migration versions never collide.
const MigrationsTable = "gosaz_framework_migrations"

// LegacyMigrationsTable is the pre-Gosaz framework migration ledger name.
const LegacyMigrationsTable = "forge_framework_migrations"

//go:embed migrations
var migrationFiles embed.FS

// ErrNotMigrated is returned by CheckMigrated when the store tables are
// missing or older than this version of Gosaz expects.
var ErrNotMigrated = errors.New("framework store tables are not migrated")

var migrationSet = embeddedmigrate.Set{
	Name:           "stores",
	FS:             mustSub(migrationFiles, "migrations"),
	Table:          MigrationsTable,
	LegacyTable:    LegacyMigrationsTable,
	Description:    "framework store",
	ErrNotMigrated: ErrNotMigrated,
	MigrateCommand: "saz migrate up",
}

func migrationsDir(driver string) (string, error) {
	return embeddedmigrate.DriverDir(migrationSet.Name, driver)
}

func mustSub(fsys fs.FS, dir string) fs.FS {
	sub, err := fs.Sub(fsys, dir)
	if err != nil {
		panic(err)
	}
	return sub
}

// LatestVersion is the newest framework store migration version for driver.
func LatestVersion(driver string) (uint64, error) {
	return embeddedmigrate.LatestVersion(driver, migrationSet)
}

// Migrate applies the pending framework store migrations to database.
func Migrate(ctx context.Context, database *db.DB) error {
	return embeddedmigrate.Migrate(ctx, database, migrationSet)
}

// MigrateWithOptions applies pending framework store migrations using opts.
func MigrateWithOptions(ctx context.Context, database *db.DB, opts embeddedmigrate.Options) error {
	return embeddedmigrate.MigrateWithOptions(ctx, database, migrationSet, opts)
}

// Version reports the applied framework store migration version (0 when
// none is applied) and whether the ledger contains an incomplete migration.
func Version(ctx context.Context, database *db.DB) (version uint64, dirty bool, err error) {
	return embeddedmigrate.Version(ctx, database, migrationSet)
}

// CheckMigrated returns an error wrapping ErrNotMigrated unless every
// framework store migration is applied to database.
func CheckMigrated(ctx context.Context, database *db.DB) error {
	return embeddedmigrate.CheckMigrated(ctx, database, migrationSet)
}
