package migrate

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gosaz-dev/gosaz/db"
	"github.com/gosaz-dev/gosaz/tests/testhelpers"
)

// TestTransactionalMigrationRetry verifies a failed migration can be fixed and retried.
func TestTransactionalMigrationRetry(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	opts := testhelpers.PostgresOpts{
		UseDirect: true,
		Host:      "localhost",
		Port:      "5432",
		User:      "postgres",
		Password:  "123",
		DBName:    fmt.Sprintf("test_transactional_retry_%d", time.Now().UnixNano()),
	}
	postgresDB, dsn, cleanup, err := testhelpers.StartPostgresContainer(ctx, opts)
	if err != nil {
		testhelpers.SkipOrFailNoDB(t, "Postgres unavailable: %v", err)
	}
	defer cleanup()
	defer postgresDB.Close()

	tempDir, cleanupTemp := testhelpers.TempDirInTests(t, "force_recovery_")
	defer cleanupTemp()
	migrationsDir := filepath.Join(tempDir, "migrations")
	require.NoError(t, os.MkdirAll(migrationsDir, 0755))

	// Create two migrations, one good and one that will fail
	upSQL1 := `CREATE TABLE test_table (id BIGSERIAL PRIMARY KEY, name VARCHAR(100));`
	downSQL1 := `DROP TABLE IF EXISTS test_table;`
	testhelpers.WriteMigrationFile(t, filepath.Join(migrationsDir, "000001_create_test.sql"), upSQL1, downSQL1)

	// Create a migration that will fail (invalid SQL)
	upSQL2 := `CREATE TABLE test_table2 (id BIGSERIAL PRIMARY KEY); INVALID SQL HERE;`
	downSQL2 := `DROP TABLE IF EXISTS test_table2;`
	testhelpers.WriteMigrationFile(t, filepath.Join(migrationsDir, "000002_broken_migration.sql"), upSQL2, downSQL2)

	database, err := db.NewDB(dsn)
	require.NoError(t, err)
	defer database.Close()

	runner, err := testhelpers.NewMigrationRunner(database, migrationsDir)
	require.NoError(t, err)
	defer runner.Close()

	// Apply first migration successfully
	err = runner.MigrateTo(ctx, 1)
	require.NoError(t, err)

	version, dirty, err := runner.Version(ctx)
	require.NoError(t, err)
	assert.Equal(t, uint(1), version)
	assert.False(t, dirty)

	// The first statement and ledger entry roll back when the next statement fails.
	require.ErrorContains(t, runner.Migrate(ctx), "syntax error")
	version, dirty, err = runner.Version(ctx)
	require.NoError(t, err)
	assert.Equal(t, uint(1), version)
	assert.False(t, dirty)

	var tableExists bool
	require.NoError(t, postgresDB.QueryRowContext(ctx, `SELECT to_regclass('test_table2') IS NOT NULL`).Scan(&tableExists))
	require.False(t, tableExists)
	var entries int
	require.NoError(t, postgresDB.QueryRowContext(ctx, `SELECT count(*) FROM gosaz_migrations WHERE version = 2`).Scan(&entries))
	require.Zero(t, entries)

	upSQL2Fixed := `CREATE TABLE test_table2 (id BIGSERIAL PRIMARY KEY, data TEXT);`
	testhelpers.WriteMigrationFile(t, filepath.Join(migrationsDir, "000002_broken_migration.sql"), upSQL2Fixed, downSQL2)
	require.NoError(t, runner.Migrate(ctx))
	testhelpers.AssertTableExists(ctx, t, postgresDB, "postgres", "test_table2")

	version, dirty, err = runner.Version(ctx)
	require.NoError(t, err)
	assert.False(t, dirty)
	assert.Equal(t, uint(2), version)
}

// TestStatus tests migration status reporting
func TestMigrationStatus(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	opts := testhelpers.PostgresOpts{
		UseDirect: true,
		Host:      "localhost",
		Port:      "5432",
		User:      "postgres",
		Password:  "123",
		DBName:    fmt.Sprintf("test_status_%d", time.Now().UnixNano()),
	}
	postgresDB, dsn, cleanup, err := testhelpers.StartPostgresContainer(ctx, opts)
	if err != nil {
		testhelpers.SkipOrFailNoDB(t, "Postgres unavailable: %v", err)
	}
	defer cleanup()
	defer postgresDB.Close()

	tempDir, cleanupTemp := testhelpers.TempDirInTests(t, "status_")
	defer cleanupTemp()
	migrationsDir := filepath.Join(tempDir, "migrations")
	require.NoError(t, os.MkdirAll(migrationsDir, 0755))

	// Create three migrations
	migrations := []struct {
		version string
		up      string
		down    string
	}{
		{
			version: "000001",
			up:      `CREATE TABLE table1 (id BIGSERIAL PRIMARY KEY);`,
			down:    `DROP TABLE IF EXISTS table1;`,
		},
		{
			version: "000002",
			up:      `CREATE TABLE table2 (id BIGSERIAL PRIMARY KEY);`,
			down:    `DROP TABLE IF EXISTS table2;`,
		},
		{
			version: "000003",
			up:      `CREATE TABLE table3 (id BIGSERIAL PRIMARY KEY);`,
			down:    `DROP TABLE IF EXISTS table3;`,
		},
	}

	for _, mig := range migrations {
		testhelpers.WriteMigrationFile(t, filepath.Join(migrationsDir, mig.version+"_migration.sql"), mig.up, mig.down)
	}

	database, err := db.NewDB(dsn)
	require.NoError(t, err)
	defer database.Close()

	runner, err := testhelpers.NewMigrationRunner(database, migrationsDir)
	require.NoError(t, err)
	defer runner.Close()

	// Initially, no migrations applied
	status, err := runner.Status(ctx)
	require.NoError(t, err)
	assert.Equal(t, uint(0), status.Version, "no migrations applied yet")
	assert.False(t, status.Dirty)

	// Apply first two migrations
	err = runner.MigrateTo(ctx, 2)
	require.NoError(t, err)

	status, err = runner.Status(ctx)
	require.NoError(t, err)
	assert.Equal(t, uint(2), status.Version, "should be at version 2")
	assert.False(t, status.Dirty)

	// Get detailed status
	detailedStatus, err := runner.GetDetailedStatus(ctx)
	require.NoError(t, err)
	assert.Equal(t, "2", detailedStatus.Current)
	assert.False(t, detailedStatus.Dirty)
	assert.Len(t, detailedStatus.Applied, 2, "two migrations should be applied")
	assert.Len(t, detailedStatus.Pending, 1, "one migration should be pending")

	// Apply remaining migration
	err = runner.Migrate(ctx)
	require.NoError(t, err)

	status, err = runner.Status(ctx)
	require.NoError(t, err)
	assert.Equal(t, uint(3), status.Version)
	assert.False(t, status.Dirty)

	detailedStatus, err = runner.GetDetailedStatus(ctx)
	require.NoError(t, err)
	assert.Equal(t, "3", detailedStatus.Current)
	assert.Len(t, detailedStatus.Applied, 3, "all migrations should be applied")
	assert.Len(t, detailedStatus.Pending, 0, "no pending migrations")
}

// TestVersionMethod tests the Version method
func TestVersionMethod(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	opts := testhelpers.PostgresOpts{
		UseDirect: true,
		Host:      "localhost",
		Port:      "5432",
		User:      "postgres",
		Password:  "123",
		DBName:    fmt.Sprintf("test_version_%d", time.Now().UnixNano()),
	}
	_, dsn, cleanup, err := testhelpers.StartPostgresContainer(ctx, opts)
	if err != nil {
		testhelpers.SkipOrFailNoDB(t, "Postgres unavailable: %v", err)
	}
	defer cleanup()

	tempDir, cleanupTemp := testhelpers.TempDirInTests(t, "version_")
	defer cleanupTemp()
	migrationsDir := filepath.Join(tempDir, "migrations")
	require.NoError(t, os.MkdirAll(migrationsDir, 0755))

	// Create a simple migration
	upSQL := `CREATE TABLE version_test (id BIGSERIAL PRIMARY KEY);`
	downSQL := `DROP TABLE IF EXISTS version_test;`
	testhelpers.WriteMigrationFile(t, filepath.Join(migrationsDir, "000001_test.sql"), upSQL, downSQL)

	database, err := db.NewDB(dsn)
	require.NoError(t, err)
	defer database.Close()

	runner, err := testhelpers.NewMigrationRunner(database, migrationsDir)
	require.NoError(t, err)
	defer runner.Close()

	// Check initial version (should be 0 or no version)
	version, dirty, err := runner.Version(ctx)
	require.NoError(t, err)
	assert.Equal(t, uint(0), version)
	assert.False(t, dirty)

	// Apply migration
	err = runner.Migrate(ctx)
	require.NoError(t, err)

	// Check version after migration
	version, dirty, err = runner.Version(ctx)
	require.NoError(t, err)
	assert.Equal(t, uint(1), version)
	assert.False(t, dirty)

	// Rollback
	err = runner.Rollback(ctx)
	require.NoError(t, err)

	// Check version after rollback
	version, dirty, err = runner.Version(ctx)
	require.NoError(t, err)
	assert.Equal(t, uint(0), version)
	assert.False(t, dirty)
}
