package migrations

import (
	"context"
	"fmt"
	"io"

	"github.com/forgego/forge/cli/core"
	"github.com/forgego/forge/db"
	"github.com/forgego/forge/identity"
	"github.com/forgego/forge/internal/embeddedmigrate"
	"github.com/spf13/cobra"
)

// IdentityCommand creates the migrate identity command.
type IdentityCommand struct{}

// NewIdentityCommand creates a new instance of IdentityCommand.
func NewIdentityCommand() *IdentityCommand {
	return &IdentityCommand{}
}

// Definition returns the cobra command definition.
func (c *IdentityCommand) Definition() *cobra.Command {
	return &cobra.Command{
		Use:   "identity",
		Short: "Apply built-in identity migrations",
		Long:  "Apply embedded migrations for the built-in identity tables (users, sessions, permissions, groups, and tokens)",
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := core.NewContext()
			ctx.Cmd = cmd
			return c.Execute(ctx, args)
		},
	}
}

// Execute runs the command logic.
func (c *IdentityCommand) Execute(ctx *core.Context, args []string) error {
	out := ctx.Cmd.OutOrStdout()

	database, err := db.NewDBFromConfig(ctx.Config)
	if err != nil {
		return fmt.Errorf("failed to connect to database: %w", err)
	}
	defer database.Close()

	cmdCtx := ctx.Cmd.Context()
	if cmdCtx == nil {
		cmdCtx = context.Background()
	}

	return applyIdentityMigrations(cmdCtx, database, out)
}

// applyIdentityMigrations applies the embedded identity migrations.
// They are tracked in gosaz_identity_migrations, separately from both the
// application's gosaz_migrations and gosaz_framework_migrations.
func applyIdentityMigrations(ctx context.Context, database *db.DB, out io.Writer, opts ...embeddedmigrate.Options) error {
	before, _, err := identity.Version(ctx, database)
	if err != nil {
		return fmt.Errorf("identity migrations: %w", err)
	}
	var opt embeddedmigrate.Options
	if len(opts) > 0 {
		opt = opts[0]
	}
	if err := identity.MigrateWithOptions(ctx, database, opt); err != nil {
		return err
	}
	after, _, err := identity.Version(ctx, database)
	if err != nil {
		return fmt.Errorf("identity migrations: %w", err)
	}
	if after != before {
		fmt.Fprintf(out, "✓ Identity tables migrated to version %d\n", after)
	} else {
		fmt.Fprintf(out, "✓ Identity tables already up to date (version %d)\n", after)
	}
	return nil
}

// renderIdentityStatus prints the built-in identity migration state when
// either gosaz_identity_migrations or its legacy name exists. It never creates
// the tracking table.
func renderIdentityStatus(ctx context.Context, database *db.DB, out io.Writer) {
	exists, err := embeddedmigrate.TableExists(ctx, database, identity.MigrationsTable)
	if err != nil {
		fmt.Fprintf(out, "\n[WARN] Identity tables: %v\n", err)
		return
	}
	if !exists {
		exists, err = embeddedmigrate.TableExists(ctx, database, identity.LegacyMigrationsTable)
		if err != nil {
			fmt.Fprintf(out, "\n[WARN] Identity tables: %v\n", err)
			return
		}
		if !exists {
			return
		}
	}
	latest, err := identity.LatestVersion(database.Driver)
	if err != nil {
		fmt.Fprintf(out, "\n[WARN] Identity tables: %v\n", err)
		return
	}
	version, dirty, err := identity.Version(ctx, database)
	if err != nil {
		fmt.Fprintf(out, "\n[WARN] Identity tables: %v\n", err)
		return
	}
	state := "up to date"
	switch {
	case dirty:
		state = "DIRTY"
	case version < latest:
		state = "pending, run 'saz migrate identity'"
	}
	fmt.Fprintf(out, "\nIdentity tables: version %d of %d, %s\n", version, latest, state)
}
