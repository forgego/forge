package appcli

import (
	"bytes"
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/gosaz-dev/gosaz/config"
	"github.com/gosaz-dev/gosaz/db/migrate/runner"
	_ "github.com/mattn/go-sqlite3"
	"github.com/stretchr/testify/require"
)

func newTestSQLiteConfig(t *testing.T) (*config.Config, string) {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "app.db")
	cfg := config.NewConfig()
	cfg.Viper.Set("database.driver", "sqlite3")
	cfg.Viper.Set("database.name", dbPath)
	return cfg, dbPath
}

func TestAppCLIProtocolAndPassthrough(t *testing.T) {
	var out, errOut bytes.Buffer
	handled, err := HandleWithIO(nil, nil, []string{"serve"}, &out, &errOut)
	require.NoError(t, err)
	require.False(t, handled)

	handled, err = HandleWithIO(nil, nil, []string{"migrate", "__protocol"}, &out, &errOut)
	require.NoError(t, err)
	require.True(t, handled)
	require.Contains(t, out.String(), "gosaz-migrate-protocol=1")
}

func TestAppCLIRejectsPathFlag(t *testing.T) {
	cfg, _ := newTestSQLiteConfig(t)
	var out, errOut bytes.Buffer
	handled, err := HandleWithIO(cfg, runner.SliceSource(nil), []string{"migrate", "status", "--path", "./migrations"}, &out, &errOut)
	require.True(t, handled)
	require.ErrorContains(t, err, "--path cannot be used with embedded application migrations")
}

func TestAppCLIEmbeddedMixedSQLAndGoLifecycle(t *testing.T) {
	cfg, dbPath := newTestSQLiteConfig(t)
	sqlFS := fstest.MapFS{
		"000001_init.sql": &fstest.MapFile{
			Data: []byte("CREATE TABLE widgets (id INTEGER PRIMARY KEY, label TEXT NOT NULL);\n-- gosaz:down\nDROP TABLE widgets;\n"),
		},
	}
	goSrc := runner.SliceSource([]runner.Migration{
		runner.NewGoMigration(2, "seed_widget",
			func(ctx context.Context, tx runner.DBTX) error {
				_, err := tx.ExecContext(ctx, "INSERT INTO widgets (id, label) VALUES (1, 'from-go')")
				return err
			},
			runner.WithGoDown(func(ctx context.Context, tx runner.DBTX) error {
				_, err := tx.ExecContext(ctx, "DELETE FROM widgets WHERE id = 1")
				return err
			}),
		),
	})
	src := runner.CompositeSource(runner.FSSource(sqlFS, "."), goSrc)

	run := func(args ...string) string {
		var out, errOut bytes.Buffer
		handled, err := HandleWithIO(cfg, src, args, &out, &errOut)
		require.True(t, handled)
		require.NoError(t, err, "out=%s err=%s", out.String(), errOut.String())
		return out.String()
	}

	out := run("migrate", "up")
	require.Contains(t, out, "Migrations applied successfully")

	raw, err := sql.Open("sqlite3", dbPath)
	require.NoError(t, err)
	defer raw.Close()
	var label string
	require.NoError(t, raw.QueryRow("SELECT label FROM widgets WHERE id = 1").Scan(&label))
	require.Equal(t, "from-go", label)

	statusOut := run("migrate", "status")
	require.Contains(t, statusOut, "000001_init.sql")
	require.Contains(t, statusOut, "000002_seed_widget.go")

	baseOut := run("migrate", "baseline")
	require.Contains(t, baseOut, "Verified 2 applied migration up checksum(s)")

	run("migrate", "rollback", "--steps", "1")
	var count int
	require.NoError(t, raw.QueryRow("SELECT count(*) FROM widgets").Scan(&count))
	require.Zero(t, count)

	toOut := run("migrate", "to", "2")
	require.Contains(t, toOut, "Application migrations at version 2")
	require.NoError(t, raw.QueryRow("SELECT count(*) FROM widgets").Scan(&count))
	require.Equal(t, 1, count)
}
