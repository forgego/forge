package migrations

import (
	"fmt"
	"path/filepath"

	"github.com/forgego/forge/cli/core"
	migratecore "github.com/forgego/forge/db/migrate/core"
	"github.com/forgego/forge/db/migrate/generate"
	"github.com/forgego/forge/db/migrate/parse"
	"github.com/forgego/forge/db/migrate/sqlfile"
	"github.com/spf13/cobra"
)

// MakeMigrationsCommand creates the makemigrations command
type MakeMigrationsCommand struct{}

// NewMakeMigrationsCommand creates a new instance of MakeMigrationsCommand
func NewMakeMigrationsCommand() *MakeMigrationsCommand {
	return &MakeMigrationsCommand{}
}

// Definition returns the cobra command definition
func (c *MakeMigrationsCommand) Definition() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "makemigrations <name>",
		Short: "Create a new migration file",
		Long:  "Create a sequential migration file (for example, 000001_name.sql). Use --auto to generate SQL from models.",
		Args:  cobra.ExactArgs(1),
	}
	cmd.Flags().String("path", "./migrations", "Path to migrations directory")
	cmd.Flags().String("models", "./models", "Directory containing model definitions (used with --auto)")
	cmd.Flags().Bool("with-down", false, "Include a rollback section")
	cmd.Flags().Bool("auto", false, "Generate SQL from models automatically")
	cmd.Flags().Bool("empty", false, "Create an empty migration file")
	cmd.Flags().Bool("merge", false, "Create a merge template for a version gap")
	cmd.Flags().Bool("verbose", false, "Reserved for future diagnostic output")
	return cmd
}

// Execute runs the command logic.
func (c *MakeMigrationsCommand) Execute(ctx *core.Context, args []string) error {
	cmd := ctx.Cmd
	dir := migrationPath(cmd)
	out := cmd.OutOrStdout()
	withDown, _ := cmd.Flags().GetBool("with-down")
	merge, _ := cmd.Flags().GetBool("merge")
	auto, _ := cmd.Flags().GetBool("auto")

	before, err := loadCatalog(dir)
	if err != nil {
		return err
	}
	name := args[0]
	var upSQL, downSQL string
	switch {
	case merge:
		left, right := migrationGap(before)
		if left == 0 {
			fmt.Fprintln(out, "No migration conflicts detected")
			return nil
		}
		name = fmt.Sprintf("merge_%06d_%06d", left, right)
		upSQL = fmt.Sprintf("-- Merge migration for versions %06d and %06d\n\n-- Add your merge logic here\n", left, right)
	case auto:
		models, _ := cmd.Flags().GetString("models")
		if models == "" {
			models = "./models"
		}
		gen, err := generate.NewMigrationGeneratorForDriver(models, dir, migratecore.Driver(ctx.Config.GetDriver()))
		if err != nil {
			return err
		}
		if err := gen.GenerateMigrationsWithOptions(name, generate.GenerateOptions{WithDown: withDown}); err != nil {
			return fmt.Errorf("failed to generate migrations: %w", err)
		}
		return printGeneratedMigrations(ctx, dir, before)
	}
	if withDown {
		downSQL = "-- Add your rollback SQL here"
	}
	path, err := createMigrationFile(dir, name, upSQL, downSQL, before)
	if err != nil {
		return fmt.Errorf("failed to create migration file: %w", err)
	}
	fmt.Fprintf(out, "✓ Created migration file %s\n", path)
	return nil
}

func printGeneratedMigrations(ctx *core.Context, dir string, before []sqlfile.ParsedFile) error {
	after, err := loadCatalog(dir)
	if err != nil {
		return err
	}
	seen := make(map[string]bool, len(before))
	for _, file := range before {
		seen[file.Filename] = true
	}

	out := ctx.Cmd.OutOrStdout()
	wrote := false
	for _, file := range after {
		if seen[file.Filename] {
			continue
		}
		wrote = true
		fmt.Fprintf(out, "✓ Generated migration file %s\n", filepath.Join(dir, file.Filename))
		operations, err := parse.DestructiveOperations(file.UpSQL)
		if err != nil {
			return fmt.Errorf("inspect generated migration %s: %w", file.Filename, err)
		}
		for _, operation := range operations {
			fmt.Fprintf(out, "Warning: %s contains destructive operation %s\n", file.Filename, operation)
		}
	}
	if !wrote {
		fmt.Fprintln(out, "No changes detected; no migration written")
	}
	return nil
}
