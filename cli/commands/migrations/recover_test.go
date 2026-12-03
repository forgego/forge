package migrations

import (
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/gosaz-dev/gosaz/db/migrate/runner"
	"github.com/stretchr/testify/require"
)

func configureMigrationDB(t *testing.T, path string) {
	t.Helper()
	t.Setenv("GOSAZ_DATABASE_DRIVER", "sqlite")
	t.Setenv("GOSAZ_DATABASE_NAME", path)
}

func openTestLedger(t *testing.T, dir, dbPath string) *sql.DB {
	t.Helper()
	configureMigrationDB(t, dbPath)
	out, err := runMigrateCommand(t, NewUpCommand().Definition(), "--path", dir)
	require.NoError(t, err, out)
	raw, err := sql.Open("sqlite3", dbPath)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, raw.Close()) })
	return raw
}

// SQLite applies transactionally. Seed incomplete rows to exercise CLI reporting and resolution.
func simulateFailedVersion(t *testing.T, raw *sql.DB, version int) {
	t.Helper()
	res, err := raw.Exec(`UPDATE gosaz_migrations SET status='failed', applied_statements=0, error_message='interrupted' WHERE version=?`, version)
	require.NoError(t, err)
	n, err := res.RowsAffected()
	require.NoError(t, err)
	require.EqualValues(t, 1, n)
}

func TestRecoverInspectAndMarkApplied(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "app.db")
	writeTableMigration(t, dir, "000001", "widgets")
	raw := openTestLedger(t, dir, dbPath)
	simulateFailedVersion(t, raw, 1)

	out, err := runMigrateCommand(t, NewRecoverCommand().Definition(), "--path", dir)
	require.NoError(t, err, out)
	for _, want := range []string{"applied_seq=1", "status=failed", "statements=0/1", "interrupted", "--mark-applied", "--delete-failed"} {
		require.Contains(t, out, want)
	}
	_, err = runMigrateCommand(t, NewRecoverCommand().Definition(), "--path", dir, "--mark-applied")
	require.ErrorContains(t, err, "specify --version")
	_, err = runMigrateCommand(t, NewRecoverCommand().Definition(), "--path", dir, "--verify")
	require.ErrorIs(t, err, runner.ErrDirtyState)

	out, err = runMigrateCommand(t, NewRecoverCommand().Definition(), "--path", dir, "--version", "1", "--mark-applied", "--verify")
	require.NoError(t, err, out)
	require.Contains(t, out, "Migration 1 marked applied")
	require.Contains(t, out, "Verified 1 applied migration up checksum(s)")

	_, err = runMigrateCommand(t, NewRecoverCommand().Definition(), "--path", dir, "--version", "1", "--delete-failed")
	require.Error(t, err, "must preserve applied entries")
}

func TestRecoverDeleteFailedAllowsReapply(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "app.db")
	writeTableMigration(t, dir, "000001", "widgets")
	raw := openTestLedger(t, dir, dbPath)
	simulateFailedVersion(t, raw, 1)
	_, err := raw.Exec("DROP TABLE widgets")
	require.NoError(t, err)
	writeSQLMigration(t, dir, "000001_widgets", "CREATE TABLE widgets (id INTEGER PRIMARY KEY, updated TEXT);", "")

	_, err = runMigrateCommand(t, NewRecoverCommand().Definition(), "--path", dir, "--version", "1", "--mark-applied")
	require.ErrorContains(t, err, "original up checksum")
	out, err := runMigrateCommand(t, NewRecoverCommand().Definition(), "--path", dir, "--version", "1", "--delete-failed")
	require.NoError(t, err, out)
	require.Contains(t, out, "Removed incomplete ledger entry for migration 1")

	out, err = runMigrateCommand(t, NewUpCommand().Definition(), "--path", dir)
	require.NoError(t, err, out)
	require.True(t, sqliteColumnExists(t, dbPath, "widgets", "updated"))
}
