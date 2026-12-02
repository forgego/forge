package migrations

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/forgego/forge/db"
	"github.com/forgego/forge/db/migrate/runner"
	"github.com/forgego/forge/db/migrate/sqlfile"
	"github.com/spf13/cobra"
)

func migrationPath(cmd *cobra.Command) string {
	path, _ := cmd.Flags().GetString("path")
	if path == "" {
		return "./migrations"
	}
	return path
}

func commandContext(cmd *cobra.Command) context.Context {
	if ctx := cmd.Context(); ctx != nil {
		return ctx
	}
	return context.Background()
}

func openCatalog(dir string) (*os.Root, error) {
	root, err := os.OpenRoot(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	return root, err
}

func loadCatalog(dir string) ([]sqlfile.ParsedFile, error) {
	root, err := openCatalog(dir)
	if err != nil || root == nil {
		return nil, err
	}
	defer root.Close()
	return sqlfile.ParseCatalog(root.FS(), ".")
}

func loadMigrations(dir string) ([]runner.Migration, error) {
	root, err := openCatalog(dir)
	if err != nil || root == nil {
		return nil, err
	}
	defer root.Close()
	return runner.FSSource(root.FS(), ".").Load()
}

// newAppRunner allows pending versions in any order for inspection and rollback.
func newAppRunner(database *db.DB, dir string) (*runner.Runner, error) {
	files, err := loadMigrations(dir)
	if err != nil {
		return nil, err
	}
	return runner.New(database.DB, runner.Config{Driver: database.Driver, AllowOutOfOrder: true}, runner.SliceSource(files))
}

func printLedgerRecord(out io.Writer, record runner.AppliedRecord) {
	fmt.Fprintf(out, "  [%06d] %s  applied_seq=%d  status=%s  direction=%s  statements=%d/%d\n",
		record.Version, record.Name, record.AppliedSeq, record.Status, record.Direction,
		record.AppliedStatements, record.TotalStatements)
	if record.ErrorMessage != "" {
		fmt.Fprintf(out, "    Error: %s\n", record.ErrorMessage)
	}
}

// migrationGap returns the first pair of versions separated by a gap.
func migrationGap(files []sqlfile.ParsedFile) (left, right uint64) {
	for i := 1; i < len(files); i++ {
		if files[i].Version-files[i-1].Version > 1 {
			return files[i-1].Version, files[i].Version
		}
	}
	return 0, 0
}

func createMigrationFile(dir, name, upSQL, downSQL string, files []sqlfile.ParsedFile) (string, error) {
	var last uint64
	if len(files) > 0 {
		last = files[len(files)-1].Version
	}
	if last >= math.MaxInt64 {
		return "", fmt.Errorf("migration version overflow")
	}
	if name == "" || strings.ContainsAny(name, "/\\<>:\"|?*\x00") || strings.HasSuffix(name, ".up") || strings.HasSuffix(name, ".down") {
		return "", fmt.Errorf("invalid migration name %q", name)
	}
	if err := os.MkdirAll(dir, 0750); err != nil {
		return "", err
	}
	path := filepath.Join(dir, fmt.Sprintf("%06d_%s.sql", last+1, name))
	// #nosec G304 -- name is validated above to contain no path separators or wildcards.
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return "", err
	}
	_, writeErr := f.WriteString(sqlfile.RenderFile(upSQL, downSQL, sqlfile.TxModeFile))
	closeErr := f.Close()
	if writeErr != nil || closeErr != nil {
		return "", errors.Join(writeErr, closeErr, os.Remove(path))
	}
	return path, nil
}
