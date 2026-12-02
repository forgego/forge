package db

import (
	"context"
	"database/sql"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/forgego/forge/db/migrate/execute"
	"github.com/forgego/forge/db/migrate/runner"
	"github.com/forgego/forge/db/migrate/sqlfile"
	"github.com/stretchr/testify/require"
)

func TestNewMigrationRunner_NilDB(t *testing.T) {
	runner, err := NewMigrationRunner(nil, t.TempDir())
	if err == nil {
		t.Fatal("expected error for nil database, got nil")
	}
	if runner != nil {
		t.Fatalf("expected nil runner for nil database, got %#v", runner)
	}
	if err.Error() != "database connection is nil" {
		t.Fatalf("expected nil-database error, got %q", err.Error())
	}
}

func TestMigrationRunnerForceRejectsVersionAboveMaxInt(t *testing.T) {
	runner := &MigrationRunner{}

	err := runner.Force(context.Background(), uint(math.MaxInt)+1)

	require.EqualError(t, err, "migration version exceeds maximum supported value")
}

func TestNewMigrationRunner_UsesDatabaseDriver(t *testing.T) {
	t.Setenv("FORGE_DATABASE_DRIVER", "postgres")

	dbPath := filepath.Join(t.TempDir(), "m.db")
	database, err := NewDBWithDriver("sqlite3", dbPath)
	require.NoError(t, err)
	defer database.Close()

	migrationsDir := t.TempDir()
	writeMigration(t, migrationsDir, "000001_init", "CREATE TABLE t(id INTEGER);", "DROP TABLE t;")

	runner, err := NewMigrationRunner(database, migrationsDir)
	require.NoError(t, err)
	require.NotNil(t, runner)

	err = runner.Up(context.Background())
	require.NoError(t, err)

	var count int
	err = database.QueryRow("SELECT COUNT(*) FROM t").Scan(&count)
	require.NoError(t, err)
}

func TestNewMigrationRunner_EmptyDriver(t *testing.T) {
	sqlDB, err := sql.Open("sqlite3", ":memory:")
	require.NoError(t, err)
	defer sqlDB.Close()

	database := &DB{DB: sqlDB, Driver: ""}
	migrationsDir := t.TempDir()
	err = os.WriteFile(filepath.Join(migrationsDir, "000001_init.sql"), []byte("CREATE TABLE t(id INTEGER);"), 0644)
	require.NoError(t, err)

	runner, err := NewMigrationRunner(database, migrationsDir)
	require.Error(t, err)
	require.Nil(t, runner)
	require.Contains(t, err.Error(), "database driver is unknown")
}

func TestMigrationRunner_RollbackSteps(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "test_rollback.db")
	database, err := NewDBWithDriver("sqlite3", dbPath)
	require.NoError(t, err)
	defer database.Close()

	migrationsDir := t.TempDir()
	writeMigration(t, migrationsDir, "000001_first", "CREATE TABLE t1(id INTEGER);", "DROP TABLE t1;")
	writeMigration(t, migrationsDir, "000002_second", "CREATE TABLE t2(id INTEGER);", "DROP TABLE t2;")
	writeMigration(t, migrationsDir, "000003_third", "CREATE TABLE t3(id INTEGER);", "DROP TABLE t3;")

	runner, err := NewMigrationRunner(database, migrationsDir)
	require.NoError(t, err)

	ctx := context.Background()

	// Invalid step counts return error
	require.Error(t, runner.RollbackSteps(ctx, 0))
	require.Error(t, runner.RollbackSteps(ctx, -1))

	// Migrate all 3 steps
	require.NoError(t, runner.Migrate(ctx))

	v, dirty, err := runner.Version(ctx)
	require.NoError(t, err)
	require.False(t, dirty)
	require.Equal(t, uint(3), v)

	// Rollback 2 steps
	require.NoError(t, runner.RollbackSteps(ctx, 2))

	v, dirty, err = runner.Version(ctx)
	require.NoError(t, err)
	require.False(t, dirty)
	require.Equal(t, uint(1), v)
}

func TestMigrationRunner_RollbackTo_RejectsUnknownTargetVersion(t *testing.T) {
	// A file added below the current version is pending and cannot be a rollback target.
	database, err := NewDBWithDriver("sqlite3", filepath.Join(t.TempDir(), "test_rollback_target.db"))
	require.NoError(t, err)
	defer database.Close()

	ctx := context.Background()
	migrationsDir := t.TempDir()

	// Create only versions 1 and 3 (gap at version 2)
	writeMigration(t, migrationsDir, "000001_first", "CREATE TABLE t1(id INTEGER);", "DROP TABLE t1;")
	writeMigration(t, migrationsDir, "000003_third", "CREATE TABLE t3(id INTEGER);", "DROP TABLE t3;")

	// Build runner with only versions 1 and 3
	runner, err := NewMigrationRunner(database, migrationsDir)
	require.NoError(t, err)

	// Apply both migrations (1 and 3)
	require.NoError(t, runner.Migrate(ctx))

	v, dirty, err := runner.Version(ctx)
	require.NoError(t, err)
	require.False(t, dirty)
	require.Equal(t, uint(3), v)

	// NOW add version 2 migration file to the directory (after runner construction)
	writeMigration(t, migrationsDir, "000002_second", "CREATE TABLE t2(id INTEGER);", "DROP TABLE t2;")

	// An unapplied target must leave both applied versions intact.
	err = runner.RollbackTo(ctx, 2)
	require.Error(t, err)
	require.ErrorContains(t, err, "target version 2 is not applied")

	// Version should remain at 3 (no rollback occurred due to error)
	v, dirty, err = runner.Version(ctx)
	require.NoError(t, err)
	require.False(t, dirty)
	require.Equal(t, uint(3), v, "version should not change when rollback target is unknown to runner")
}

func TestMigrationRunner_OutOfOrderMigrationDetected(t *testing.T) {
	database, err := NewDBWithDriver("sqlite3", filepath.Join(t.TempDir(), "test_ooo.db"))
	require.NoError(t, err)
	defer database.Close()

	ctx := context.Background()
	migrationsDir := t.TempDir()

	// Create and apply migrations 1 and 3 (gap at version 2)
	writeMigration(t, migrationsDir, "000001_first", "CREATE TABLE t1(id INTEGER);", "DROP TABLE t1;")
	writeMigration(t, migrationsDir, "000003_third", "CREATE TABLE t3(id INTEGER);", "DROP TABLE t3;")

	migrations, err := NewMigrationRunner(database, migrationsDir)
	require.NoError(t, err)

	require.NoError(t, migrations.Migrate(ctx))

	v, dirty, err := migrations.Version(ctx)
	require.NoError(t, err)
	require.False(t, dirty)
	require.Equal(t, uint(3), v)

	// Add an unapplied migration whose version sorts below current version 3
	writeMigration(t, migrationsDir, "000002_second", "CREATE TABLE t2(id INTEGER);", "DROP TABLE t2;")

	// The same runner sees catalog changes on the next operation.
	err = migrations.Migrate(ctx)
	require.Error(t, err)
	require.ErrorIs(t, err, ErrOutOfOrderMigration)
	require.ErrorIs(t, err, runner.ErrOutOfOrder)

	// GetDetailedStatus must report it under OutOfOrder, not Applied
	detailed, err := migrations.GetDetailedStatus(ctx)
	require.NoError(t, err)
	require.Contains(t, detailed.OutOfOrder, "[000002] second")
	require.NotContains(t, detailed.Applied, "[000002] second")

	// Database version must remain at 3
	v, dirty, err = migrations.Version(ctx)
	require.NoError(t, err)
	require.False(t, dirty)
	require.Equal(t, uint(3), v)
}

func TestNewMigrationRunner_EmptyDirectory(t *testing.T) {
	database, err := NewDBWithDriver("sqlite3", ":memory:", WithMaxOpenConns(1))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, database.Close()) })

	migrations, err := NewMigrationRunner(database, t.TempDir())
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, migrations.Close()) })
	status, err := migrations.Status(context.Background())
	require.NoError(t, err)
	require.Equal(t, &MigrationStatus{}, status)
	require.NoError(t, migrations.Up(context.Background()))
}

func writeMigration(t *testing.T, dir, name, up, down string) {
	t.Helper()
	require.NoError(t, os.WriteFile(filepath.Join(dir, name+".sql"),
		[]byte(sqlfile.RenderFile(up, down, sqlfile.TxModeFile)), 0o644))
}

func TestMigrationRunner_ChecksumTracksUpSection(t *testing.T) {
	database, err := NewDBWithDriver("sqlite3", ":memory:", WithMaxOpenConns(1))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, database.Close()) })
	ctx := context.Background()
	dir := t.TempDir()
	writeMigration(t, dir, "000001_init", "CREATE TABLE widgets (id INT);", "DROP TABLE widgets;")
	migrations, err := NewMigrationRunner(database, dir)
	require.NoError(t, err)
	require.NoError(t, migrations.Up(ctx))

	writeMigration(t, dir, "000001_init", "CREATE TABLE widgets (id INT);", "DROP TABLE IF EXISTS widgets;")
	require.NoError(t, migrations.Up(ctx))
	writeMigration(t, dir, "000001_init", "CREATE TABLE widgets (id TEXT);", "DROP TABLE IF EXISTS widgets;")
	writeMigration(t, dir, "000002_next", "CREATE TABLE next (id INT);", "")
	err = migrations.Up(ctx)
	require.ErrorIs(t, err, ErrChecksumBaselineBlocked)
	require.ErrorIs(t, err, runner.ErrChecksumMismatch)
	status, err := migrations.Status(ctx)
	require.NoError(t, err)
	require.Equal(t, &MigrationStatus{Version: 1}, status)
}

func TestMigrationRunner_DestructiveApproval(t *testing.T) {
	database, err := NewDBWithDriver("sqlite3", ":memory:", WithMaxOpenConns(1))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, database.Close()) })
	ctx := context.Background()
	dir := t.TempDir()
	writeMigration(t, dir, "000001_init", "CREATE TABLE widgets (id INT);", "")
	migrations, err := NewMigrationRunner(database, dir)
	require.NoError(t, err)
	require.NoError(t, migrations.Up(ctx))
	writeMigration(t, dir, "000002_drop", "DROP TABLE widgets;", "")
	require.ErrorIs(t, migrations.Up(ctx), runner.ErrDestructiveBlocked)
	require.NoError(t, migrations.Up(execute.WithDestructiveOperationsAllowed(ctx)))
}

func TestMigrationRunner_RejectsLegacyLedger(t *testing.T) {
	database, err := NewDBWithDriver("sqlite3", ":memory:", WithMaxOpenConns(1))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, database.Close()) })
	ctx := context.Background()
	_, err = database.ExecContext(ctx, "CREATE TABLE schema_migrations (version BIGINT, dirty BOOLEAN)")
	require.NoError(t, err)
	migrations, err := NewMigrationRunner(database, t.TempDir())
	require.NoError(t, err)
	require.ErrorIs(t, migrations.Up(ctx), runner.ErrLegacyLedger)
	var nativeTables int
	require.NoError(t, database.QueryRowContext(ctx,
		"SELECT count(*) FROM sqlite_master WHERE name = 'forge_migrations'").Scan(&nativeTables))
	require.Zero(t, nativeTables)
}
