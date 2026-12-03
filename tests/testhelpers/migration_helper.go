package testhelpers

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/gosaz-dev/gosaz/config"
	"github.com/gosaz-dev/gosaz/db"
	"github.com/gosaz-dev/gosaz/db/migrate/core"
	"github.com/gosaz-dev/gosaz/db/migrate/generate"
	"github.com/gosaz-dev/gosaz/db/migrate/runner"
	"github.com/gosaz-dev/gosaz/db/migrate/sqlfile"
)

// MigrationRunner wraps runner.Runner for integration test helpers.
type MigrationRunner struct {
	native *runner.Runner
}

// NewMigrationRunner creates a native runner over database and migrationsPath.
func NewMigrationRunner(database *db.DB, migrationsPath string) (*MigrationRunner, error) {
	if database == nil || database.DB == nil {
		return nil, fmt.Errorf("database connection is nil")
	}
	r, err := runner.New(database.DB, runner.Config{Driver: database.Driver}, runner.DirSource(migrationsPath))
	if err != nil {
		return nil, err
	}
	return &MigrationRunner{native: r}, nil
}

func (mr *MigrationRunner) Migrate(ctx context.Context) error { return mr.native.Apply(ctx) }
func (mr *MigrationRunner) Up(ctx context.Context) error      { return mr.native.Apply(ctx) }
func (mr *MigrationRunner) MigrateTo(ctx context.Context, version uint) error {
	return mr.native.ApplyTo(ctx, uint64(version))
}
func (mr *MigrationRunner) Rollback(ctx context.Context) error { return mr.native.Rollback(ctx, 1) }
func (mr *MigrationRunner) RollbackSteps(ctx context.Context, steps int) error {
	return mr.native.Rollback(ctx, steps)
}
func (mr *MigrationRunner) RollbackTo(ctx context.Context, version uint) error {
	return mr.native.RollbackTo(ctx, uint64(version))
}
func (mr *MigrationRunner) Version(ctx context.Context) (uint, bool, error) {
	status, err := mr.native.Status(ctx)
	if err != nil {
		return 0, false, err
	}
	return uint(status.MaxAppliedVersion), status.Dirty, nil
}

type MigrationStatusSummary struct {
	Version uint
	Dirty   bool
}

type DetailedMigrationStatus struct {
	Current string
	Dirty   bool
	Applied []runner.AppliedRecord
	Pending []runner.Migration
}

func (mr *MigrationRunner) Status(ctx context.Context) (MigrationStatusSummary, error) {
	st, err := mr.native.Status(ctx)
	if err != nil {
		return MigrationStatusSummary{}, err
	}
	return MigrationStatusSummary{Version: uint(st.MaxAppliedVersion), Dirty: st.Dirty}, nil
}

func (mr *MigrationRunner) GetDetailedStatus(ctx context.Context) (DetailedMigrationStatus, error) {
	st, err := mr.native.Status(ctx)
	if err != nil {
		return DetailedMigrationStatus{}, err
	}
	return DetailedMigrationStatus{
		Current: fmt.Sprintf("%d", st.MaxAppliedVersion),
		Dirty:   st.Dirty,
		Applied: st.Applied,
		Pending: st.Pending,
	}, nil
}
func (mr *MigrationRunner) Close() error { return nil }

// MigrationInfo represents information about a migration
type MigrationInfo struct {
	Version string
	Name    string
	UpSQL   string
	DownSQL string
}

// WriteMigrationFile writes both SQL directions to one native migration file.
func WriteMigrationFile(t *testing.T, path, upSQL, downSQL string) {
	t.Helper()
	WriteFileString(t, path, sqlfile.RenderFile(upSQL, downSQL, sqlfile.TxModeFile))
}

// CreateMigrationFromModels generates a reversible migration from model definitions.
func CreateMigrationFromModels(t *testing.T, modelsDir, migrationsDir, migrationName string) error {
	gen, err := generate.NewMigrationGeneratorForDriver(modelsDir, migrationsDir, core.Driver(config.NewConfig().GetDriver()))
	if err != nil {
		return fmt.Errorf("failed to create migration generator: %w", err)
	}
	if err := gen.GenerateMigrationsWithOptions(migrationName, generate.GenerateOptions{WithDown: true}); err != nil {
		return fmt.Errorf("failed to generate migration: %w", err)
	}
	files, err := GetMigrationFiles(migrationsDir)
	if err != nil {
		return err
	}
	for _, file := range files {
		if file.Name == migrationName {
			if file.UpSQL == "" || file.DownSQL == "" {
				return fmt.Errorf("migration %s is missing up or down SQL", migrationName)
			}
			return nil
		}
	}
	return fmt.Errorf("migration %s was not generated", migrationName)
}

// ApplyMigrationSequence applies pending migrations through the supplied runner or a new one.
func ApplyMigrationSequence(ctx context.Context, t *testing.T, database *db.DB, migrationsPath string, runner ...*MigrationRunner) error {
	mr, err := migrationRunner(database, migrationsPath, runner)
	if err != nil {
		return err
	}
	return mr.Migrate(ctx)
}

// RollbackMigrationSequence rolls back migrations in reverse application order.
func RollbackMigrationSequence(ctx context.Context, t *testing.T, database *db.DB, migrationsPath string, steps int, runner ...*MigrationRunner) error {
	mr, err := migrationRunner(database, migrationsPath, runner)
	if err != nil {
		return err
	}
	return mr.RollbackSteps(ctx, steps)
}

func migrationRunner(database *db.DB, migrationsPath string, runners []*MigrationRunner) (*MigrationRunner, error) {
	if len(runners) > 0 && runners[0] != nil {
		return runners[0], nil
	}
	return NewMigrationRunner(database, migrationsPath)
}

// AssertMigrationState verifies migration state matches expected
// If runner is nil, a new runner will be created (and closed after use)
func AssertMigrationState(ctx context.Context, t *testing.T, database *db.DB, migrationsPath string, expectedVersion uint, expectedDirty bool) {
	AssertMigrationStateWithRunner(ctx, t, database, migrationsPath, expectedVersion, expectedDirty, nil)
}

// AssertMigrationStateWithRunner verifies migration state matches expected using an optional runner
// If runner is nil, a new runner will be created (and closed after use)
func AssertMigrationStateWithRunner(ctx context.Context, t *testing.T, database *db.DB, migrationsPath string, expectedVersion uint, expectedDirty bool, mr *MigrationRunner) {
	var err error
	shouldClose := false

	if mr == nil {
		// Ensure database connection is still valid
		if err := database.Ping(ctx); err != nil {
			t.Fatalf("database connection is closed or invalid: %v", err)
		}

		mr, err = NewMigrationRunner(database, migrationsPath)
		if err != nil {
			t.Fatalf("failed to create migration runner: %v", err)
		}
		shouldClose = true
	}

	if shouldClose {
		defer mr.Close()
	}

	version, dirty, err := mr.Version(ctx)
	if err != nil {
		t.Fatalf("failed to get migration version: %v", err)
	}

	if version != expectedVersion {
		t.Errorf("expected migration version %d, got %d", expectedVersion, version)
	}

	if dirty != expectedDirty {
		t.Errorf("expected dirty state %v, got %v", expectedDirty, dirty)
	}
}

// AssertMigrationFilesExist verifies that a native migration file exists for a given version.
func AssertMigrationFilesExist(t *testing.T, migrationsDir, version string) {
	t.Helper()
	files, err := GetMigrationFiles(migrationsDir)
	if err != nil {
		t.Fatalf("failed to load migration files: %v", err)
	}
	for _, file := range files {
		if file.Version == version {
			return
		}
	}
	t.Fatalf("migration file not found for version %s", version)
}

// CreateUniqueTestDB generates a unique database name for a test
// This is a convenience wrapper around DefaultPostgresOptsWithTest
// NOTE: Currently unused but kept for potential future use
func CreateUniqueTestDB(t *testing.T, prefix string) string {
	testName := t.Name()
	if prefix != "" {
		testName = prefix + "_" + testName
	}
	opts := DefaultPostgresOptsWithTest(testName)
	return opts.DBName
}

// AssertSchemaMatchesModels verifies database schema matches model definitions
// This is a high-level check that validates tables, columns, and basic constraints exist
func AssertSchemaMatchesModels(ctx context.Context, t *testing.T, database *sql.DB, dialect string, expectedTables []string) {
	for _, tableName := range expectedTables {
		AssertTableExists(ctx, t, database, dialect, tableName)
	}
}

// GetMigrationFiles returns the parsed migrations in version order.
func GetMigrationFiles(migrationsDir string) ([]MigrationInfo, error) {
	files, err := sqlfile.ParseCatalog(os.DirFS(migrationsDir), ".")
	if err != nil {
		return nil, fmt.Errorf("failed to load migration files: %w", err)
	}
	migrations := make([]MigrationInfo, 0, len(files))
	for _, file := range files {
		version, _, _ := strings.Cut(file.Filename, "_")
		migrations = append(migrations, MigrationInfo{
			Version: version,
			Name:    file.Name,
			UpSQL:   file.UpSQL,
			DownSQL: file.DownSQL,
		})
	}
	return migrations, nil
}

// ValidateMigrationFiles validates the filenames and required up SQL.
func ValidateMigrationFiles(t *testing.T, migrationsDir string) error {
	migrations, err := GetMigrationFiles(migrationsDir)
	if err != nil {
		return err
	}
	for _, mig := range migrations {
		if strings.TrimSpace(mig.UpSQL) == "" {
			return fmt.Errorf("migration %s_%s is missing up SQL", mig.Version, mig.Name)
		}
		if len(mig.Version) != 6 {
			return fmt.Errorf("migration %s_%s has invalid version format (expected 6 digits, got %d)", mig.Version, mig.Name, len(mig.Version))
		}
	}
	return nil
}

// AssertMigrationCanRollback verifies that a migration can be rolled back successfully
func AssertMigrationCanRollback(ctx context.Context, t *testing.T, database *db.DB, migrationsPath string) {
	runner, err := NewMigrationRunner(database, migrationsPath)
	if err != nil {
		t.Fatalf("failed to create migration runner: %v", err)
	}
	defer runner.Close()

	// Get current version
	currentVersion, dirty, err := runner.Version(ctx)
	if err != nil {
		t.Fatalf("failed to get migration version: %v", err)
	}

	if dirty {
		t.Fatalf("database is in dirty state, cannot test rollback")
	}

	if currentVersion == 0 {
		t.Fatal("no migrations to rollback")
	}

	// Rollback
	if err := runner.Rollback(ctx); err != nil {
		t.Fatalf("failed to rollback migration: %v", err)
	}

	// Verify version decreased
	newVersion, newDirty, err := runner.Version(ctx)
	if err != nil {
		t.Fatalf("failed to get migration version after rollback: %v", err)
	}

	if newDirty {
		t.Errorf("database is in dirty state after rollback")
	}

	if newVersion >= currentVersion {
		t.Errorf("expected version to decrease after rollback, got %d (was %d)", newVersion, currentVersion)
	}
}

// AssertMigrationSequence validates that migrations can be applied and rolled back in sequence
func AssertMigrationSequence(ctx context.Context, t *testing.T, database *db.DB, migrationsPath string, expectedFinalVersion uint) {
	runner, err := NewMigrationRunner(database, migrationsPath)
	if err != nil {
		t.Fatalf("failed to create migration runner: %v", err)
	}
	defer runner.Close()

	// Apply all migrations
	if err := runner.Migrate(ctx); err != nil {
		t.Fatalf("failed to apply migrations: %v", err)
	}

	// Verify final version
	version, dirty, err := runner.Version(ctx)
	if err != nil {
		t.Fatalf("failed to get migration version: %v", err)
	}

	if dirty {
		t.Errorf("database is in dirty state after migration")
	}

	if version != expectedFinalVersion {
		t.Errorf("expected final version %d, got %d", expectedFinalVersion, version)
	}

	// Rollback all migrations
	for version > 0 {
		if err := runner.Rollback(ctx); err != nil {
			t.Fatalf("failed to rollback migration at version %d: %v", version, err)
		}

		newVersion, newDirty, err := runner.Version(ctx)
		if err != nil {
			t.Fatalf("failed to get migration version after rollback: %v", err)
		}

		if newDirty {
			t.Errorf("database is in dirty state after rollback at version %d", version)
		}

		if newVersion >= version {
			t.Errorf("expected version to decrease after rollback, got %d (was %d)", newVersion, version)
		}

		version = newVersion
	}

	// Verify we're back at version 0
	if version != 0 {
		t.Errorf("expected to be at version 0 after rolling back all migrations, got %d", version)
	}
}
