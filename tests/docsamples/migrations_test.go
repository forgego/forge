package docsamples

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/gosaz-dev/gosaz/db"
	"github.com/gosaz-dev/gosaz/db/migrate/runner"
	"github.com/stretchr/testify/require"
)

func TestSingleFileMigrationExample(t *testing.T) {
	dir := t.TempDir()
	ctx := t.Context()
	database, err := db.NewDBWithDriver("sqlite3", filepath.Join(dir, "books.db"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, database.Close()) })

	const migration = `CREATE TABLE books (id INTEGER PRIMARY KEY, title TEXT NOT NULL);

-- gosaz:down
DROP TABLE books;
`
	require.NoError(t, os.WriteFile(filepath.Join(dir, "000001_create_books.sql"), []byte(migration), 0o644))
	migrations, err := runner.New(database.DB, runner.Config{Driver: database.Driver}, runner.DirSource(dir))
	require.NoError(t, err)
	require.NoError(t, migrations.Apply(ctx))

	var status string
	require.NoError(t, database.QueryRowContext(ctx, "SELECT status FROM gosaz_migrations WHERE version = 1").Scan(&status))
	require.Equal(t, "applied", status)
	_, err = database.ExecContext(ctx, "INSERT INTO books (title) VALUES (?)", "The Go Programming Language")
	require.NoError(t, err)

	require.NoError(t, migrations.Rollback(ctx, 1))
	var count int
	require.NoError(t, database.QueryRowContext(ctx, "SELECT count(*) FROM gosaz_migrations").Scan(&count))
	require.Zero(t, count)
	require.NoError(t, database.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_master WHERE type = ? AND name = ?", "table", "books").Scan(&count))
	require.Zero(t, count)
}
