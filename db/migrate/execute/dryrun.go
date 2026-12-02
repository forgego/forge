package execute

import (
	"context"
	"os"
	"strings"

	"github.com/forgego/forge/db/migrate/sqlfile"
)

// DryRunExecutor previews execution of a directory of migrations.
type DryRunExecutor struct {
	migrationsPath string
}

func NewDryRunExecutor(migrationsPath string) *DryRunExecutor {
	return &DryRunExecutor{migrationsPath: migrationsPath}
}

// PreviewMigrations returns the up SQL in version order without executing it.
func (e *DryRunExecutor) PreviewMigrations(ctx context.Context) ([]MigrationPreview, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	files, err := sqlfile.ParseCatalog(os.DirFS(e.migrationsPath), ".")
	if err != nil {
		return nil, err
	}
	previews := make([]MigrationPreview, 0, len(files))
	for _, file := range files {
		version, _, _ := strings.Cut(file.Filename, "_")
		previews = append(previews, MigrationPreview{Version: version, Name: file.Name, SQL: file.UpSQL})
	}
	return previews, nil
}

// MigrationPreview represents a migration that would be applied.
type MigrationPreview struct {
	Version string
	Name    string
	SQL     string
}
