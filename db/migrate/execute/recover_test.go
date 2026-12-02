package execute

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"github.com/forgego/forge/db/migrate/runner"
	"github.com/stretchr/testify/require"
)

func openRecoveryDB(t *testing.T) *sql.DB {
	t.Helper()
	database, err := sql.Open("sqlite3", filepath.Join(t.TempDir(), "migration.sqlite"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, database.Close()) })
	return database
}

func setupRecovery(t *testing.T) (*sql.DB, string) {
	t.Helper()
	database, dir := openRecoveryDB(t), t.TempDir()
	writeMigrationFile(t, dir, "000001_init.sql", "CREATE TABLE items (id TEXT);")
	native, err := runner.New(database, runner.Config{Driver: runner.DriverSQLite}, runner.DirSource(dir))
	require.NoError(t, err)
	require.NoError(t, native.Apply(context.Background()))
	return database, dir
}

func markFailed(t *testing.T, database *sql.DB) {
	t.Helper()
	// SQLite migrations are atomic. Seed a failed row to exercise recovery projections.
	_, err := database.Exec("UPDATE forge_migrations SET status = 'failed', error_message = 'missing column' WHERE version = 1")
	require.NoError(t, err)
}

func TestRecoveryResolvesFailedLedgerEntry(t *testing.T) {
	ctx := context.Background()
	database, dir := setupRecovery(t)
	recovery := NewRecovery(database)
	dirty, err := recovery.RecoverDirtyState(ctx, dir)
	require.NoError(t, err)
	require.Nil(t, dirty)

	markFailed(t, database)
	dirty, err = recovery.RecoverDirtyState(ctx, dir)
	require.NoError(t, err)
	require.Equal(t, uint(1), dirty.Version)
	require.Contains(t, dirty.ErrorMsg, "missing column")
	info, err := recovery.GetDirtyMigrationInfo(ctx)
	require.NoError(t, err)
	require.Equal(t, &RecoveryMigrationInfo{Version: 1, Dirty: true}, info)
	require.NoError(t, recovery.ForceCleanState(ctx, 1))
	require.Error(t, recovery.MarkMigrationClean(ctx, 1))

	entries, err := recovery.GetAppliedMigrations(ctx)
	require.NoError(t, err)
	require.Equal(t, []RecoveryMigrationInfo{{Version: 1}}, entries)
}

func TestRecoveryPartialRollbackIsAtomic(t *testing.T) {
	ctx := context.Background()
	database, _ := setupRecovery(t)
	recovery := NewRecovery(database)
	require.ErrorContains(t, recovery.RollbackPartialMigration(ctx, 1, "DROP TABLE items;"), "not in failed state")
	markFailed(t, database)

	require.ErrorContains(t, recovery.RollbackPartialMigration(ctx, 1, "COMMIT; DROP TABLE items;"), "transaction control")
	require.ErrorContains(t, recovery.RollbackPartialMigration(ctx, 1, "DROP TABLE items; DROP TABLE absent;"), "repair statement 2")
	var count int
	require.NoError(t, database.QueryRow("SELECT count(*) FROM items").Scan(&count))
	info, err := recovery.GetDirtyMigrationInfo(ctx)
	require.NoError(t, err)
	require.True(t, info.Dirty)

	require.NoError(t, recovery.RollbackPartialMigration(ctx, 1, "INSERT INTO items VALUES ('semi;colon'); DROP TABLE items;"))
	require.Error(t, database.QueryRow("SELECT count(*) FROM items").Scan(&count))
	entries, err := recovery.GetAppliedMigrations(ctx)
	require.NoError(t, err)
	require.Empty(t, entries)
}

func TestRecoveryReportsChangedAndMissingMigrations(t *testing.T) {
	ctx := context.Background()
	database, dir := setupRecovery(t)
	recovery := NewRecovery(database)
	report, err := recovery.VerifyAgainstBaseline(ctx, dir)
	require.NoError(t, err)
	require.Equal(t, 1, report.Counts()[BaselineVerified])

	path := writeMigrationFile(t, dir, "000001_init.sql", "CREATE TABLE items (id INT);")
	report, err = recovery.VerifyAgainstBaseline(ctx, dir)
	require.NoError(t, err)
	require.Equal(t, 1, report.Counts()[BaselineMismatched])
	require.NoError(t, os.Remove(path))

	report, err = recovery.VerifyAgainstBaseline(ctx, dir)
	require.NoError(t, err)
	require.Equal(t, 1, report.Counts()[BaselineMissing])
}
