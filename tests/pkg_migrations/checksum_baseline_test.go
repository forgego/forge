package migrations

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/gosaz-dev/gosaz/db/migrate/runner"
	"github.com/gosaz-dev/gosaz/tests/testhelpers"
	"github.com/stretchr/testify/require"
)

func TestChecksumIntegrity(t *testing.T) {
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
	r, err := runner.New(conn, runner.Config{Driver: runner.DriverPostgres}, runner.DirSource(dir))
	require.NoError(t, err)
	require.NoError(t, r.Apply(ctx))
	assertChecksumsMatchFiles(t, conn, dir, 1, 2, 3)

	// Down SQL can change without altering the applied up checksum.
	testhelpers.WriteMigrationFile(t, path(2), up(2), "DROP TABLE IF EXISTS baseline_2;")
	_, err = r.Plan(ctx)
	require.NoError(t, err)
	assertChecksumsMatchFiles(t, conn, dir, 1, 2, 3)

	testhelpers.WriteMigrationFile(t, path(2), "-- edited bytes\n"+up(2), "DROP TABLE baseline_2;")
	_, err = r.Plan(ctx)
	require.ErrorIs(t, err, runner.ErrChecksumMismatch)
	require.ErrorContains(t, err, "version 2")
	require.ErrorIs(t, r.Apply(ctx), runner.ErrChecksumMismatch)

	// Restoring the original up SQL verifies that the stored checksum remained intact.
	testhelpers.WriteMigrationFile(t, path(2), up(2), "DROP TABLE baseline_2;")
	assertChecksumsMatchFiles(t, conn, dir, 1, 2, 3)
	require.NoError(t, os.Remove(path(1)))
	_, err = r.Plan(ctx)
	require.ErrorIs(t, err, runner.ErrMigrationMissing)
	require.ErrorContains(t, err, "version 1")
}
