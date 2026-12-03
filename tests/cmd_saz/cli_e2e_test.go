package main

import (
	"context"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gosaz-dev/gosaz/tests/testhelpers"
)

// TestCLIMakemigrations tests the makemigrations CLI command
func TestCLIMakemigrations(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	workdir, cleanup := testhelpers.TempWorkdir(t, "gosaz-e2e-")
	defer cleanup()

	// Create a sample models directory
	modelsDir := filepath.Join(workdir, "models")
	require.NoError(t, os.MkdirAll(modelsDir, 0755))

	// Write sample model file
	sampleModel := `package models

import "github.com/gosaz-dev/gosaz/schema"

type User struct {
	schema.BaseSchema
}

func (User) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.StringField("username", schema.Required(), schema.MaxLength(150)),
		schema.StringField("email", schema.Required(), schema.MaxLength(254), schema.Unique()),
	}
}

func (User) Meta() schema.Meta {
	return schema.Meta{TableName: "users"}
}

func (User) Relations() []schema.Relation {
	return []schema.Relation{}
}
`
	testhelpers.WriteFileString(t, filepath.Join(modelsDir, "user.go"), sampleModel)

	// Run makemigrations
	env := map[string]string{
		"MODELS_DIR": modelsDir,
	}
	args := []string{
		"makemigrations",
		"init",
		"--auto",
		"--with-down",
		"--models", modelsDir,
		"--path", filepath.Join(workdir, "migrations"),
	}
	stdout, stderr, err := testhelpers.RunCLI(ctx, workdir, env, args, 10*time.Second)

	require.NoError(t, err, "stdout: %s; stderr: %s", stdout, stderr)
	migrationsDir := filepath.Join(workdir, "migrations")
	assert.Contains(t, stdout, "000001_init.sql")
	files, err := testhelpers.GetMigrationFiles(migrationsDir)
	require.NoError(t, err)
	require.Len(t, files, 1)
	assert.Contains(t, files[0].UpSQL, "CREATE TABLE")
	assert.Contains(t, files[0].DownSQL, "DROP TABLE")
}

// TestCLIApplyMigration tests the apply migration CLI command
func TestCLIApplyMigration(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	// Start Postgres container
	opts := testhelpers.LocalPostgresOpts(t.Name())
	db, dsn, cleanup, err := testhelpers.StartPostgresContainer(ctx, opts)
	if err != nil {
		testhelpers.SkipOrFailNoDB(t, "Postgres unavailable: %v", err)
	}
	defer cleanup()
	defer db.Close()

	workdir, cleanupWd := testhelpers.TempWorkdir(t, "gosaz-e2e-apply-")
	defer cleanupWd()

	// Create migrations directory with sample migration
	migrationsDir := filepath.Join(workdir, "migrations")
	require.NoError(t, os.MkdirAll(migrationsDir, 0755))

	migrationUp := `
	CREATE TABLE users (
		id BIGSERIAL PRIMARY KEY,
		username VARCHAR(150) NOT NULL UNIQUE,
		email VARCHAR(254) NOT NULL UNIQUE,
		created_at TIMESTAMP DEFAULT NOW()
	);
	`

	migrationDown := `DROP TABLE users;`
	testhelpers.WriteMigrationFile(t, filepath.Join(migrationsDir, "000001_create_users.sql"), migrationUp, migrationDown)

	// Run apply
	databaseURL, err := url.Parse(dsn)
	require.NoError(t, err)
	password, _ := databaseURL.User.Password()
	env := map[string]string{
		"GOSAZ_DATABASE_DRIVER":   "postgres",
		"GOSAZ_DATABASE_HOST":     databaseURL.Hostname(),
		"GOSAZ_DATABASE_PORT":     databaseURL.Port(),
		"GOSAZ_DATABASE_USER":     databaseURL.User.Username(),
		"GOSAZ_DATABASE_PASSWORD": password,
		"GOSAZ_DATABASE_NAME":     strings.TrimPrefix(databaseURL.Path, "/"),
		"GOSAZ_DATABASE_SSLMODE":  databaseURL.Query().Get("sslmode"),
	}
	stdout, stderr, err := testhelpers.RunCLI(ctx, workdir, env, []string{"migrate", "up"}, 15*time.Second)

	t.Logf("stdout: %s", stdout)
	if err != nil {
		t.Logf("stderr: %s", stderr)
	}
	require.NoError(t, err, "migrate up must succeed before checking its schema")

	// Verify table was created
	testhelpers.AssertTableExists(ctx, t, db, "postgres", "users")
}

// TestCLIStatus tests the migration status command
func TestCLIStatus(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	opts := testhelpers.LocalPostgresOpts(t.Name())
	_, dsn, cleanup, err := testhelpers.StartPostgresContainer(ctx, opts)
	if err != nil {
		testhelpers.SkipOrFailNoDB(t, "Postgres unavailable: %v", err)
	}
	defer cleanup()

	workdir, cleanupWd := testhelpers.TempWorkdir(t, "gosaz-e2e-status-")
	defer cleanupWd()

	databaseURL, err := url.Parse(dsn)
	require.NoError(t, err)
	password, _ := databaseURL.User.Password()
	env := map[string]string{
		"GOSAZ_DATABASE_DRIVER":   "postgres",
		"GOSAZ_DATABASE_HOST":     databaseURL.Hostname(),
		"GOSAZ_DATABASE_PORT":     databaseURL.Port(),
		"GOSAZ_DATABASE_USER":     databaseURL.User.Username(),
		"GOSAZ_DATABASE_PASSWORD": password,
		"GOSAZ_DATABASE_NAME":     strings.TrimPrefix(databaseURL.Path, "/"),
		"GOSAZ_DATABASE_SSLMODE":  databaseURL.Query().Get("sslmode"),
	}
	stdout, _, err := testhelpers.RunCLI(ctx, workdir, env, []string{"migrate", "status"}, 10*time.Second)

	// Status command should produce output
	require.NoError(t, err)
	assert.Contains(t, stdout, "Current Version: 0")
}
