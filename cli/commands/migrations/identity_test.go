package migrations

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/forgego/forge/identity"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMigrateIdentity_AppliesTablesAndReportsStatus(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "app.db")
	t.Setenv("FORGE_DATABASE_DRIVER", "sqlite")
	t.Setenv("FORGE_DATABASE_NAME", dbPath)

	out, err := runMigrateCommand(t, NewIdentityCommand().Definition())
	require.NoError(t, err, out)
	assert.Contains(t, out, "Identity tables migrated to version 1")

	expectedTables := []string{
		"users",
		"user_sessions",
		"permissions",
		"groups",
		"user_permissions",
		"user_groups",
		"group_permissions",
		"email_verification_tokens",
		"password_reset_tokens",
		identity.MigrationsTable,
	}
	for _, table := range expectedTables {
		assert.True(t, sqliteTableExists(t, dbPath, table), table)
	}
	assert.False(t, sqliteTableExists(t, dbPath, "schema_migrations"))
	assert.False(t, sqliteTableExists(t, dbPath, "forge_framework_migrations"))

	// Second run is a no-op.
	out, err = runMigrateCommand(t, NewIdentityCommand().Definition())
	require.NoError(t, err, out)
	assert.Contains(t, out, "already up to date (version 1)")
	assert.NotContains(t, out, "Identity tables migrated to version")

	// Status shows identity migration state once the tracking table exists.
	out, err = runMigrateCommand(t, NewStatusCommand().Definition(), "--path", dir)
	require.NoError(t, err, out)
	assert.Contains(t, out, "Identity tables: version 1 of 1, up to date")
}

func TestMigrateStatus_DoesNotCreateIdentityMigrationsTable(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "app.db")
	t.Setenv("FORGE_DATABASE_DRIVER", "sqlite")
	t.Setenv("FORGE_DATABASE_NAME", dbPath)

	out, err := runMigrateCommand(t, NewStatusCommand().Definition(), "--path", dir)
	require.NoError(t, err, out)
	assert.NotContains(t, out, "Identity tables:")
	assert.False(t, sqliteTableExists(t, dbPath, identity.MigrationsTable),
		"status must not create forge_identity_migrations")
}

func TestMigrateUp_DoesNotApplyIdentityMigrations(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "app.db")
	migrationsDir := filepath.Join(dir, "migrations")
	require.NoError(t, os.MkdirAll(migrationsDir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(migrationsDir, "000001_init.up.sql"), []byte("CREATE TABLE widgets (id INTEGER PRIMARY KEY);"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(migrationsDir, "000001_init.down.sql"), []byte("DROP TABLE widgets;"), 0o644))
	t.Setenv("FORGE_DATABASE_DRIVER", "sqlite")
	t.Setenv("FORGE_DATABASE_NAME", dbPath)

	out, err := runMigrateCommand(t, NewUpCommand().Definition(), "--path", migrationsDir)
	require.NoError(t, err, out)
	assert.True(t, sqliteTableExists(t, dbPath, "widgets"))
	assert.True(t, sqliteTableExists(t, dbPath, "forge_framework_migrations"))
	assert.False(t, sqliteTableExists(t, dbPath, identity.MigrationsTable))
	assert.False(t, sqliteTableExists(t, dbPath, "users"))
}

func TestMigrateGroup_RegistersIdentitySubcommand(t *testing.T) {
	group := NewMigrateGroup()
	found := false
	for _, c := range group.Commands() {
		if strings.Fields(c.Definition().Use)[0] == "identity" {
			found = true
			break
		}
	}
	assert.True(t, found, "migrate group should register the identity subcommand")
}
