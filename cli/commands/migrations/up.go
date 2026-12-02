package migrations

import (
	"errors"
	"fmt"
	"io"
	"net/url"
	"path/filepath"
	"strings"

	auditmigrations "github.com/forgego/forge/audit/migrations"
	"github.com/forgego/forge/cli/core"
	"github.com/forgego/forge/db"
	"github.com/forgego/forge/db/migrate/runner"
	"github.com/forgego/forge/internal/embeddedmigrate"
	"github.com/spf13/cobra"
)

// UpCommand applies pending framework, identity, audit, and application migrations.
type UpCommand struct{}

func NewUpCommand() *UpCommand { return &UpCommand{} }

func addApplyFlags(cmd *cobra.Command) {
	cmd.Flags().String("path", "./migrations", "Path to migrations directory")
	cmd.Flags().String("schema", "", "PostgreSQL schema for migration ledger and advisory lock (default public)")
	cmd.Flags().Bool("allow-destructive", false, "Apply migrations that delete data")
	cmd.Flags().Bool("allow-out-of-order", false, "Apply pending versions lower than an applied version")
	cmd.Flags().String("direct-dsn", "", "Use a direct PostgreSQL connection for all migration streams")
	cmd.Flags().Duration("lock-wait", 0, "Advisory lock wait timeout across all streams (default 15m)")
	cmd.Flags().Duration("ddl-lock-timeout", 0, "PostgreSQL SET LOCAL lock_timeout per migration")
	cmd.Flags().Duration("statement-timeout", 0, "PostgreSQL statement timeout per migration (default connection setting)")
	cmd.Flags().Bool("identity", false, "Include built-in identity migrations (defaults to identity.enabled)")
}

func (c *UpCommand) Definition() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "up",
		Short:   "Apply pending migrations",
		Aliases: []string{"apply"},
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := core.NewContext()
			ctx.Cmd = cmd
			return c.Execute(ctx, args)
		},
	}
	addApplyFlags(cmd)
	cmd.Flags().Bool("dry-run", false, "Preview migrations without applying them")
	return cmd
}

func (c *UpCommand) Execute(ctx *core.Context, args []string) error {
	dryRun, _ := ctx.Cmd.Flags().GetBool("dry-run")
	return executeApply(ctx, dryRun, nil)
}

func executeApply(ctx *core.Context, dryRun bool, target *uint64) error {
	cmd := ctx.Cmd
	cmdCtx := commandContext(cmd)
	directDSN, _ := cmd.Flags().GetString("direct-dsn")
	schema, _ := cmd.Flags().GetString("schema")
	allowDestructive, _ := cmd.Flags().GetBool("allow-destructive")
	allowOutOfOrder, _ := cmd.Flags().GetBool("allow-out-of-order")
	lockWait, _ := cmd.Flags().GetDuration("lock-wait")
	ddlLockTimeout, _ := cmd.Flags().GetDuration("ddl-lock-timeout")
	statementTimeout, _ := cmd.Flags().GetDuration("statement-timeout")
	includeIdentity := ctx.Config.Viper.GetBool("identity.enabled")
	if cmd.Flags().Changed("identity") {
		includeIdentity, _ = cmd.Flags().GetBool("identity")
	}
	driver := ctx.Config.GetDriver()
	if directDSN != "" && driver != "postgres" && driver != "postgresql" {
		return fmt.Errorf("--direct-dsn requires PostgreSQL")
	}
	if lockWait < 0 || ddlLockTimeout < 0 || statementTimeout < 0 {
		return fmt.Errorf("migration timeouts cannot be negative")
	}

	path := migrationPath(cmd)
	files, err := loadMigrations(path)
	if err != nil {
		return err
	}
	if target != nil {
		if err := ensureTargetExists(files, *target); err != nil {
			return err
		}
	}

	out := cmd.OutOrStdout()
	database, err := openUpDatabase(ctx, directDSN, dryRun)
	if err != nil {
		if dryRun {
			fmt.Fprintln(out, "Database unavailable. Previewing all application files.")
			printDryRun(out, files, includeIdentity)
			return nil
		}
		return err
	}
	defer database.Close()

	app, err := runner.New(database.DB, runner.Config{
		Driver: database.Driver, Schema: schema, AllowDestructive: allowDestructive,
		AllowOutOfOrder: allowOutOfOrder, LockWait: lockWait,
		DDLLockTimeout: ddlLockTimeout, StatementTimeout: statementTimeout,
	}, runner.SliceSource(files))
	if err != nil {
		return err
	}
	plan, planErr := app.Plan(cmdCtx)
	if dryRun {
		printDryRun(out, plan.Pending, includeIdentity)
	}
	if planErr != nil {
		// For `migrate to <target>`, only fail if a destructive migration is within target.
		if target == nil || !errors.Is(planErr, runner.ErrDestructiveBlocked) {
			return applyPlanError(plan, planErr)
		}
	}
	if dryRun {
		return nil
	}
	if target != nil && *target < plan.MaxAppliedVersion {
		return fmt.Errorf("target version %d is below current version %d; use 'forge migrate rollback --to %d'", *target, plan.MaxAppliedVersion, *target)
	}

	streamOpts := embeddedmigrate.Options{
		Schema: schema, LockWait: lockWait, DDLLockTimeout: ddlLockTimeout, StatementTimeout: statementTimeout,
	}
	if err := applyFrameworkMigrations(cmdCtx, ctx.Config, database, out, streamOpts); err != nil {
		return err
	}
	if includeIdentity {
		if err := applyIdentityMigrations(cmdCtx, database, out, streamOpts); err != nil {
			return err
		}
	}
	if err := auditmigrations.MigrateWithOptions(cmdCtx, database, streamOpts); err != nil {
		return fmt.Errorf("audit migrations: %w", err)
	}
	if len(files) == 0 {
		fmt.Fprintf(out, "No application migrations in %s\n", path)
		return nil
	}
	if target != nil {
		if err := app.ApplyTo(cmdCtx, *target); err != nil {
			return applyPlanError(plan, fmt.Errorf("application migration failed: %w", err))
		}
		fmt.Fprintf(out, "✓ Application migrations at version %d\n", *target)
		return nil
	}
	if err := app.Apply(cmdCtx); err != nil {
		return applyPlanError(plan, fmt.Errorf("application migration failed: %w", err))
	}

	fmt.Fprintln(out, "✓ Migrations applied successfully")
	return nil
}

func ensureTargetExists(files []runner.Migration, target uint64) error {
	for _, f := range files {
		if f.Version == target {
			return nil
		}
	}
	return fmt.Errorf("target version %d does not exist in migration files", target)
}

func openUpDatabase(ctx *core.Context, directDSN string, dryRun bool) (*db.DB, error) {
	if directDSN != "" {
		database, err := db.NewDBWithDriver("postgres", directDSN)
		if err != nil {
			// A parse or connection error could contain DSN credentials.
			return nil, fmt.Errorf("failed to connect using --direct-dsn")
		}
		return database, nil
	}
	driver := ctx.Config.GetDriver()
	if dryRun && (driver == "sqlite3" || driver == "sqlite") {
		name := ctx.Config.GetString("database.name", "forge")
		if name == ":memory:" {
			return db.NewDBWithDriver(driver, name)
		}
		var dsn *url.URL
		var err error
		if strings.HasPrefix(name, "file:") {
			dsn, err = url.Parse(name)
		} else {
			var path string
			path, err = filepath.Abs(name)
			dsn = &url.URL{Scheme: "file", Path: path}
		}
		if err != nil {
			return nil, err
		}
		query := dsn.Query()
		query.Set("mode", "ro")
		dsn.RawQuery = query.Encode()
		return db.NewDBWithDriver(driver, dsn.String())
	}
	return db.NewDBFromConfig(ctx.Config)
}

func applyPlanError(plan runner.PlanResult, err error) error {
	switch {
	case errors.Is(err, runner.ErrDestructiveBlocked):
		var found []string
		for _, file := range plan.Pending {
			for _, operation := range plan.Destructive[file.Version] {
				found = append(found, fmt.Sprintf("%06d_%s.sql: %s", file.Version, file.Name, operation))
			}
		}
		return fmt.Errorf("%w: requires --allow-destructive:\n  %s", runner.ErrDestructiveBlocked, strings.Join(found, "\n  "))
	case errors.Is(err, runner.ErrOutOfOrder):
		return fmt.Errorf("%w; use --allow-out-of-order to apply these versions", err)
	default:
		return err
	}
}

func printDryRun(out io.Writer, pending []runner.Migration, includeIdentity bool) {
	fmt.Fprintln(out, "Dry-run mode: Preview of migrations that would be applied:")
	fmt.Fprintln(out, "  Framework store tables are migrated first if pending")
	if includeIdentity {
		fmt.Fprintln(out, "  Identity tables are migrated next if pending")
	}
	fmt.Fprintln(out, "  Audit log tables are migrated before application tables if pending")
	if len(pending) == 0 {
		fmt.Fprintln(out, "  No pending application migrations")
	}
	for _, file := range pending {
		fmt.Fprintf(out, "\n  Migration %06d_%s.sql\n", file.Version, file.Name)
		lines := strings.Split(file.UpSQL, "\n")
		for _, line := range lines[:min(len(lines), 20)] {
			fmt.Fprintf(out, "    %s\n", line)
		}
		if len(lines) > 20 {
			fmt.Fprintf(out, "    ... (%d more lines)\n", len(lines)-20)
		}
	}
	fmt.Fprintln(out, "\n(No changes were made to the database)")
}
