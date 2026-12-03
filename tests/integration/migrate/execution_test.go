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

// TestExecution_MigrateUp tests applying migrations forward
func TestExecution_MigrateUp(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	opts := testhelpers.PostgresOpts{
		UseDirect: true,
		Host:      "localhost",
		Port:      "5432",
		User:      "postgres",
		Password:  "123",
		DBName:    fmt.Sprintf("test_%s_%d", t.Name(), time.Now().UnixNano()),
	}
	postgresDB, dsn, cleanup, err := testhelpers.StartPostgresContainer(ctx, opts)
	if err != nil {
		testhelpers.SkipOrFailNoDB(t, "Postgres unavailable: %v", err)
	}
	defer cleanup()
	defer postgresDB.Close()

	tempDir, cleanupTemp := testhelpers.TempDirInTests(t, "execution_migrate_up_")
	defer cleanupTemp()
	migrationsDir := filepath.Join(tempDir, "migrations")
	require.NoError(t, os.MkdirAll(migrationsDir, 0755))

	// Create three migrations manually
	migrations := []struct {
		version string
		up      string
		down    string
		table   string
	}{
		{
			version: "000001",
			up:      `CREATE TABLE table1 (id BIGSERIAL PRIMARY KEY, name VARCHAR(200));`,
			down:    `DROP TABLE IF EXISTS table1;`,
			table:   "table1",
		},
		{
			version: "000002",
			up:      `CREATE TABLE table2 (id BIGSERIAL PRIMARY KEY, name VARCHAR(200));`,
			down:    `DROP TABLE IF EXISTS table2;`,
			table:   "table2",
		},
		{
			version: "000003",
			up:      `CREATE TABLE table3 (id BIGSERIAL PRIMARY KEY, name VARCHAR(200));`,
			down:    `DROP TABLE IF EXISTS table3;`,
			table:   "table3",
		},
	}

	for _, mig := range migrations {
		testhelpers.WriteMigrationFile(t, filepath.Join(migrationsDir, mig.version+"_create_"+mig.table+".sql"), mig.up, mig.down)
	}

	database, err := db.NewDB(dsn)
	require.NoError(t, err)
	defer database.Close()

	runner, err := testhelpers.NewMigrationRunner(database, migrationsDir)
	require.NoError(t, err)
	defer runner.Close()

	// Apply all migrations
	err = runner.Migrate(ctx)
	require.NoError(t, err)

	// Verify all tables exist
	testhelpers.AssertTableExists(ctx, t, postgresDB, "postgres", "table1")
	testhelpers.AssertTableExists(ctx, t, postgresDB, "postgres", "table2")
	testhelpers.AssertTableExists(ctx, t, postgresDB, "postgres", "table3")

	// Verify version is 3
	version, dirty, err := runner.Version(ctx)
	require.NoError(t, err)
	assert.Equal(t, uint(3), version)
	assert.False(t, dirty)
}

// TestExecution_MigrateDown tests rolling back migrations
func TestExecution_MigrateDown(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	opts := testhelpers.PostgresOpts{
		UseDirect: true,
		Host:      "localhost",
		Port:      "5432",
		User:      "postgres",
		Password:  "123",
		DBName:    fmt.Sprintf("test_%s_%d", t.Name(), time.Now().UnixNano()),
	}
	postgresDB, dsn, cleanup, err := testhelpers.StartPostgresContainer(ctx, opts)
	if err != nil {
		testhelpers.SkipOrFailNoDB(t, "Postgres unavailable: %v", err)
	}
	defer cleanup()
	defer postgresDB.Close()

	tempDir, cleanupTemp := testhelpers.TempDirInTests(t, "execution_migrate_down_")
	defer cleanupTemp()
	migrationsDir := filepath.Join(tempDir, "migrations")
	require.NoError(t, os.MkdirAll(migrationsDir, 0755))

	// Create two migrations
	createMigration1Up := `CREATE TABLE users (id BIGSERIAL PRIMARY KEY, username VARCHAR(150));`
	createMigration1Down := `DROP TABLE IF EXISTS users;`
	createMigration2Up := `CREATE TABLE posts (id BIGSERIAL PRIMARY KEY, title VARCHAR(200));`
	createMigration2Down := `DROP TABLE IF EXISTS posts;`

	testhelpers.WriteMigrationFile(t, filepath.Join(migrationsDir, "000001_create_users.sql"), createMigration1Up, createMigration1Down)
	testhelpers.WriteMigrationFile(t, filepath.Join(migrationsDir, "000002_create_posts.sql"), createMigration2Up, createMigration2Down)

	database, err := db.NewDB(dsn)
	require.NoError(t, err)
	defer database.Close()

	runner, err := testhelpers.NewMigrationRunner(database, migrationsDir)
	require.NoError(t, err)
	defer runner.Close()

	// Apply both migrations
	err = runner.Migrate(ctx)
	require.NoError(t, err)

	// Verify both tables exist
	testhelpers.AssertTableExists(ctx, t, postgresDB, "postgres", "users")
	testhelpers.AssertTableExists(ctx, t, postgresDB, "postgres", "posts")

	// Rollback one migration
	err = runner.Rollback(ctx)
	require.NoError(t, err)

	// Verify only users table exists
	testhelpers.AssertTableExists(ctx, t, postgresDB, "postgres", "users")

	// Verify posts table was dropped
	var exists int
	err = postgresDB.QueryRowContext(ctx, `
		SELECT 1 FROM information_schema.tables 
		WHERE table_name = 'posts' AND table_schema = 'public'
	`).Scan(&exists)
	require.Error(t, err, "posts table should not exist after rollback")

	// Verify version is 1
	version, dirty, err := runner.Version(ctx)
	require.NoError(t, err)
	assert.Equal(t, uint(1), version)
	assert.False(t, dirty)
}

// TestExecution_MigrateTo tests migrating to a specific version
func TestExecution_MigrateTo(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	opts := testhelpers.PostgresOpts{
		UseDirect: true,
		Host:      "localhost",
		Port:      "5432",
		User:      "postgres",
		Password:  "123",
		DBName:    fmt.Sprintf("test_%s_%d", t.Name(), time.Now().UnixNano()),
	}
	postgresDB, dsn, cleanup, err := testhelpers.StartPostgresContainer(ctx, opts)
	if err != nil {
		testhelpers.SkipOrFailNoDB(t, "Postgres unavailable: %v", err)
	}
	defer cleanup()
	defer postgresDB.Close()

	tempDir, cleanupTemp := testhelpers.TempDirInTests(t, "execution_migrate_to_")
	defer cleanupTemp()
	migrationsDir := filepath.Join(tempDir, "migrations")
	require.NoError(t, os.MkdirAll(migrationsDir, 0755))

	// Create three migrations
	migrations := []struct {
		version string
		up      string
		down    string
		table   string
	}{
		{
			version: "000001",
			up:      `CREATE TABLE table1 (id BIGSERIAL PRIMARY KEY);`,
			down:    `DROP TABLE IF EXISTS table1;`,
			table:   "table1",
		},
		{
			version: "000002",
			up:      `CREATE TABLE table2 (id BIGSERIAL PRIMARY KEY);`,
			down:    `DROP TABLE IF EXISTS table2;`,
			table:   "table2",
		},
		{
			version: "000003",
			up:      `CREATE TABLE table3 (id BIGSERIAL PRIMARY KEY);`,
			down:    `DROP TABLE IF EXISTS table3;`,
			table:   "table3",
		},
	}

	for _, mig := range migrations {
		testhelpers.WriteMigrationFile(t, filepath.Join(migrationsDir, mig.version+"_create_"+mig.table+".sql"), mig.up, mig.down)
	}

	database, err := db.NewDB(dsn)
	require.NoError(t, err)
	defer database.Close()

	runner, err := testhelpers.NewMigrationRunner(database, migrationsDir)
	require.NoError(t, err)
	defer runner.Close()

	// Migrate to version 2
	err = runner.MigrateTo(ctx, 2)
	require.NoError(t, err)

	// Verify only first two tables exist
	testhelpers.AssertTableExists(ctx, t, postgresDB, "postgres", "table1")
	testhelpers.AssertTableExists(ctx, t, postgresDB, "postgres", "table2")

	var exists int
	err = postgresDB.QueryRowContext(ctx, `
		SELECT 1 FROM information_schema.tables 
		WHERE table_name = 'table3' AND table_schema = 'public'
	`).Scan(&exists)
	require.Error(t, err, "table3 should not exist")

	// Verify version is 2
	version, dirty, err := runner.Version(ctx)
	require.NoError(t, err)
	assert.Equal(t, uint(2), version)
	assert.False(t, dirty)

	// Migrate to version 3
	err = runner.MigrateTo(ctx, 3)
	require.NoError(t, err)

	// Verify all tables exist now
	testhelpers.AssertTableExists(ctx, t, postgresDB, "postgres", "table1")
	testhelpers.AssertTableExists(ctx, t, postgresDB, "postgres", "table2")
	testhelpers.AssertTableExists(ctx, t, postgresDB, "postgres", "table3")
}

// TestExecution_RollbackTo tests rolling back to a specific version
func TestExecution_RollbackTo(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	opts := testhelpers.PostgresOpts{
		UseDirect: true,
		Host:      "localhost",
		Port:      "5432",
		User:      "postgres",
		Password:  "123",
		DBName:    fmt.Sprintf("test_%s_%d", t.Name(), time.Now().UnixNano()),
	}
	postgresDB, dsn, cleanup, err := testhelpers.StartPostgresContainer(ctx, opts)
	if err != nil {
		testhelpers.SkipOrFailNoDB(t, "Postgres unavailable: %v", err)
	}
	defer cleanup()
	defer postgresDB.Close()

	tempDir, cleanupTemp := testhelpers.TempDirInTests(t, "execution_rollback_to_")
	defer cleanupTemp()
	migrationsDir := filepath.Join(tempDir, "migrations")
	require.NoError(t, os.MkdirAll(migrationsDir, 0755))

	// Create three migrations
	migrations := []struct {
		version string
		up      string
		down    string
		table   string
	}{
		{
			version: "000001",
			up:      `CREATE TABLE table1 (id BIGSERIAL PRIMARY KEY);`,
			down:    `DROP TABLE IF EXISTS table1;`,
			table:   "table1",
		},
		{
			version: "000002",
			up:      `CREATE TABLE table2 (id BIGSERIAL PRIMARY KEY);`,
			down:    `DROP TABLE IF EXISTS table2;`,
			table:   "table2",
		},
		{
			version: "000003",
			up:      `CREATE TABLE table3 (id BIGSERIAL PRIMARY KEY);`,
			down:    `DROP TABLE IF EXISTS table3;`,
			table:   "table3",
		},
	}

	for _, mig := range migrations {
		testhelpers.WriteMigrationFile(t, filepath.Join(migrationsDir, mig.version+"_create_"+mig.table+".sql"), mig.up, mig.down)
	}

	database, err := db.NewDB(dsn)
	require.NoError(t, err)
	defer database.Close()

	runner, err := testhelpers.NewMigrationRunner(database, migrationsDir)
	require.NoError(t, err)
	defer runner.Close()

	// Apply all migrations
	err = runner.Migrate(ctx)
	require.NoError(t, err)

	// Rollback to version 1
	err = runner.RollbackTo(ctx, 1)
	require.NoError(t, err)

	// Verify version is 1
	version, dirty, err := runner.Version(ctx)
	require.NoError(t, err)
	assert.Equal(t, uint(1), version)
	assert.False(t, dirty)

	// Verify table1 exists, table2 and table3 don't
	testhelpers.AssertTableExists(ctx, t, postgresDB, "postgres", "table1")

	var exists int
	err = postgresDB.QueryRowContext(ctx, `
		SELECT 1 FROM information_schema.tables 
		WHERE table_name = 'table2' AND table_schema = 'public'
	`).Scan(&exists)
	require.Error(t, err, "table2 should not exist")

	err = postgresDB.QueryRowContext(ctx, `
		SELECT 1 FROM information_schema.tables 
		WHERE table_name = 'table3' AND table_schema = 'public'
	`).Scan(&exists)
	require.Error(t, err, "table3 should not exist")
}
