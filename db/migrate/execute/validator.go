package execute

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/forgego/forge/db/migrate/core"
	"github.com/forgego/forge/db/migrate/parse"
	"github.com/forgego/forge/db/migrate/runner"
	"github.com/forgego/forge/db/migrate/sqlfile"
	"github.com/forgego/forge/db/migrate/verify"
)

// MigrationValidator validates migrations before execution.
type MigrationValidator struct {
	validator *verify.Validator
}

type allowDestructiveKey struct{}

// WithDestructiveOperationsAllowed marks an explicitly confirmed migration run.
func WithDestructiveOperationsAllowed(ctx context.Context) context.Context {
	return context.WithValue(ctx, allowDestructiveKey{}, true)
}

// DestructiveOperationsAllowed reports whether the caller approved destructive SQL.
func DestructiveOperationsAllowed(ctx context.Context) bool {
	return ctx.Value(allowDestructiveKey{}) == true
}

func NewMigrationValidator() *MigrationValidator {
	return &MigrationValidator{validator: verify.NewValidator()}
}

// ValidateBeforeExecution checks a single-file migration's sections and up policy.
func (v *MigrationValidator) ValidateBeforeExecution(ctx context.Context, migrationPath string) error {
	file, err := readSQLFile(migrationPath)
	if err != nil {
		return err
	}
	return validateMigration(ctx, file)
}

func readSQLFile(migrationPath string) (sqlfile.ParsedFile, error) {
	// #nosec G304 -- migrationPath points to a migration SQL file selected by the caller.
	content, err := os.ReadFile(filepath.Clean(migrationPath))
	if err != nil {
		return sqlfile.ParsedFile{}, fmt.Errorf("read migration %q: %w", migrationPath, err)
	}
	return sqlfile.ParseFile(filepath.Base(migrationPath), string(content))
}

func validateMigration(ctx context.Context, file sqlfile.ParsedFile) error {
	if _, err := sqlfile.SplitStatements(file.UpSQL); err != nil {
		return fmt.Errorf("%s up: %w", file.Filename, err)
	}
	if _, err := sqlfile.SplitStatements(file.DownSQL); err != nil {
		return fmt.Errorf("%s down: %w", file.Filename, err)
	}
	operations, err := parse.DestructiveOperations(file.UpSQL)
	if err != nil {
		return fmt.Errorf("%s: check destructive operations: %w", file.Filename, err)
	}
	if len(operations) > 0 && !DestructiveOperationsAllowed(ctx) {
		return fmt.Errorf("%s: %w: %s", file.Filename, runner.ErrDestructiveBlocked, strings.Join(operations, ", "))
	}
	return nil
}

// ValidateMigrationPlan validates a migration plan before generation.
func (v *MigrationValidator) ValidateMigrationPlan(plan *core.MigrationPlan) error {
	return v.validator.ValidateMigration(plan)
}

// ValidateMigrationsDir validates the catalog and all migrations in it.
func (v *MigrationValidator) ValidateMigrationsDir(migrationsDir string) error {
	files, err := sqlfile.ParseCatalog(os.DirFS(migrationsDir), ".")
	if err != nil {
		return err
	}
	var failures []error
	for _, file := range files {
		if err := validateMigration(context.Background(), file); err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}
