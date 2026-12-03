// Package appcli embeds Gosaz's migration ledger CLI into an application binary.
package appcli

import (
	"fmt"
	"io"
	"os"

	migrationscmd "github.com/gosaz-dev/gosaz/cli/commands/migrations"
	"github.com/gosaz-dev/gosaz/cli/core"
	"github.com/gosaz-dev/gosaz/config"
	"github.com/gosaz-dev/gosaz/db/migrate/runner"
	"github.com/spf13/cobra"
)

// Handle dispatches `myapp migrate ...` commands when invoked at the top of main().
// Non-migrate invocations return (false, nil) so the application server starts normally.
func Handle(cfg *config.Config, source runner.Source, args []string) (bool, error) {
	return HandleWithIO(cfg, source, args, os.Stdout, os.Stderr)
}

// HandleWithIO is like Handle with explicit output writers for testing.
func HandleWithIO(cfg *config.Config, source runner.Source, args []string, out, errOut io.Writer) (bool, error) {
	if len(args) == 0 || (args[0] != "migrate" && args[0] != "migrations") {
		return false, nil
	}
	if len(args) >= 2 && args[1] == "__protocol" {
		_, err := fmt.Fprintln(out, migrationscmd.ProtocolBanner)
		return true, err
	}
	if cfg == nil {
		cfg = config.NewConfig()
	}
	opts := migrationscmd.SourceOptions{Source: source, Embedded: true}
	commands := []core.Command{
		migrationscmd.NewUpCommandWithSource(opts),
		migrationscmd.NewToCommandWithSource(opts),
		migrationscmd.NewRollbackCommandWithSource(opts),
		migrationscmd.NewStatusCommandWithSource(opts),
		migrationscmd.NewRecoverCommandWithSource(opts),
		migrationscmd.NewBaselineCommandWithSource(opts),
	}

	root := &cobra.Command{
		Use:           "migrate",
		Aliases:       []string{"migrations"},
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.SetOut(out)
	root.SetErr(errOut)
	for _, cmdDef := range commands {
		c := cmdDef
		def := c.Definition()
		def.RunE = func(cmd *cobra.Command, subArgs []string) error {
			ctx := core.NewContext()
			ctx.Config = cfg
			ctx.Cmd = cmd
			return c.Execute(ctx, subArgs)
		}
		root.AddCommand(def)
	}
	root.SetArgs(args[1:])
	return true, root.Execute()
}
