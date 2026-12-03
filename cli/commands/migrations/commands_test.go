package migrations

import (
	"github.com/gosaz-dev/gosaz/cli/core"
	"github.com/gosaz-dev/gosaz/config"
	"github.com/gosaz-dev/gosaz/db/migrate/runner"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/require"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func migrationConfig(dbPath string) *config.Config {
	cfg := &config.Config{Viper: viper.New()}
	cfg.Set("database.driver", "sqlite")
	cfg.Set("database.name", dbPath)
	return cfg
}
func writeTableMigration(t *testing.T, dir, version, table string) {
	t.Helper()
	writeSQLMigration(t, dir, version+"_"+table, "CREATE TABLE "+table+" (id INTEGER PRIMARY KEY);", "DROP TABLE "+table+";")
}

func TestMigrateUpDryRunPreviewsWithoutApplying(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "app.db")
	writeTableMigration(t, dir, "000001", "widgets")
	cmd := NewUpCommand().Definition()
	if err := cmd.Flags().Set("path", dir); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Flags().Set("dry-run", "true"); err != nil {
		t.Fatal(err)
	}
	ctx := &core.Context{Cmd: cmd, Config: migrationConfig(dbPath)}
	var output strings.Builder
	cmd.SetOut(&output)
	if err := NewUpCommand().Execute(ctx, nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "CREATE TABLE widgets") || !strings.Contains(output.String(), "No changes were made") {
		t.Fatalf("preview: %s", output.String())
	}
	if sqliteTableExists(t, dbPath, "widgets") {
		t.Fatal("dry run created the table")
	}
}

func TestMigrateRollbackRevertsLatestMigration(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "app.db")
	writeTableMigration(t, dir, "000001", "first")
	writeTableMigration(t, dir, "000002", "second")
	t.Setenv("GOSAZ_DATABASE_DRIVER", "sqlite")
	t.Setenv("GOSAZ_DATABASE_NAME", dbPath)
	t.Setenv("GOSAZ_SERVER_STORES", "memory")
	out, err := runMigrateCommand(t, NewUpCommand().Definition(), "--path", dir)
	if err != nil {
		t.Fatalf("up: %v: %s", err, out)
	}
	cmd := NewRollbackCommand().Definition()
	if err := cmd.Flags().Set("path", dir); err != nil {
		t.Fatal(err)
	}
	if err := NewRollbackCommand().Execute(&core.Context{Cmd: cmd, Config: migrationConfig(dbPath)}, nil); err != nil {
		t.Fatal(err)
	}
	if !sqliteTableExists(t, dbPath, "first") || sqliteTableExists(t, dbPath, "second") {
		t.Fatal("rollback should remove latest table only")
	}
}

func TestMakeMigrationsEmptyCreatesOneEmptyFile(t *testing.T) {
	dir := t.TempDir()
	cmd := NewMakeMigrationsCommand().Definition()
	if err := cmd.Flags().Set("path", dir); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Flags().Set("empty", "true"); err != nil {
		t.Fatal(err)
	}
	if err := NewMakeMigrationsCommand().Execute(&core.Context{Cmd: cmd}, []string{"blank"}); err != nil {
		t.Fatal(err)
	}
	assertEmptyMigration(t, dir)
}

func TestMakeMigrationsAutoReportsUnchangedSchema(t *testing.T) {
	models := t.TempDir()
	dir := t.TempDir()
	source := `package models
import "github.com/gosaz-dev/gosaz/schema"
type Widget struct { schema.BaseSchema; ID int64 }
func (Widget) Fields() []schema.Field { return []schema.Field{schema.Int64Field("id",schema.Primary(),schema.AutoIncrement()),schema.StringField("name")} }
func (Widget) Meta() schema.Meta { return schema.Meta{TableName:"widgets"} }
`
	if err := os.WriteFile(filepath.Join(models, "models.go"), []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	run := func(name string) string {
		cmd := NewMakeMigrationsCommand().Definition()
		for key, value := range map[string]string{"path": dir, "models": models, "auto": "true"} {
			if err := cmd.Flags().Set(key, value); err != nil {
				t.Fatal(err)
			}
		}
		var output strings.Builder
		cmd.SetOut(&output)
		if err := NewMakeMigrationsCommand().Execute(&core.Context{Cmd: cmd, Config: migrationConfig(filepath.Join(dir, "app.db"))}, []string{name}); err != nil {
			t.Fatal(err)
		}
		return output.String()
	}
	run("initial")
	if output := run("check"); !strings.Contains(output, "No changes detected") {
		t.Fatalf("unchanged schema: %s", output)
	}
	files, err := filepath.Glob(filepath.Join(dir, "*.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 {
		t.Fatalf("unchanged schema wrote files: %v", files)
	}
}

func TestUpAllowsOutOfOrderAndRollbackUsesApplicationOrder(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "app.db")
	configureMigrationDB(t, dbPath)
	writeTableMigration(t, dir, "000002", "second")
	out, err := runMigrateCommand(t, NewUpCommand().Definition(), "--path", dir)
	require.NoError(t, err, out)

	writeTableMigration(t, dir, "000001", "first")
	_, err = runMigrateCommand(t, NewUpCommand().Definition(), "--path", dir)
	require.ErrorIs(t, err, runner.ErrOutOfOrder)
	out, err = runMigrateCommand(t, NewUpCommand().Definition(), "--path", dir, "--allow-out-of-order")
	require.NoError(t, err, out)

	err = executeMigration(t, NewRollbackCommand(), dbPath, []string{"--path", dir, "--steps", "1"})
	require.NoError(t, err)
	require.False(t, sqliteTableExists(t, dbPath, "first"))
	require.True(t, sqliteTableExists(t, dbPath, "second"))

	err = executeMigration(t, NewRollbackCommand(), dbPath, []string{"--path", dir, "--to", "0"})
	require.NoError(t, err)
	require.False(t, sqliteTableExists(t, dbPath, "second"))
}

func TestRollbackRefusesForwardOnlyMigration(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "app.db")
	configureMigrationDB(t, dbPath)
	writeSQLMigration(t, dir, "000001_widgets", "CREATE TABLE widgets (id INTEGER PRIMARY KEY);", "")
	out, err := runMigrateCommand(t, NewUpCommand().Definition(), "--path", dir)
	require.NoError(t, err, out)
	err = executeMigration(t, NewRollbackCommand(), dbPath, []string{"--path", dir})
	require.ErrorIs(t, err, runner.ErrForwardOnly)
	require.ErrorContains(t, err, "-- gosaz:down")
	require.True(t, sqliteTableExists(t, dbPath, "widgets"))
}

func TestUpDryRunUsesLedgerWithoutCreatingDatabase(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "app.db")
	configureMigrationDB(t, dbPath)
	writeTableMigration(t, dir, "000002", "second")

	out, err := runMigrateCommand(t, NewUpCommand().Definition(), "--path", dir, "--dry-run")
	require.NoError(t, err, out)
	require.Contains(t, out, "CREATE TABLE second")
	require.NotContains(t, out, "DROP TABLE second")
	_, err = os.Stat(dbPath)
	require.ErrorIs(t, err, os.ErrNotExist)

	out, err = runMigrateCommand(t, NewUpCommand().Definition(), "--path", dir)
	require.NoError(t, err, out)
	writeTableMigration(t, dir, "000001", "first")
	out, err = runMigrateCommand(t, NewUpCommand().Definition(), "--path", dir, "--dry-run", "--allow-out-of-order")
	require.NoError(t, err, out)
	require.Contains(t, out, "CREATE TABLE first")
	require.NotContains(t, out, "CREATE TABLE second")
	require.False(t, sqliteTableExists(t, dbPath, "first"))
}
