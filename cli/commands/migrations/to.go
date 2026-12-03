package migrations

import (
	"fmt"
	"strconv"

	"github.com/gosaz-dev/gosaz/cli/core"
	"github.com/spf13/cobra"
)

// ToCommand applies framework, identity, audit, and application migrations through a target version.
type ToCommand struct {
	sourceOpts SourceOptions
}

func NewToCommand() *ToCommand { return &ToCommand{} }

func NewToCommandWithSource(opts SourceOptions) *ToCommand {
	return &ToCommand{sourceOpts: opts}
}

func (c *ToCommand) Definition() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "to <version>",
		Short: "Apply application migrations through a target version",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := core.NewContext()
			ctx.Cmd = cmd
			return c.Execute(ctx, args)
		},
	}
	addApplyFlags(cmd, c.sourceOpts.Embedded)
	return cmd
}

func (c *ToCommand) Execute(ctx *core.Context, args []string) error {
	target, err := strconv.ParseUint(args[0], 10, 64)
	if err != nil {
		return fmt.Errorf("invalid version %q: %w", args[0], err)
	}
	return executeApply(ctx, c.sourceOpts, false, &target, args)
}
