package migrations

import (
	"errors"
	"fmt"
	"io"
	"strings"

	auditmigrations "github.com/gosaz-dev/gosaz/audit/migrations"
	"github.com/gosaz-dev/gosaz/cli/core"
	"github.com/gosaz-dev/gosaz/db/migrate/runner"
	"github.com/gosaz-dev/gosaz/internal/embeddedmigrate"
	"github.com/spf13/cobra"
)

// UpCommand applies pending framework, identity, audit, and application migrations.
type UpCommand struct {
	sourceOpts SourceOptions
}

func NewUpCommand() *UpCommand { return &UpCommand{} }

func NewUpCommandWithSource(opts SourceOptions) *UpCommand {
	return &UpCommand{sourceOpts: opts}
}

func addApplyFlags(cmd *cobra.Command, embedded bool) {
	addLedgerFlags(cmd, embedded)
	cmd.Flags().Bool("allow-destructive", false, "Apply migrations that delete data")
	cmd.Flags().Bool("allow-out-of-order", false, "Apply pending versions lower than an applied version")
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
	addApplyFlags(cmd, c.sourceOpts.Embedded)
	cmd.Flags().Bool("dry-run", false, "Preview migrations without applying them")
	return cmd
}

func (c *UpCommand) Execute(ctx *core.Context, args []string) error {
	dryRun, _ := ctx.Cmd.Flags().GetBool("dry-run")
	return executeApply(ctx, c.sourceOpts, dryRun, nil, args)
}

func executeApply(ctx *core.Context, opts SourceOptions, dryRun bool, target *uint64, posArgs []string) error {
	cmd := ctx.Cmd
	cmdCtx := commandContext(cmd)
	if err := validateLedgerFlags(ctx, cmd, opts.Embedded); err != nil {
		return err
	}
	if delegated, err := maybeDelegateToApp(ctx, cmd, opts, posArgs); err != nil || delegated {
		return err
	}

	allowDestructive, _ := cmd.Flags().GetBool("allow-destructive")
	allowOutOfOrder, _ := cmd.Flags().GetBool("allow-out-of-order")
	includeIdentity := ctx.Config.Viper.GetBool("identity.enabled")
	if cmd.Flags().Changed("identity") {
		includeIdentity, _ = cmd.Flags().GetBool("identity")
	}

	src, err := resolveSource(cmd, opts)
	if err != nil {
		return err
	}
	files, err := src.Load()
	if err != nil {
		return err
	}
	if target != nil {
		if err := ensureTargetExists(files, *target); err != nil {
			return err
		}
	}

	out := cmd.OutOrStdout()
	database, err := openLedgerDB(ctx, cmd, dryRun)
	if err != nil {
		if dryRun {
			fmt.Fprintln(out, "Database unavailable. Previewing all application migrations.")
			printDryRun(out, files, includeIdentity)
			return nil
		}
		return err
	}
	defer database.Close()

	cfg := runnerConfigFromFlags(cmd, database.Driver, allowOutOfOrder)
	cfg.AllowDestructive = allowDestructive
	app, err := runner.New(database.DB, cfg, src)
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
		return fmt.Errorf("target version %d is below current version %d; use 'saz migrate rollback --to %d'", *target, plan.MaxAppliedVersion, *target)
	}

	streamOpts := embeddedmigrate.Options{
		Schema: cfg.Schema, LockWait: cfg.LockWait,
		DDLLockTimeout: cfg.DDLLockTimeout, StatementTimeout: cfg.StatementTimeout,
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
		fmt.Fprintf(out, "No application migrations in %s\n", migrationPath(cmd))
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
	return fmt.Errorf("target version %d does not exist in migration source", target)
}

func migrationFilename(m runner.Migration) string {
	if m.UpFunc != nil || m.UpBatchFunc != nil {
		return fmt.Sprintf("%06d_%s.go", m.Version, m.Name)
	}
	return fmt.Sprintf("%06d_%s.sql", m.Version, m.Name)
}

func applyPlanError(plan runner.PlanResult, err error) error {
	switch {
	case errors.Is(err, runner.ErrDestructiveBlocked):
		var found []string
		for _, file := range plan.Pending {
			for _, operation := range plan.Destructive[file.Version] {
				found = append(found, fmt.Sprintf("%s: %s", migrationFilename(file), operation))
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
		if file.UpFunc != nil || file.UpBatchFunc != nil {
			fmt.Fprintf(out, "\n  Migration %06d_%s.go (Go data migration, txmode=%s)\n", file.Version, file.Name, file.TxMode)
			continue
		}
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
