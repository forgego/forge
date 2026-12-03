package generate_test

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	_ "github.com/lib/pq"
	_ "github.com/mattn/go-sqlite3"

	"github.com/gosaz-dev/gosaz/db/migrate/core"
	"github.com/gosaz-dev/gosaz/db/migrate/sqlfile"
)

// applyMigrations applies every migration in dir up, then down, then up
// again, proving the generated SQL is valid for driver. SQLite runs in a
// temporary database file. PostgreSQL runs in a scratch schema of
// GOSAZ_TEST_DATABASE_URL, and is skipped when no database is configured or
// reachable.
func applyMigrations(t *testing.T, driver core.Driver, dir string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	var conn *sql.Conn
	switch {
	case driver.IsSQLite():
		db, err := sql.Open("sqlite3", filepath.Join(t.TempDir(), "apply.db")+"?_foreign_keys=on")
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		if conn, err = db.Conn(ctx); err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
	case driver.IsPostgreSQL():
		url := os.Getenv("GOSAZ_TEST_DATABASE_URL")
		if url == "" {
			return
		}
		db, err := sql.Open("postgres", url)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		if conn, err = db.Conn(ctx); err != nil {
			t.Logf("PostgreSQL unreachable, not applying migrations: %v", err)
			return
		}
		defer conn.Close()
		schema := fmt.Sprintf("gosaz_gen_%d", time.Now().UnixNano())
		for _, stmt := range []string{"CREATE SCHEMA " + schema, "SET search_path TO " + schema} {
			if _, err := conn.ExecContext(ctx, stmt); err != nil {
				t.Logf("PostgreSQL unusable, not applying migrations: %v", err)
				return
			}
		}
		defer func() { _, _ = conn.ExecContext(context.Background(), "DROP SCHEMA "+schema+" CASCADE") }()
	default:
		return
	}

	files, err := sqlfile.ParseCatalog(os.DirFS(dir), ".")
	if err != nil {
		t.Fatal(err)
	}
	exec := func(file sqlfile.ParsedFile, body string) {
		t.Helper()
		if _, err := conn.ExecContext(ctx, body); err != nil {
			t.Fatalf("%s rejects %s: %v\n%s", driver, file.Filename, err, body)
		}
	}
	for _, file := range files {
		exec(file, file.UpSQL)
	}
	for i := len(files) - 1; i >= 0; i-- {
		if !files[i].HasDown {
			t.Fatalf("expected rollback SQL in %s", files[i].Filename)
		}
		exec(files[i], files[i].DownSQL)
	}
	for _, file := range files {
		exec(file, file.UpSQL)
	}
}
