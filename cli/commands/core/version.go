package core

import (
	"fmt"

	"github.com/gosaz-dev/gosaz/cli/core"
	"github.com/spf13/cobra"
)

// VersionCommand creates the version command
type VersionCommand struct{}

// NewVersionCommand creates a new instance of VersionCommand
func NewVersionCommand() *VersionCommand {
	return &VersionCommand{}
}

// Definition returns the cobra command definition
func (c *VersionCommand) Definition() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print the version number of Gosaz",
		Long:  "Print the Gosaz version.",
	}
}

// Execute runs the command logic
func (c *VersionCommand) Execute(ctx *core.Context, args []string) error {
	fmt.Printf("Gosaz %s\n", core.Version())
	return nil
}
