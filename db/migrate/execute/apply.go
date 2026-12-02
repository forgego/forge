package execute

import (
	"context"

	"github.com/forgego/forge/db/migrate/runner"
)

// MigrationRunner runs migrations against a database.
type MigrationRunner interface {
	Apply(context.Context) error
	Status(context.Context) (runner.StatusResult, error)
	Rollback(context.Context, int) error
}

// MigrationStatus represents the status of migrations.
type MigrationStatus struct {
	Version    uint
	Dirty      bool
	Applied    []string
	Pending    []string
	OutOfOrder []string
	Current    string
	Next       string
}
