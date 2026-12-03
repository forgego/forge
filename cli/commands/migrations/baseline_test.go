package migrations

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/gosaz-dev/gosaz/db/migrate/runner"
	"github.com/stretchr/testify/require"
)

func TestBaselineVerifiesOnlyRecordedUpChecksums(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "app.db")
	writeTableMigration(t, dir, "000001", "widgets")
	t.Setenv("GOSAZ_DATABASE_DRIVER", "sqlite")
	t.Setenv("GOSAZ_DATABASE_NAME", dbPath)

	out, err := runMigrateCommand(t, NewUpCommand().Definition(), "--path", dir)
	require.NoError(t, err, out)
	writeSQLMigration(t, dir, "000001_widgets", "CREATE TABLE widgets (id INTEGER PRIMARY KEY);", "DROP TABLE IF EXISTS widgets;")
	out, err = runMigrateCommand(t, NewBaselineCommand().Definition(), "--path", dir)
	require.NoError(t, err, out)
	require.Contains(t, out, "Verified 1 applied migration up checksum(s)")

	writeSQLMigration(t, dir, "000001_widgets", "CREATE TABLE widgets (id INTEGER PRIMARY KEY, changed TEXT);", "")
	_, err = runMigrateCommand(t, NewBaselineCommand().Definition(), "--path", dir)
	require.ErrorIs(t, err, runner.ErrChecksumMismatch)

	require.NoError(t, os.Remove(filepath.Join(dir, "000001_widgets.sql")))
	_, err = runMigrateCommand(t, NewBaselineCommand().Definition(), "--path", dir)
	require.ErrorIs(t, err, runner.ErrMigrationMissing)
}
