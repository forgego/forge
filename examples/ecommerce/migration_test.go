package main

import (
	"os"
	"testing"

	"github.com/gosaz-dev/gosaz/db/migrate/core"
	"github.com/gosaz-dev/gosaz/db/migrate/generate"
	"github.com/gosaz-dev/gosaz/db/migrate/sqlfile"
)

func TestEcommerceModelsGeneratePostgresMigration(t *testing.T) {
	migrations := t.TempDir()
	generator, err := generate.NewMigrationGeneratorForDriver("app", migrations, core.DriverPostgreSQL)
	if err != nil {
		t.Fatal(err)
	}
	if err := generator.GenerateMigrationsWithOptions("initial", generate.GenerateOptions{WithDown: true}); err != nil {
		t.Fatal(err)
	}
	files, err := sqlfile.ParseCatalog(os.DirFS(migrations), ".")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 {
		t.Fatalf("expected one migration file, got %d", len(files))
	}
	if files[0].Filename != "000001_initial.sql" {
		t.Fatalf("expected 000001_initial.sql, got %s", files[0].Filename)
	}
	if files[0].UpSQL == "" || files[0].DownSQL == "" {
		t.Fatal("expected up and down SQL in 000001_initial.sql")
	}
}
