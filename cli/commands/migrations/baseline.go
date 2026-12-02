package migrations

import (
	"fmt"

	"github.com/forgego/forge/cli/core"
	"github.com/forgego/forge/db"
	"github.com/spf13/cobra"
)

// BaselineCommand verifies the checksums in the application migration ledger.
type BaselineCommand struct{}

func NewBaselineCommand() *BaselineCommand { return &BaselineCommand{} }

func (c *BaselineCommand) Definition() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "baseline",
		Short: "Verify recorded migration up checksums",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := core.NewContext()
			ctx.Cmd = cmd
			return c.Execute(ctx, args)
		},
	}
	cmd.Flags().String("path", "./migrations", "Path to migrations directory")
	cmd.Flags().Bool("adopt", false, "Unsupported with the native migration ledger")
	return cmd
}

func (c *BaselineCommand) Execute(ctx *core.Context, args []string) error {
	adopt, _ := ctx.Cmd.Flags().GetBool("adopt")
	if adopt {
		return fmt.Errorf("--adopt is unavailable with forge_migrations. Up checksums are recorded when migrations are applied")
	}
	database, err := db.NewDBFromConfig(ctx.Config)
	if err != nil {
		return fmt.Errorf("failed to connect to database: %w", err)
	}
	defer database.Close()
	return verifyLedger(ctx, database, migrationPath(ctx.Cmd))
}

func verifyLedger(ctx *core.Context, database *db.DB, dir string) error {
	app, err := newAppRunner(database, dir)
	if err != nil {
		return err
	}
	plan, err := app.Plan(commandContext(ctx.Cmd))
	if err != nil {
		return fmt.Errorf("migration ledger verification failed: %w", err)
	}
	fmt.Fprintf(ctx.Cmd.OutOrStdout(), "Verified %d applied migration up checksum(s).\n", len(plan.Applied))
	return nil
}
