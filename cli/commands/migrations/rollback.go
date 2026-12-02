package migrations

import (
	"errors"
	"fmt"

	"github.com/forgego/forge/cli/core"
	"github.com/forgego/forge/db"
	"github.com/forgego/forge/db/migrate/runner"
	"github.com/spf13/cobra"
)

// RollbackCommand rolls back application migrations.
type RollbackCommand struct{}

func NewRollbackCommand() *RollbackCommand { return &RollbackCommand{} }

func (c *RollbackCommand) Definition() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "rollback",
		Short: "Roll back applied application migrations",
		Args:  cobra.NoArgs,
	}
	cmd.Flags().String("path", "./migrations", "Path to migrations directory")
	cmd.Flags().Int("steps", 1, "Number of migrations to revert in reverse application order")
	cmd.Flags().Uint64("to", 0, "Revert applied versions above this version (0 reverts all)")
	cmd.MarkFlagsMutuallyExclusive("steps", "to")
	return cmd
}

func (c *RollbackCommand) Execute(ctx *core.Context, args []string) error {
	cmd := ctx.Cmd
	if err := cmd.ValidateFlagGroups(); err != nil {
		return err
	}
	steps, _ := cmd.Flags().GetInt("steps")
	target, _ := cmd.Flags().GetUint64("to")

	database, err := db.NewDBFromConfig(ctx.Config)
	if err != nil {
		return fmt.Errorf("failed to connect to database: %w", err)
	}
	defer database.Close()

	app, err := newAppRunner(database, migrationPath(cmd))
	if err != nil {
		return err
	}
	cmdCtx := commandContext(cmd)
	if cmd.Flags().Changed("to") {
		err = app.RollbackTo(cmdCtx, target)
	} else {
		err = app.Rollback(cmdCtx, steps)
	}
	if errors.Is(err, runner.ErrForwardOnly) {
		return fmt.Errorf("rollback failed: %w. Add executable SQL under -- forge:down to enable rollback", err)
	}
	if err != nil {
		return fmt.Errorf("rollback failed: %w", err)
	}
	fmt.Fprintln(cmd.OutOrStdout(), "✓ Rollback completed")
	return nil
}
