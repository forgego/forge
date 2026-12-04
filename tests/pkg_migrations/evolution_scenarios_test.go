package migrations

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/gosaz-dev/gosaz/tests/testhelpers"
)

const scenarioModelsV1 = `package models

import "github.com/gosaz-dev/gosaz/schema"

type Customer struct {
	schema.BaseSchema
}

func (Customer) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.StringField("name", schema.Required(), schema.MaxLength(100)),
		schema.EmailField("email", schema.Required(), schema.Unique()),
		schema.TimeField("created_at", schema.AutoNowAdd()),
	}
}

func (Customer) Meta() schema.Meta {
	return schema.Meta{TableName: "customers"}
}
`

const scenarioModelsRenameField = `package models

import "github.com/gosaz-dev/gosaz/schema"

type Customer struct {
	schema.BaseSchema
}

func (Customer) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.StringField("full_name", schema.Required(), schema.MaxLength(100)),
		schema.EmailField("email", schema.Required(), schema.Unique()),
		schema.TimeField("created_at", schema.AutoNowAdd()),
	}
}

func (Customer) Meta() schema.Meta {
	return schema.Meta{TableName: "customers"}
}
`

const scenarioDestructiveV1 = `package models

import "github.com/gosaz-dev/gosaz/schema"

type Customer struct {
	schema.BaseSchema
}

func (Customer) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.StringField("name", schema.Required(), schema.MaxLength(100)),
		schema.EmailField("email", schema.Required(), schema.Unique()),
		schema.TimeField("created_at", schema.AutoNowAdd()),
	}
}

func (Customer) Meta() schema.Meta {
	return schema.Meta{TableName: "customers"}
}

type Widget struct {
	schema.BaseSchema
}

func (Widget) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.StringField("title", schema.Required(), schema.MaxLength(50)),
	}
}

func (Widget) Meta() schema.Meta {
	return schema.Meta{TableName: "widgets"}
}
`

const scenarioDestructiveRemoveField = `package models

import "github.com/gosaz-dev/gosaz/schema"

type Customer struct {
	schema.BaseSchema
}

func (Customer) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.StringField("name", schema.Required(), schema.MaxLength(100)),
		schema.TimeField("created_at", schema.AutoNowAdd()),
	}
}

func (Customer) Meta() schema.Meta {
	return schema.Meta{TableName: "customers"}
}

type Widget struct {
	schema.BaseSchema
}

func (Widget) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.StringField("title", schema.Required(), schema.MaxLength(50)),
	}
}

func (Widget) Meta() schema.Meta {
	return schema.Meta{TableName: "widgets"}
}
`

const scenarioDestructiveRemoveModel = `package models

import "github.com/gosaz-dev/gosaz/schema"

type Customer struct {
	schema.BaseSchema
}

func (Customer) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.StringField("name", schema.Required(), schema.MaxLength(100)),
		schema.TimeField("created_at", schema.AutoNowAdd()),
	}
}

func (Customer) Meta() schema.Meta {
	return schema.Meta{TableName: "customers"}
}
`

const scenarioDataTransformV1 = `package models

import "github.com/gosaz-dev/gosaz/schema"

type Customer struct {
	schema.BaseSchema
}

func (Customer) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.StringField("name", schema.Required(), schema.MaxLength(100)),
		schema.StringField("status", schema.Required(), schema.Default("pending")),
	}
}

func (Customer) Meta() schema.Meta {
	return schema.Meta{TableName: "customers"}
}
`

const scenarioDataTransformV2 = `package models

import "github.com/gosaz-dev/gosaz/schema"

type Customer struct {
	schema.BaseSchema
}

func (Customer) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.StringField("name", schema.Required(), schema.MaxLength(100)),
		schema.StringField("status", schema.Required(), schema.Default("pending")),
		schema.StringField("tier", schema.Required(), schema.Default("standard")),
	}
}

func (Customer) Meta() schema.Meta {
	return schema.Meta{TableName: "customers"}
}
`

// TestUnchangedModelsProduceNoChanges verifies that after an initial migration,
// running detection 100 times on unchanged models produces no new migration files.
func TestUnchangedModelsProduceNoChanges(t *testing.T) {
	work := t.TempDir()
	modelsDir := filepath.Join(work, "models")
	migrationsDir := filepath.Join(work, "migrations")
	require.NoError(t, os.MkdirAll(modelsDir, 0o755))
	require.NoError(t, os.MkdirAll(migrationsDir, 0o755))

	writeModels := func(source string) {
		require.NoError(t, os.WriteFile(filepath.Join(modelsDir, "models.go"), []byte(source), 0o644))
	}

	writeModels(scenarioModelsV1)
	out, err := sazRun(t, "makemigrations", "initial", "--auto", "--models", modelsDir, "--path", migrationsDir)
	require.NoError(t, err, out)
	require.Contains(t, out, filepath.Join(migrationsDir, "000001_initial.sql"))

	initialFiles := listMigrationFiles(t, migrationsDir)
	require.Equal(t, []string{"000001_initial.sql"}, initialFiles)

	for i := 0; i < 100; i++ {
		noopOut, noopErr := sazRun(t, "makemigrations", fmt.Sprintf("noop_%03d", i), "--auto", "--models", modelsDir, "--path", migrationsDir)
		require.NoError(t, noopErr, noopOut)
		require.Contains(t, noopOut, "No changes detected")
		require.Equal(t, initialFiles, listMigrationFiles(t, migrationsDir), "run %d produced new migration files", i)
	}
}

func TestProbableRenameRequiresExplicitDecision(t *testing.T) {
	conn := setupScenarioDB(t, "rename")
	work := t.TempDir()
	modelsDir := filepath.Join(work, "models")
	migrationsDir := filepath.Join(work, "migrations")
	require.NoError(t, os.MkdirAll(modelsDir, 0o755))
	require.NoError(t, os.MkdirAll(migrationsDir, 0o755))

	writeModels := func(source string) {
		require.NoError(t, os.WriteFile(filepath.Join(modelsDir, "models.go"), []byte(source), 0o644))
	}

	// 1. Initial migration with field "name".
	writeModels(scenarioModelsV1)
	out, err := sazRun(t, "makemigrations", "initial", "--auto", "--models", modelsDir, "--path", migrationsDir)
	require.NoError(t, err, out)
	require.Contains(t, out, filepath.Join(migrationsDir, "000001_initial.sql"))
	out, err = sazRun(t, "migrate", "up", "--path", migrationsDir)
	require.NoError(t, err, out)
	_, err = conn.Exec(`INSERT INTO customers (name, email) VALUES ('Ada', 'ada@example.com')`)
	require.NoError(t, err)

	// 2. Rename field "name" to "full_name".
	writeModels(scenarioModelsRenameField)
	out, err = sazRun(t, "makemigrations", "rename_field", "--auto", "--models", modelsDir, "--path", migrationsDir)
	require.Error(t, err, out)
	require.Contains(t, err.Error(), "--rename customers.name:full_name")
	require.Equal(t, []string{"000001_initial.sql"}, listMigrationFiles(t, migrationsDir))

	// --no-rename preserves the deliberate destructive ADD/DROP behavior and warning.
	noRenameDir := filepath.Join(work, "migrations-no-rename")
	writeModels(scenarioModelsV1)
	out, err = sazRun(t, "makemigrations", "initial", "--auto", "--models", modelsDir, "--path", noRenameDir)
	require.NoError(t, err, out)
	writeModels(scenarioModelsRenameField)
	out, err = sazRun(t, "makemigrations", "rename_field", "--auto", "--models", modelsDir, "--path", noRenameDir, "--no-rename")
	require.NoError(t, err, out)
	require.Contains(t, out, "Warning:")
	require.Contains(t, out, "contains destructive operation DropColumn customers.name")
	noRenameSQL, err := os.ReadFile(filepath.Join(noRenameDir, "000002_rename_field.sql"))
	require.NoError(t, err)
	require.Contains(t, string(noRenameSQL), "ADD COLUMN")
	require.Contains(t, string(noRenameSQL), "DROP COLUMN")

	// --rename writes a reversible rename and preserves the stored value when applied.
	out, err = sazRun(t, "makemigrations", "rename_field", "--auto", "--with-down", "--models", modelsDir, "--path", migrationsDir, "--rename", "customers.name:full_name")
	require.NoError(t, err, out)
	renameSQL, err := os.ReadFile(filepath.Join(migrationsDir, "000002_rename_field.sql"))
	require.NoError(t, err)
	require.Contains(t, string(renameSQL), "RENAME COLUMN name TO full_name")
	require.NotContains(t, string(renameSQL), "DROP COLUMN")
	require.Contains(t, string(renameSQL), "RENAME COLUMN full_name TO name")

	out, err = sazRun(t, "migrate", "up", "--path", migrationsDir)
	require.NoError(t, err, out)
	var fullName string
	require.NoError(t, conn.QueryRow(`SELECT full_name FROM customers WHERE email = 'ada@example.com'`).Scan(&fullName))
	require.Equal(t, "Ada", fullName)

	// State reconstructed from the rename makes the next auto run a no-op.
	out, err = sazRun(t, "makemigrations", "noop", "--auto", "--models", modelsDir, "--path", migrationsDir)
	require.NoError(t, err, out)
	require.Contains(t, out, "No changes detected")
	require.Equal(t, []string{"000001_initial.sql", "000002_rename_field.sql"}, listMigrationFiles(t, migrationsDir))
}

// TestDestructiveChangeWarns pins current behavior: dropping a field or model
// prints a destructive-operation warning, and `migrate up` refuses to apply it
// without --allow-destructive.
func TestDestructiveChangeWarns(t *testing.T) {
	setupScenarioDB(t, "destructive")
	work := t.TempDir()
	modelsDir := filepath.Join(work, "models")
	migrationsDir := filepath.Join(work, "migrations")
	require.NoError(t, os.MkdirAll(modelsDir, 0o755))
	require.NoError(t, os.MkdirAll(migrationsDir, 0o755))

	writeModels := func(source string) {
		require.NoError(t, os.WriteFile(filepath.Join(modelsDir, "models.go"), []byte(source), 0o644))
	}

	// 1. Initial models with Customer and Widget.
	writeModels(scenarioDestructiveV1)
	out, err := sazRun(t, "makemigrations", "initial", "--auto", "--models", modelsDir, "--path", migrationsDir)
	require.NoError(t, err, out)
	require.Contains(t, out, filepath.Join(migrationsDir, "000001_initial.sql"))
	out, err = sazRun(t, "migrate", "up", "--path", migrationsDir)
	require.NoError(t, err, out)

	// 2. Remove field "email" from Customer: makemigrations warns about DropColumn.
	writeModels(scenarioDestructiveRemoveField)
	out, err = sazRun(t, "makemigrations", "remove_field", "--auto", "--models", modelsDir, "--path", migrationsDir)
	require.NoError(t, err, out)
	require.Contains(t, out, "Warning:")
	require.Contains(t, out, "contains destructive operation DropColumn customers.email")

	// 3. Remove model Widget: makemigrations warns about DropTable.
	writeModels(scenarioDestructiveRemoveModel)
	out, err = sazRun(t, "makemigrations", "remove_model", "--auto", "--models", modelsDir, "--path", migrationsDir)
	require.NoError(t, err, out)
	require.Contains(t, out, "Warning:")
	require.Contains(t, out, "contains destructive operation DropTable widgets")

	// 4. Applying the destructive migrations needs explicit intent.
	out, err = sazRun(t, "migrate", "up", "--path", migrationsDir)
	require.Error(t, err, out)
	require.Contains(t, err.Error()+out, "--allow-destructive")
	out, err = sazRun(t, "migrate", "up", "--allow-destructive", "--path", migrationsDir)
	require.NoError(t, err, out)
}

// TestDataTransformationBetweenSchemaSteps verifies that an ordered data migration
// runs between two schema migrations, and its effect is visible after migrate up.
func TestDataTransformationBetweenSchemaSteps(t *testing.T) {
	conn := setupScenarioDB(t, "transform")

	work := t.TempDir()
	modelsDir := filepath.Join(work, "models")
	migrationsDir := filepath.Join(work, "migrations")
	require.NoError(t, os.MkdirAll(modelsDir, 0o755))
	require.NoError(t, os.MkdirAll(migrationsDir, 0o755))

	writeModels := func(source string) {
		require.NoError(t, os.WriteFile(filepath.Join(modelsDir, "models.go"), []byte(source), 0o644))
	}

	// 1. First schema migration: Customer model with status defaulting to 'pending'.
	writeModels(scenarioDataTransformV1)
	out, err := sazRun(t, "makemigrations", "initial", "--auto", "--models", modelsDir, "--path", migrationsDir)
	require.NoError(t, err, out)
	require.Contains(t, out, filepath.Join(migrationsDir, "000001_initial.sql"))

	// Apply initial schema so we can insert rows.
	out, err = sazRun(t, "migrate", "up", "--path", migrationsDir)
	require.NoError(t, err, out)

	_, err = conn.Exec(`INSERT INTO customers (name, status) VALUES ('Alice', 'pending'), ('Bob', 'pending')`)
	require.NoError(t, err)

	// 2. Ordered data migration: empty migration template populated with data transformation.
	out, err = sazRun(t, "makemigrations", "backfill_status", "--empty", "--with-down", "--path", migrationsDir)
	require.NoError(t, err, out)

	testhelpers.WriteMigrationFile(t, filepath.Join(migrationsDir, "000002_backfill_status.sql"),
		"UPDATE customers SET status = 'active' WHERE status = 'pending';",
		"UPDATE customers SET status = 'pending' WHERE status = 'active';")

	// 3. Second schema migration: add column "tier" with default 'standard'.
	writeModels(scenarioDataTransformV2)
	out, err = sazRun(t, "makemigrations", "add_tier", "--auto", "--models", modelsDir, "--path", migrationsDir)
	require.NoError(t, err, out)
	require.Contains(t, out, filepath.Join(migrationsDir, "000003_add_tier.sql"))

	// 4. Apply migrations (runs data migration 000002 then schema migration 000003).
	out, err = sazRun(t, "migrate", "up", "--path", migrationsDir)
	require.NoError(t, err, out)

	// 5. Verify that the effect of the data transformation is visible.
	rows, err := conn.Query(`SELECT name, status, tier FROM customers ORDER BY name`)
	require.NoError(t, err)
	defer rows.Close()

	type customerRow struct {
		name   string
		status string
		tier   string
	}
	var results []customerRow
	for rows.Next() {
		var r customerRow
		require.NoError(t, rows.Scan(&r.name, &r.status, &r.tier))
		results = append(results, r)
	}
	require.NoError(t, rows.Err())

	require.Equal(t, []customerRow{
		{name: "Alice", status: "active", tier: "standard"},
		{name: "Bob", status: "active", tier: "standard"},
	}, results)
}

// setupScenarioDB creates a fresh Postgres database for one scenario and points
// the saz CLI at it through GOSAZ_DATABASE_* variables.
func setupScenarioDB(t *testing.T, prefix string) *sql.DB {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	opts := testhelpers.LocalPostgresOpts(t.Name())
	opts.DBName = fmt.Sprintf("%s_%d", prefix, time.Now().UnixNano())
	conn, dsn, cleanup, err := testhelpers.StartPostgresContainer(ctx, opts)
	if err != nil {
		testhelpers.SkipOrFailNoDB(t, "Postgres unavailable: %v", err)
	}
	t.Cleanup(func() { require.NoError(t, cleanup()) })

	u, err := url.Parse(dsn)
	require.NoError(t, err)
	password, _ := u.User.Password()
	for key, value := range map[string]string{
		"DRIVER": "postgres", "HOST": u.Hostname(), "PORT": u.Port(), "USER": u.User.Username(),
		"PASSWORD": password, "NAME": strings.TrimPrefix(u.Path, "/"), "SSLMODE": u.Query().Get("sslmode"),
	} {
		t.Setenv("GOSAZ_DATABASE_"+key, value)
	}
	return conn
}
