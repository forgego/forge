package migrations

import (
	"bytes"
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	_ "github.com/mattn/go-sqlite3"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func runMigrateCommand(t *testing.T, cmd *cobra.Command, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs(args)
	err := cmd.Execute()
	return out.String(), err
}

func sqliteTableExists(t *testing.T, path, table string) bool {
	t.Helper()
	raw, err := sql.Open("sqlite3", path)
	require.NoError(t, err)
	defer raw.Close()
	var count int
	require.NoError(t, raw.QueryRow("SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = ?", table).Scan(&count))
	return count == 1
}

func TestMigrateUp_AppliesFrameworkStoreTables(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "app.db")
	migrations := filepath.Join(dir, "migrations")
	require.NoError(t, os.MkdirAll(migrations, 0o755))
	writeTableMigration(t, migrations, "000001", "widgets")
	t.Setenv("FORGE_DATABASE_DRIVER", "sqlite")
	t.Setenv("FORGE_DATABASE_NAME", dbPath)

	out, err := runMigrateCommand(t, NewUpCommand().Definition(), "--path", migrations)
	require.NoError(t, err, out)
	assert.Contains(t, out, "Framework store tables migrated to version 4")
	for _, table := range []string{"widgets", "gosaz_sessions", "gosaz_rate_limits", "gosaz_admin_tokens", "gosaz_admin_saved_views", "gosaz_admin_log", "forge_framework_migrations"} {
		assert.True(t, sqliteTableExists(t, dbPath, table), table)
	}

	out, err = runMigrateCommand(t, NewUpCommand().Definition(), "--path", migrations)
	require.NoError(t, err, out)
	assert.NotContains(t, out, "Framework store tables migrated", "nothing left to apply")

	out, err = runMigrateCommand(t, NewStatusCommand().Definition(), "--path", migrations)
	require.NoError(t, err, out)
	assert.Contains(t, out, "Framework store tables: version 4 of 4, up to date")
	assert.Contains(t, out, "Current Version: 1", "the application's version is tracked separately")
}

func TestMigrateUp_FrameworkTablesWithoutApplicationMigrations(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "app.db")
	t.Setenv("FORGE_DATABASE_DRIVER", "sqlite")
	t.Setenv("FORGE_DATABASE_NAME", dbPath)

	out, err := runMigrateCommand(t, NewUpCommand().Definition(), "--path", dir)
	require.NoError(t, err, out)
	assert.Contains(t, out, "No application migrations in")
	assert.True(t, sqliteTableExists(t, dbPath, "gosaz_sessions"))

	out, err = runMigrateCommand(t, NewStatusCommand().Definition(), "--path", dir)
	require.NoError(t, err, out)
	assert.Contains(t, out, "Framework store tables: version 4 of 4, up to date",
		"the framework version shows even without application migrations")
}
