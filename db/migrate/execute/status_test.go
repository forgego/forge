package execute

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/forgego/forge/db/migrate/runner"
	"github.com/stretchr/testify/require"
)

func TestDetailedStatusUsesActualAppliedVersions(t *testing.T) {
	ctx := context.Background()
	database := openRecoveryDB(t)
	dir := t.TempDir()
	writeMigrationFile(t, dir, "000003_third.sql", "CREATE TABLE third (id INT);")
	native, err := runner.New(database, runner.Config{Driver: runner.DriverSQLite}, runner.DirSource(dir))
	require.NoError(t, err)
	require.NoError(t, native.Apply(ctx))
	writeMigrationFile(t, dir, "000002_second.sql", "CREATE TABLE second (id INT);")
	writeMigrationFile(t, dir, "000010_tenth.sql", "CREATE TABLE tenth (id INT);")

	status, err := NewStatusReporter(native).GetDetailedStatus(ctx)
	require.NoError(t, err)
	require.Equal(t, "3", status.Current)
	require.Equal(t, "PENDING", status.Status)
	require.Equal(t, "000010", status.Next)
	require.Len(t, status.Applied, 1)
	require.Equal(t, "third", status.Applied[0].Name)
	require.NotEmpty(t, status.Applied[0].AppliedAt)
	require.Len(t, status.OutOfOrder, 1)
	require.Equal(t, "second", status.OutOfOrder[0].Name)
}

func TestPreviewAndValidationUseSeparateSQLSections(t *testing.T) {
	dir := t.TempDir()
	file := writeMigrationFile(t, dir, "2_create.sql", "CREATE TABLE items (id INT);\n-- forge:down\nDROP TABLE items;")
	writeMigrationFile(t, dir, "10_drop.sql", "DROP TABLE items;")

	previews, err := NewDryRunExecutor(dir).PreviewMigrations(context.Background())
	require.NoError(t, err)
	require.Equal(t, []MigrationPreview{
		{Version: "2", Name: "create", SQL: "CREATE TABLE items (id INT);"},
		{Version: "10", Name: "drop", SQL: "DROP TABLE items;"},
	}, previews)
	validator := NewMigrationValidator()
	require.NoError(t, validator.ValidateBeforeExecution(context.Background(), file))
	require.ErrorIs(t, validator.ValidateMigrationsDir(dir), runner.ErrDestructiveBlocked)
}

func writeMigrationFile(t *testing.T, dir, name, contents string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	require.NoError(t, os.WriteFile(path, []byte(contents), 0o600))
	return path
}
