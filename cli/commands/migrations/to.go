package migrations

import (
	"context"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/forgego/forge/cli/core"
	"github.com/forgego/forge/db"
	"github.com/forgego/forge/db/migrate/execute"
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

	runner, err := db.NewMigrationRunner(database, path)
	if err != nil {
		return fmt.Errorf("failed to create migration runner: %w", err)
	}
	defer runner.Close()

	cmdCtx := ctx.Cmd.Context()
	if cmdCtx == nil {
		cmdCtx = context.Background()
	}
	if allowDestructive {
		cmdCtx = execute.WithDestructiveOperationsAllowed(cmdCtx)
	} else {
		current, dirty, err := runner.Version(cmdCtx)
		if err != nil {
			return err
		}
		if !dirty {
			if err := checkPendingDestructive(path, current, target); err != nil {
				return err
			}
		}
	}
	if err := runner.MigrateTo(cmdCtx, target); err != nil {
		return fmt.Errorf("migration failed: %w", err)
	}

	fmt.Fprintf(ctx.Cmd.OutOrStdout(), "✓ Application migrations at version %d\n", target)
	return nil
}

func validateTargetVersion(migrationsPath string, target uint) error {
	pattern := filepath.Join(migrationsPath, "*_*.up.sql")
	matches, err := filepath.Glob(pattern)
	if err != nil {
		return fmt.Errorf("failed to scan migrations directory: %w", err)
	}
	for _, match := range matches {
		basename := filepath.Base(match)
		versionStr := strings.Split(basename, "_")[0]
		version, err := parseUintVersion(versionStr)
		if err == nil && version == target {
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
