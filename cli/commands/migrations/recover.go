package migrations

import (
	"fmt"
	"io"

	"github.com/forgego/forge/cli/core"
	"github.com/forgego/forge/db"
	"github.com/forgego/forge/db/migrate/runner"
	"github.com/spf13/cobra"
)

// RecoverCommand inspects and resolves incomplete application migrations.
type RecoverCommand struct{}

func NewRecoverCommand() *RecoverCommand { return &RecoverCommand{} }

func (c *RecoverCommand) Definition() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "recover",
		Short: "Inspect or resolve incomplete migrations",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := core.NewContext()
			ctx.Cmd = cmd
			return c.Execute(ctx, args)
		},
	}
	cmd.Flags().String("path", "./migrations", "Path to migrations directory")
	cmd.Flags().Bool("mark-applied", false, "Mark an incomplete version applied after verifying its up changes")
	cmd.Flags().Bool("delete-failed", false, "Remove an incomplete version after verifying its up changes are absent")
	cmd.Flags().Uint64("version", 0, "Version to resolve (required with either recovery action)")
	cmd.Flags().Bool("verify", false, "Verify applied versions against their recorded up checksums")
	cmd.MarkFlagsMutuallyExclusive("mark-applied", "delete-failed")
	return cmd
}

func (c *RecoverCommand) Execute(ctx *core.Context, args []string) error {
	cmd := ctx.Cmd
	if err := cmd.ValidateFlagGroups(); err != nil {
		return err
	}
	mark, _ := cmd.Flags().GetBool("mark-applied")
	remove, _ := cmd.Flags().GetBool("delete-failed")
	verify, _ := cmd.Flags().GetBool("verify")
	version, _ := cmd.Flags().GetUint64("version")
	if (mark || remove) && version == 0 {
		return fmt.Errorf("specify --version with the recovery action")
	}

	database, err := db.NewDBFromConfig(ctx.Config)
	if err != nil {
		return fmt.Errorf("failed to connect to database: %w", err)
	}
	defer database.Close()

	cmdCtx := commandContext(cmd)
	dir := migrationPath(cmd)
	out := cmd.OutOrStdout()
	// Incomplete entries can be inspected or deleted even if a source file needs repair.
	app, err := runner.New(database.DB, runner.Config{Driver: database.Driver}, runner.SliceSource(nil))
	if err != nil {
		return err
	}
	if mark {
		if err := verifyRecoverySource(ctx, app, dir, version); err != nil {
			return err
		}
		if err := app.Resolve(cmdCtx, version, runner.ResolveMarkApplied); err != nil {
			return err
		}
		fmt.Fprintf(out, "Migration %d marked applied.\n", version)
	}
	if remove {
		if err := app.Resolve(cmdCtx, version, runner.ResolveDeleteFailed); err != nil {
			return err
		}
		fmt.Fprintf(out, "Removed incomplete ledger entry for migration %d.\n", version)
	}
	if verify {
		return verifyLedger(ctx, database, dir)
	}
	if mark || remove {
		return nil
	}

	status, err := app.Status(cmdCtx)
	if err != nil {
		return err
	}
	if !status.Dirty {
		fmt.Fprintln(out, "Database migration state is clean.")
		return nil
	}
	for _, record := range status.Applied {
		if record.Status != "applied" {
			printLedgerRecord(out, record)
			printRecoveryCommands(out, dir, record.Version)
		}
	}
	return nil
}

func verifyRecoverySource(ctx *core.Context, app *runner.Runner, dir string, version uint64) error {
	status, err := app.Status(commandContext(ctx.Cmd))
	if err != nil {
		return err
	}
	for _, record := range status.Applied {
		if record.Version != version || record.Status == "applied" {
			continue
		}
		files, err := loadCatalog(dir)
		if err != nil {
			return err
		}
		for _, file := range files {
			if file.Version == version && file.UpChecksum == record.UpChecksum {
				return nil
			}
		}
		return fmt.Errorf("migration %d requires its original up checksum before it can be marked applied", version)
	}
	return fmt.Errorf("migration %d has no incomplete ledger entry", version)
}

func printRecoveryCommands(out io.Writer, dir string, version uint64) {
	fmt.Fprintf(out, "  After verifying the up changes are present: forge migrate recover --path %q --version %d --mark-applied\n", dir, version)
	fmt.Fprintf(out, "  After verifying the up changes are absent: forge migrate recover --path %q --version %d --delete-failed\n", dir, version)
}
