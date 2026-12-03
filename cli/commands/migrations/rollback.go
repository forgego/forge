package migrations

import (
	"errors"
	"fmt"

	"github.com/gosaz-dev/gosaz/cli/core"
	"github.com/gosaz-dev/gosaz/db/migrate/runner"
	"github.com/spf13/cobra"
)

// RollbackCommand rolls back application migrations.
type RollbackCommand struct {
	sourceOpts SourceOptions
}

func NewRollbackCommand() *RollbackCommand { return &RollbackCommand{} }

func NewRollbackCommandWithSource(opts SourceOptions) *RollbackCommand {
	return &RollbackCommand{sourceOpts: opts}
}

func (c *RollbackCommand) Definition() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "rollback",
		Short: "Roll back applied application migrations",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := core.NewContext()
			ctx.Cmd = cmd
			return c.Execute(ctx, args)
		},
	}
	addLedgerFlags(cmd, c.sourceOpts.Embedded)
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
	if err := validateLedgerFlags(ctx, cmd, c.sourceOpts.Embedded); err != nil {
		return err
	}
	if delegated, err := maybeDelegateToApp(ctx, cmd, c.sourceOpts, args); err != nil || delegated {
		return err
	}

	steps, _ := cmd.Flags().GetInt("steps")
	target, _ := cmd.Flags().GetUint64("to")

	src, err := resolveSource(cmd, c.sourceOpts)
	if err != nil {
		return err
	}
	database, err := openLedgerDB(ctx, cmd, false)
	if err != nil {
		return fmt.Errorf("failed to connect to database: %w", err)
	}
	defer database.Close()

	app, err := newAppRunner(database, cmd, src)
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
		return fmt.Errorf("rollback failed: %w. Add executable SQL under -- gosaz:down (or a Go down callback) to enable rollback", err)
	}
	if err != nil {
		return fmt.Errorf("rollback failed: %w", err)
	}
	fmt.Fprintln(cmd.OutOrStdout(), "✓ Rollback completed")
	return nil
}
