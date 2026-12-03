package migrations

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/gosaz-dev/gosaz/cli/core"
	"github.com/gosaz-dev/gosaz/db/migrate/runner"
	"github.com/stretchr/testify/require"
)

func TestStatusCommandShowsLedgerAndPendingVersions(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "app.db")
	writeTableMigration(t, dir, "000002", "second")
	raw := openTestLedger(t, dir, dbPath)
	writeTableMigration(t, dir, "1", "first")
	writeTableMigration(t, dir, "000010", "tenth")

	out, err := runMigrateCommand(t, NewStatusCommand().Definition(), "--path", dir)
	require.NoError(t, err, out)
	for _, want := range []string{"Current Version: 2", "Status: OK", "applied_seq=1", "status=applied", "statements=1/1", "Pending Migrations (2)", "Next Migration: [000001]", "Out-of-Order Migrations: [1]"} {
		require.Contains(t, out, want)
	}

	simulateFailedVersion(t, raw, 2)
	out, err = runMigrateCommand(t, NewStatusCommand().Definition(), "--path", dir)
	require.ErrorIs(t, err, runner.ErrDirtyState)
	require.Contains(t, out, "Status: DIRTY")
	require.Contains(t, out, "status=failed")
}

func TestStatusWithoutApplicationMigrations(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "app.db")
	configureMigrationDB(t, dbPath)
	out, err := runMigrateCommand(t, NewStatusCommand().Definition(), "--path", filepath.Join(dir, "missing"))
	require.NoError(t, err, out)
	require.Contains(t, out, "Migration Files (0)")
	require.Contains(t, out, "No migrations applied")
	require.False(t, sqliteTableExists(t, dbPath, "gosaz_migrations"))
}

func TestShowVersionIncludesNativeLedgerRecord(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "app.db")
	writeTableMigration(t, dir, "000001", "widgets")
	openTestLedger(t, dir, dbPath)
	command := NewShowCommand()
	cmd := command.Definition()
	require.NoError(t, cmd.ParseFlags([]string{"--path", dir, "--sql"}))
	var out strings.Builder
	cmd.SetOut(&out)
	require.NoError(t, command.Execute(&core.Context{Cmd: cmd, Config: migrationConfig(dbPath)}, []string{"1"}))
	for _, want := range []string{"000001_widgets.sql", "applied_seq=1", "status=applied", "statements=1/1", "CREATE TABLE widgets", "DROP TABLE widgets"} {
		require.Contains(t, out.String(), want)
	}
}
