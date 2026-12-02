package migrations

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/forgego/forge/db"
	"github.com/forgego/forge/db/migrate/runner"
	"github.com/forgego/forge/tests/testhelpers"
	"github.com/stretchr/testify/require"
)

func TestChecksumBaseline(t *testing.T) {
	ctx := context.Background()
	conn, _, cleanup, err := testhelpers.StartPostgresContainer(ctx, testhelpers.LocalPostgresOpts(t.Name()))
	if err != nil {
		testhelpers.SkipOrFailNoDB(t, "Postgres unavailable: %v", err)
	}
	t.Cleanup(func() { require.NoError(t, cleanup()) })

	dir := t.TempDir()
	path := func(version int) string {
		return filepath.Join(dir, fmt.Sprintf("%06d_test.sql", version))
	}
	up := func(version int) string {
		return fmt.Sprintf("CREATE TABLE baseline_%d (id INT);", version)
	}
	for version := 1; version <= 3; version++ {
		testhelpers.WriteMigrationFile(t, path(version), up(version), fmt.Sprintf("DROP TABLE baseline_%d;", version))
	}
	migrations, err := db.NewMigrationRunner(&db.DB{DB: conn, Driver: "postgres"}, dir)
	require.NoError(t, err)
	require.NoError(t, migrations.Up(ctx))
	assertChecksumsMatchFiles(t, conn, dir, 1, 2, 3)

	adopted, err := migrations.AdoptChecksumBaseline(ctx)
	require.NoError(t, err)
	require.Empty(t, adopted, "the native runner records checksums on apply")

	// Down SQL can change without altering the applied up checksum.
	testhelpers.WriteMigrationFile(t, path(2), up(2), "DROP TABLE IF EXISTS baseline_2;")
	_, err = migrations.AdoptChecksumBaseline(ctx)
	require.NoError(t, err)
	assertChecksumsMatchFiles(t, conn, dir, 1, 2, 3)

	testhelpers.WriteMigrationFile(t, path(2), "-- edited bytes\n"+up(2), "DROP TABLE baseline_2;")
	adopted, err = migrations.AdoptChecksumBaseline(ctx)
	require.ErrorIs(t, err, db.ErrChecksumBaselineBlocked)
	require.ErrorContains(t, err, "version 2")
	require.Empty(t, adopted)
	require.ErrorIs(t, migrations.Up(ctx), runner.ErrChecksumMismatch)

	// Restoring the original up SQL verifies that adoption left its checksum intact.
	testhelpers.WriteMigrationFile(t, path(2), up(2), "DROP TABLE baseline_2;")
	assertChecksumsMatchFiles(t, conn, dir, 1, 2, 3)
	require.NoError(t, os.Remove(path(1)))
	_, err = migrations.AdoptChecksumBaseline(ctx)
	require.ErrorIs(t, err, runner.ErrMigrationMissing)
	require.ErrorContains(t, err, "version 1")
}
