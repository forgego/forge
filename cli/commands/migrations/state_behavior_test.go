package migrations

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gosaz-dev/gosaz/cli/core"
	"github.com/spf13/cobra"
)

func executeMigration(t *testing.T, command interface {
	Definition() *cobra.Command
	Execute(*core.Context, []string) error
}, dbPath string, flags []string, args ...string) error {
	t.Helper()
	def := command.Definition()
	if err := def.ParseFlags(flags); err != nil {
		t.Fatal(err)
	}
	return command.Execute(&core.Context{Cmd: def, Config: migrationConfig(dbPath)}, args)
}

func TestLegacyCommandsCannotFabricateMigrationHistory(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "app.db")
	writeTableMigration(t, dir, "000001", "widgets")

	for _, tc := range []struct {
		command core.Command
		flags   []string
		args    []string
		message string
	}{
		{NewFakeCommand(), nil, []string{"1"}, "fake is unavailable"},
		{NewFakeCommand(), []string{"--fake-initial"}, nil, "fake is unavailable"},
		{NewForceCommand(), nil, []string{"1"}, "force is unavailable"},
		{NewBaselineCommand(), []string{"--adopt"}, nil, "--adopt is unavailable"},
	} {
		err := executeMigration(t, tc.command, dbPath, append([]string{"--path", dir}, tc.flags...), tc.args...)
		if err == nil || !strings.Contains(err.Error(), tc.message) {
			t.Fatalf("want %q, got %v", tc.message, err)
		}
	}
	if _, err := os.Stat(dbPath); !os.IsNotExist(err) {
		t.Fatalf("legacy commands touched the database: %v", err)
	}
}

// migrate exposes the migration management commands.
func TestMigrateGroupsMigrationCommands(t *testing.T) {
	group := NewMigrateGroup()
	if group.Definition().Use != "migrate" {
		t.Fatal("wrong group name")
	}
	names := map[string]bool{}
	for _, c := range group.Commands() {
		names[strings.Fields(c.Definition().Use)[0]] = true
	}
	for _, name := range []string{"up", "rollback", "lint", "makemigrations", "fake", "force", "recover", "baseline"} {
		if !names[name] {
			t.Fatalf("missing %s", name)
		}
	}
}

// rollback reverts the newest applied migration and retains older tables.
func TestRollbackRevertsNewestAppliedMigration(t *testing.T) {
	root := t.TempDir()
	migrations := filepath.Join(root, "migrations")
	if err := os.Mkdir(migrations, 0700); err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(root, "app.db")
	writeTableMigration(t, migrations, "000001", "first")
	writeTableMigration(t, migrations, "000002", "second")
	if err := executeMigration(t, NewUpCommand(), dbPath, []string{"--path", migrations}); err != nil {
		t.Fatal(err)
	}
	if err := executeMigration(t, NewRollbackCommand(), dbPath, []string{"--path", migrations}); err != nil {
		t.Fatal(err)
	}
	if !sqliteTableExists(t, dbPath, "first") || sqliteTableExists(t, dbPath, "second") {
		t.Fatal("rollback did not retain first and remove second")
	}
}
