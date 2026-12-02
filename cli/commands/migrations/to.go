package migrations

import (
	"fmt"
	"strconv"

	"github.com/forgego/forge/cli/core"
	"github.com/spf13/cobra"
)

// ToCommand applies framework, identity, audit, and application migrations through a target version.
type ToCommand struct{}

func NewToCommand() *ToCommand { return &ToCommand{} }

func (c *ToCommand) Definition() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "to <version>",
		Short: "Apply application migrations through a target version",
		Args:  cobra.ExactArgs(1),
	}
	addApplyFlags(cmd)
	return cmd
}

func (c *ToCommand) Execute(ctx *core.Context, args []string) error {
	target, err := strconv.ParseUint(args[0], 10, 64)
	if err != nil {
		return fmt.Errorf("invalid version %q: %w", args[0], err)
	}
	return executeApply(ctx, false, &target)
}
