package migrations

import (
	"fmt"
	"io"

	"github.com/forgego/forge/cli/core"
	"github.com/forgego/forge/db"
	"github.com/forgego/forge/db/migrate/runner"
	"github.com/forgego/forge/db/migrate/sqlfile"
	"github.com/spf13/cobra"
)

// StatusCommand reports application and built-in migration status.
type StatusCommand struct{}

func NewStatusCommand() *StatusCommand { return &StatusCommand{} }

func (c *StatusCommand) Definition() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "status",
		Short: "Show applied, failed, and pending migrations",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := core.NewContext()
			ctx.Cmd = cmd
			return c.Execute(ctx, args)
		},
	}
	cmd.Flags().String("path", "./migrations", "Path to migrations directory")
	return cmd
}

func (c *StatusCommand) Execute(ctx *core.Context, args []string) error {
	cmd := ctx.Cmd
	out := cmd.OutOrStdout()
	dir := migrationPath(cmd)
	files, err := loadCatalog(dir)
	if err != nil {
		return err
	}
	renderMigrationFiles(out, files)

	database, err := db.NewDBFromConfig(ctx.Config)
	if err != nil {
		fmt.Fprintf(out, "[WARN] Database unavailable. Showing migration files only: %v\n", err)
		return nil
	}
	defer database.Close()

	app, err := newAppRunner(database, dir)
	if err != nil {
		return err
	}
	cmdCtx := commandContext(cmd)
	plan, err := app.Plan(cmdCtx)
	if plan.LedgerExists || err == nil {
		renderMigrationStatus(out, plan)
	}
	renderFrameworkStatus(cmdCtx, ctx.Config, database, out)
	renderIdentityStatus(cmdCtx, database, out)
	if err != nil {
		return fmt.Errorf("application migration status: %w", err)
	}
	return nil
}

func renderMigrationFiles(out io.Writer, files []sqlfile.ParsedFile) {
	fmt.Fprintf(out, "Migration Files (%d):\n", len(files))
	for _, file := range files {
		fmt.Fprintf(out, "  - %s\n", file.Filename)
	}
}

func renderMigrationStatus(out io.Writer, plan runner.PlanResult) {
	fmt.Fprintln(out, "\nDatabase Migration Status:")
	fmt.Fprintf(out, "  Current Version: %d\n", plan.MaxAppliedVersion)
	switch {
	case plan.Dirty:
		fmt.Fprintln(out, "  Status: DIRTY. Run 'forge migrate recover' for details.")
	case !plan.LedgerExists || len(plan.Applied) == 0:
		fmt.Fprintln(out, "  Status: No migrations applied")
	default:
		fmt.Fprintln(out, "  Status: OK")
	}

	if len(plan.Applied) > 0 {
		fmt.Fprintf(out, "\n  Ledger Entries (%d):\n", len(plan.Applied))
		for _, record := range plan.Applied {
			printLedgerRecord(out, record)
		}
	}
	if len(plan.Pending) > 0 {
		fmt.Fprintf(out, "\n  Pending Migrations (%d):\n", len(plan.Pending))
		for _, file := range plan.Pending {
			fmt.Fprintf(out, "    [ ] [%06d] %s\n", file.Version, file.Name)
		}
		fmt.Fprintf(out, "  Next Migration: [%06d]\n", plan.Pending[0].Version)
	}
	if len(plan.OutOfOrder) > 0 {
		fmt.Fprintf(out, "  Out-of-Order Migrations: %v\n", plan.OutOfOrder)
	}
}
