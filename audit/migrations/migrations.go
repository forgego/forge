// Package migrations applies the built-in audit schema.
package migrations

import (
	"context"
	"embed"

	"github.com/forgego/forge/db"
	"github.com/forgego/forge/internal/embeddedmigrate"
)

//go:embed postgres sqlite3
var files embed.FS

const (
	// Table records which built-in audit migrations are applied.
	Table = "gosaz_audit_migrations"
	// LegacyTable is the pre-Gosaz audit migration ledger name.
	LegacyTable = "forge_audit_migrations"
)

var migrationSet = embeddedmigrate.Set{
	Name:        "audit",
	FS:          files,
	Table:       Table,
	LegacyTable: LegacyTable,
}

// Migrate applies the built-in audit migrations.
func Migrate(ctx context.Context, database *db.DB) error {
	return embeddedmigrate.Migrate(ctx, database, migrationSet)
}

// MigrateWithOptions applies the built-in audit migrations using opts.
func MigrateWithOptions(ctx context.Context, database *db.DB, opts embeddedmigrate.Options) error {
	return embeddedmigrate.MigrateWithOptions(ctx, database, migrationSet, opts)
}

// CheckMigrated verifies read-only that the built-in audit migrations are applied.
func CheckMigrated(ctx context.Context, database *db.DB) error {
	return embeddedmigrate.CheckMigrated(ctx, database, migrationSet)
}
