package cli

import (
	"github.com/gosaz-dev/gosaz/cli/commands"
	"github.com/gosaz-dev/gosaz/cli/core"
	"github.com/spf13/cobra"
)

// BuildRootCommand builds and returns the root cobra command with all registered commands
func BuildRootCommand() *cobra.Command {
	// Register all commands
	commands.RegisterAllCommands()

	// Build and return the root command
	registry := core.GetRegistry()
	return registry.BuildRootCommand()
}
