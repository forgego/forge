package migrations

import (
	"context"
	"fmt"
	"io"

	"github.com/gosaz-dev/gosaz/config"
	"github.com/gosaz-dev/gosaz/db"
	"github.com/gosaz-dev/gosaz/internal/embeddedmigrate"
	"github.com/gosaz-dev/gosaz/stores"
)

// applyFrameworkMigrations applies the framework store migrations.
// They are embedded in Gosaz and tracked in their own table
// (gosaz_framework_migrations), so they never mix with the
// application's migrations directory or versions.
func applyFrameworkMigrations(ctx context.Context, _ *config.Config, database *db.DB, out io.Writer, opts ...embeddedmigrate.Options) error {
	before, _, err := stores.Version(ctx, database)
	if err != nil {
		return fmt.Errorf("framework store migrations: %w", err)
	}
	var opt embeddedmigrate.Options
	if len(opts) > 0 {
		opt = opts[0]
	}
	if err := stores.MigrateWithOptions(ctx, database, opt); err != nil {
		return err
	}
	after, _, err := stores.Version(ctx, database)
	if err != nil {
		return fmt.Errorf("framework store migrations: %w", err)
	}
	if after != before {
		fmt.Fprintf(out, "✓ Framework store tables migrated to version %d\n", after)
	}
	return nil
}

// renderFrameworkStatus prints the framework store migration state.
func renderFrameworkStatus(ctx context.Context, _ *config.Config, database *db.DB, out io.Writer) {
	latest, err := stores.LatestVersion(database.Driver)
	if err != nil {
		fmt.Fprintf(out, "\n[WARN] Framework store tables: %v\n", err)
		return
	}
	version, dirty, err := stores.Version(ctx, database)
	if err != nil {
		fmt.Fprintf(out, "\n[WARN] Framework store tables: %v\n", err)
		return
	}
	state := "up to date"
	switch {
	case dirty:
		state = "DIRTY"
	case version < latest:
		state = "pending, run 'saz migrate up'"
	}
	fmt.Fprintf(out, "\nFramework store tables: version %d of %d, %s\n", version, latest, state)
}
