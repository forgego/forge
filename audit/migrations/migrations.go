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

var migrationSet = embeddedmigrate.Set{
	Name:  "audit",
	FS:    files,
	Table: "forge_audit_migrations",
}

// Migrate applies the built-in audit migrations.
func Migrate(ctx context.Context, database *db.DB) error {
	return embeddedmigrate.Migrate(ctx, database, migrationSet)
}
