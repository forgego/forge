package migrations

import (
	"fmt"
	"io"

	"github.com/gosaz-dev/gosaz/cli/core"
	"github.com/gosaz-dev/gosaz/db/migrate/runner"
	"github.com/spf13/cobra"
)

// StatusCommand reports application and built-in migration status.
type StatusCommand struct {
	sourceOpts SourceOptions
}

func NewStatusCommand() *StatusCommand { return &StatusCommand{} }

func NewStatusCommandWithSource(opts SourceOptions) *StatusCommand {
	return &StatusCommand{sourceOpts: opts}
}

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
	addLedgerFlags(cmd, c.sourceOpts.Embedded)
	return cmd
}

func (c *StatusCommand) Execute(ctx *core.Context, args []string) error {
	cmd := ctx.Cmd
	if err := validateLedgerFlags(ctx, cmd, c.sourceOpts.Embedded); err != nil {
		return err
	}
	if delegated, err := maybeDelegateToApp(ctx, cmd, c.sourceOpts, args); err != nil || delegated {
		return err
	}

	out := cmd.OutOrStdout()
	src, err := resolveSource(cmd, c.sourceOpts)
	if err != nil {
		return err
	}
	files, err := src.Load()
	if err != nil {
		return err
	}
	renderMigrationCatalog(out, files)

	database, err := openLedgerDB(ctx, cmd, false)
	if err != nil {
		fmt.Fprintf(out, "[WARN] Database unavailable. Showing migration files only: %v\n", err)
		return nil
	}
	defer database.Close()

	app, err := newAppRunner(database, cmd, src)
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

func renderMigrationCatalog(out io.Writer, files []runner.Migration) {
	fmt.Fprintf(out, "Migration Files (%d):\n", len(files))
	for _, file := range files {
		fmt.Fprintf(out, "  - %s\n", migrationFilename(file))
	}
}

func renderMigrationStatus(out io.Writer, plan runner.PlanResult) {
	fmt.Fprintln(out, "\nDatabase Migration Status:")
	fmt.Fprintf(out, "  Current Version: %d\n", plan.MaxAppliedVersion)
	switch {
	case plan.Dirty:
		fmt.Fprintln(out, "  Status: DIRTY. Run 'saz migrate recover' for details.")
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
