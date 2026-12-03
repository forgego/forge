package identity

import (
	"context"
	"errors"

	"github.com/gosaz-dev/gosaz/db"
	"github.com/gosaz-dev/gosaz/identity/migrations"
	"github.com/gosaz-dev/gosaz/internal/embeddedmigrate"
)

// MigrationsTable records which built-in identity migrations are applied. It is
// separate from the application's gosaz_migrations table and from
// gosaz_framework_migrations.
const MigrationsTable = migrations.Table

// ErrNotMigrated is returned by CheckMigrated when the identity tables are
// missing or older than this version of Gosaz expects.
var ErrNotMigrated = errors.New("identity tables are not migrated")

var migrationSet = embeddedmigrate.Set{
	Name:           "identity",
	FS:             migrations.FS,
	Table:          MigrationsTable,
	Description:    "identity",
	ErrNotMigrated: ErrNotMigrated,
	MigrateCommand: "saz migrate identity",
}

// LatestVersion is the newest built-in identity migration version for driver.
func LatestVersion(driver string) (uint64, error) {
	return embeddedmigrate.LatestVersion(driver, migrationSet)
}

// Migrate applies pending built-in identity migrations to database.
func Migrate(ctx context.Context, database *db.DB) error {
	return embeddedmigrate.Migrate(ctx, database, migrationSet)
}

// MigrateWithOptions applies pending built-in identity migrations using opts.
func MigrateWithOptions(ctx context.Context, database *db.DB, opts embeddedmigrate.Options) error {
	return embeddedmigrate.MigrateWithOptions(ctx, database, migrationSet, opts)
}

// Version reports the applied built-in identity migration version (0 when none
// is applied) and whether the ledger contains an incomplete migration.
func Version(ctx context.Context, database *db.DB) (version uint64, dirty bool, err error) {
	return embeddedmigrate.Version(ctx, database, migrationSet)
}

// CheckMigrated returns an error wrapping ErrNotMigrated unless every built-in
// identity migration is applied to database.
func CheckMigrated(ctx context.Context, database *db.DB) error {
	return embeddedmigrate.CheckMigrated(ctx, database, migrationSet)
}
