package migrations

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"

	"github.com/forgego/forge/cli/core"
	"github.com/forgego/forge/db"
	"github.com/forgego/forge/db/migrate/execute"
	"github.com/forgego/forge/db/migrate/runner"
	"github.com/forgego/forge/db/migrate/sqlfile"
	"github.com/spf13/cobra"
)

// ToCommand applies application migrations up to a target version.
type ToCommand struct{}

func NewToCommand() *ToCommand {
	return &ToCommand{}
}

func (c *ToCommand) Definition() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "to <version>",
		Short: "Apply application migrations through a target version",
		Args:  cobra.ExactArgs(1),
	}
	cmd.Flags().String("path", "./migrations", "Path to migrations directory")
	cmd.Flags().Bool("allow-destructive", false, "Apply migrations that delete data")
	return cmd
}

func (c *ToCommand) Execute(ctx *core.Context, args []string) error {
	target, err := parseUintVersion(args[0])
	if err != nil || target == 0 {
		return fmt.Errorf("invalid version %q: expected a positive integer", args[0])
	}
	path, err := ctx.Cmd.Flags().GetString("path")
	if err != nil {
		return err
	}
	if path == "" {
		path = "./migrations"
	}

	// Verify target version exists in migration files
	if err := validateTargetVersion(path, target); err != nil {
		return err
	}

	allowDestructive, err := ctx.Cmd.Flags().GetBool("allow-destructive")
	if err != nil {
		return err
	}

	database, err := db.NewDBFromConfig(ctx.Config)
	if err != nil {
		return fmt.Errorf("failed to connect to database: %w", err)
	}
	defer database.Close()

	migRunner, err := db.NewMigrationRunner(database, path)
	if err != nil {
		return fmt.Errorf("failed to create migration runner: %w", err)
	}
	defer migRunner.Close()

	cmdCtx := ctx.Cmd.Context()
	if cmdCtx == nil {
		cmdCtx = context.Background()
	}
	if allowDestructive {
		cmdCtx = execute.WithDestructiveOperationsAllowed(cmdCtx)
	}
	if err := migRunner.MigrateTo(cmdCtx, target); err != nil {
		if errors.Is(err, runner.ErrDestructiveBlocked) {
			return fmt.Errorf("destructive migrations require --allow-destructive: %w", err)
		}
		return fmt.Errorf("migration failed: %w", err)
	}

	fmt.Fprintf(ctx.Cmd.OutOrStdout(), "✓ Application migrations at version %d\n", target)
	return nil
}

func validateTargetVersion(migrationsPath string, target uint) error {
	files, err := sqlfile.ParseCatalog(os.DirFS(migrationsPath), ".")
	if err != nil {
		return fmt.Errorf("failed to scan migrations directory: %w", err)
	}
	for _, file := range files {
		if file.Version == uint64(target) {
			return nil
		}
	}
	return fmt.Errorf("target version %d does not exist in migration files", target)
}

func parseUintVersion(s string) (uint, error) {
	val, err := strconv.ParseUint(s, 10, strconv.IntSize)
	if err != nil || val > uint64(^uint(0)) {
		return 0, fmt.Errorf("invalid version %q", s)
	}
	return uint(val), nil
}
