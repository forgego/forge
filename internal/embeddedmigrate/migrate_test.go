package embeddedmigrate

import (
	"context"
	"testing"
	"testing/fstest"

	"github.com/gosaz-dev/gosaz/db"
	"github.com/stretchr/testify/require"
)

func TestCheckMigratedReadsLedgerAndToleratesNewerVersions(t *testing.T) {
	ctx := context.Background()
	database, err := db.NewDBWithDriver("sqlite3", ":memory:", db.WithMaxOpenConns(1))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, database.Close()) })
	files := fstest.MapFS{
		"sqlite3/000001_create.sql": {Data: []byte("CREATE TABLE items (id INT);")},
	}
	set := Set{Name: "sample", Table: "sample_migrations", FS: files}

	version, dirty, err := Version(ctx, database, set)
	require.NoError(t, err)
	require.Zero(t, version)
	require.False(t, dirty)
	require.ErrorIs(t, CheckMigrated(ctx, database, set), ErrNotMigrated)
	exists, err := TableExists(ctx, database, set.Table)
	require.NoError(t, err)
	require.False(t, exists)

	files["sqlite3/000002_extend.sql"] = &fstest.MapFile{Data: []byte("ALTER TABLE items ADD COLUMN name TEXT;")}
	require.NoError(t, Migrate(ctx, database, set))
	delete(files, "sqlite3/000002_extend.sql")
	require.NoError(t, CheckMigrated(ctx, database, set))
}
