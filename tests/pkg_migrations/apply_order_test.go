package migrations

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/forgego/forge/db/migrate/runner"
	"github.com/forgego/forge/tests/testhelpers"
)

func TestOutOfOrderMigrationIsReported(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	opts := testhelpers.LocalPostgresOpts(t.Name())
	opts.DBName = fmt.Sprintf("order_%d", time.Now().UnixNano())
	conn, dsn, cleanup, err := testhelpers.StartPostgresContainer(ctx, opts)
	if err != nil {
		testhelpers.SkipOrFailNoDB(t, "Postgres unavailable: %v", err)
	}
	defer func() { require.NoError(t, cleanup()) }()

	u, err := url.Parse(dsn)
	require.NoError(t, err)
	password, _ := u.User.Password()
	for key, value := range map[string]string{
		"DRIVER": "postgres", "HOST": u.Hostname(), "PORT": u.Port(), "USER": u.User.Username(),
		"PASSWORD": password, "NAME": strings.TrimPrefix(u.Path, "/"), "SSLMODE": u.Query().Get("sslmode"),
	} {
		t.Setenv("FORGE_DATABASE_"+key, value)
	}

	work := t.TempDir()
	migrationsDir := filepath.Join(work, "migrations")
	require.NoError(t, os.MkdirAll(migrationsDir, 0o755))

	// 1. Create and apply migrations 1 and 3 with forge migrate up.
	testhelpers.WriteMigrationFile(t, filepath.Join(migrationsDir, "000001_initial.sql"),
		"CREATE TABLE t1 (id SERIAL PRIMARY KEY, val TEXT);", "DROP TABLE t1;")
	testhelpers.WriteMigrationFile(t, filepath.Join(migrationsDir, "000003_evolve.sql"),
		"CREATE TABLE t2 (id SERIAL PRIMARY KEY, ref INT REFERENCES t1(id));", "DROP TABLE t2;")

	out, err := forgeRun(t, "migrate", "up", "--path", migrationsDir)
	require.NoError(t, err, out)
	require.Contains(t, out, "Migrations applied successfully")
	require.Equal(t, migrationState{version: 3, dirty: false}, readMigrationState(t, conn))

	// 2. Add an unapplied migration file between applied versions 1 and 3.
	patchFile := "000002_patch.sql"
	testhelpers.WriteMigrationFile(t, filepath.Join(migrationsDir, patchFile),
		"CREATE TABLE t0 (id SERIAL PRIMARY KEY);", "DROP TABLE t0;")

	// Status reports the pending out-of-order file.
	statusOut, err := forgeRun(t, "migrate", "status", "--path", migrationsDir)
	require.NoError(t, err)
	require.Contains(t, statusOut, "000002", "status must report the unapplied out-of-order migration")
	require.Contains(t, statusOut, "Out-of-Order Migrations", "status must report out-of-order section")

	// 4. Run forge migrate up: assert that CLI reports non-zero exit naming the file and does not report success.
	upOut, upErr := forgeRun(t, "migrate", "up", "--path", migrationsDir)
	require.ErrorIs(t, upErr, runner.ErrOutOfOrder)
	require.ErrorContains(t, upErr, "--allow-out-of-order")
	require.NotContains(t, upOut, "Migrations applied successfully", "must not report success while silently skipping")
	require.ErrorContains(t, upErr, "[2]", "error must identify the unapplied out-of-order version")

	// 5. Verify the DB remains intact at version 3 and t0 was not created.
	require.Equal(t, migrationState{version: 3, dirty: false}, readMigrationState(t, conn))
	var t0Exists bool
	err = conn.QueryRow(`SELECT EXISTS (SELECT 1 FROM information_schema.tables WHERE table_schema = current_schema() AND table_name = 't0')`).Scan(&t0Exists)
	require.NoError(t, err)
	require.False(t, t0Exists, "out-of-order migration must not have been executed")

	out, err = forgeRun(t, "migrate", "up", "--allow-out-of-order", "--path", migrationsDir)
	require.NoError(t, err, out)
	require.Equal(t, migrationState{version: 3}, readMigrationState(t, conn))
	assertChecksumsMatchFiles(t, conn, migrationsDir, 1, 2, 3)
	testhelpers.AssertTableExists(ctx, t, conn, "postgres", "t0")

	// One rollback removes version 2 because it was applied last.
	out, err = forgeRun(t, "migrate", "rollback", "--path", migrationsDir)
	require.NoError(t, err, out)
	require.Equal(t, migrationState{version: 3}, readMigrationState(t, conn))
	assertChecksumsMatchFiles(t, conn, migrationsDir, 1, 3)
	require.NoError(t, conn.QueryRow(`SELECT to_regclass('t0') IS NOT NULL`).Scan(&t0Exists))
	require.False(t, t0Exists)
	testhelpers.AssertTableExists(ctx, t, conn, "postgres", "t2")
}
