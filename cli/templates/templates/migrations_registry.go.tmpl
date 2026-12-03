package migrations

import (
	"embed"

	"github.com/gosaz-dev/gosaz/db/migrate/runner"
)

//go:embed *
var sqlFiles embed.FS

var goMigrations []runner.Migration

// Register adds a Go data migration to the package catalog.
func Register(m runner.Migration) {
	goMigrations = append(goMigrations, m)
}

// Source returns the combined SQL and Go migration catalog.
func Source() runner.Source {
	return runner.CompositeSource(runner.FSSource(sqlFiles, "."), runner.SliceSource(goMigrations))
}
