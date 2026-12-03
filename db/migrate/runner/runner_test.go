package runner

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/forgego/forge/db/migrate/sqlfile"
	_ "github.com/mattn/go-sqlite3"
)

func sqliteDB(t *testing.T, path string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite3", path)
	must(t, err)
	t.Cleanup(func() { must(t, db.Close()) })
	return db
}

func newRunner(t *testing.T, db *sql.DB, cfg Config, source Source) *Runner {
	t.Helper()
	r, err := New(db, cfg, source)
	must(t, err)
	return r
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func wantError(t *testing.T, err, want error) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Fatalf("got %v, want %v", err, want)
	}
}

func execSQL(t *testing.T, db *sql.DB, query string) {
	t.Helper()
	_, err := db.ExecContext(t.Context(), query)
	must(t, err)
}

func count(t *testing.T, db *sql.DB, query string) int {
	t.Helper()
	var n int
	must(t, db.QueryRowContext(t.Context(), query).Scan(&n))
	return n
}

func TestSQLiteTransactionalFailure(t *testing.T) {
	db := sqliteDB(t, filepath.Join(t.TempDir(), "migrations.db"))
	r := newRunner(t, db, Config{Driver: "sqlite"}, SliceSource([]Migration{{
		Version: 1, UpSQL: "CREATE TABLE widgets(id); INSERT INTO missing VALUES (1);",
	}}))
	if err := r.Apply(t.Context()); err == nil {
		t.Fatal("expected SQL execution error")
	}
	if got := count(t, db, "SELECT count(*) FROM gosaz_migrations"); got != 0 {
		t.Fatalf("ledger rows = %d, want 0", got)
	}
	if got := count(t, db, "SELECT count(*) FROM sqlite_master WHERE name='widgets'"); got != 0 {
		t.Fatal("failed migration left its table behind")
	}
}

func TestSQLiteCompetingWriters(t *testing.T) {
	path := filepath.Join(t.TempDir(), "migrations.db")
	testCompetingWriters(t, sqliteDB(t, path), sqliteDB(t, path), Config{Driver: "sqlite3"})
}

func TestSQLiteAdoptsDefaultLegacyLedger(t *testing.T) {
	db := sqliteDB(t, filepath.Join(t.TempDir(), "migrations.db"))
	ctx := t.Context()
	first := Migration{Version: 1, Name: "first", UpSQL: "CREATE TABLE first(id INTEGER);"}
	second := Migration{Version: 2, Name: "second", UpSQL: "CREATE TABLE second(id INTEGER);"}

	legacy := newRunner(t, db, Config{Driver: DriverSQLite, Table: "forge_migrations"}, SliceSource([]Migration{first}))
	must(t, legacy.Apply(ctx))

	current := newRunner(t, db, Config{Driver: DriverSQLite}, SliceSource([]Migration{first, second}))
	status, err := current.Status(ctx)
	must(t, err)
	if len(status.Applied) != 1 || status.Applied[0].Version != 1 || len(status.Pending) != 1 || status.Pending[0].Version != 2 {
		t.Fatalf("status before adoption = %+v", status)
	}
	if count(t, db, "SELECT count(*) FROM sqlite_master WHERE name='forge_migrations'") != 1 ||
		count(t, db, "SELECT count(*) FROM sqlite_master WHERE name='gosaz_migrations'") != 0 {
		t.Fatal("read-only status renamed the legacy ledger")
	}

	must(t, current.Apply(ctx))
	if count(t, db, "SELECT count(*) FROM sqlite_master WHERE name IN ('gosaz_migrations', 'gosaz_migrations_meta')") != 2 ||
		count(t, db, "SELECT count(*) FROM sqlite_master WHERE name IN ('forge_migrations', 'forge_migrations_meta')") != 0 {
		t.Fatal("apply did not rename the legacy ledger and metadata")
	}
	if count(t, db, "SELECT count(*) FROM gosaz_migrations") != 2 || count(t, db, "SELECT count(*) FROM first") != 0 || count(t, db, "SELECT count(*) FROM second") != 0 {
		t.Fatal("apply did not preserve the ledger rows and apply only the pending migration")
	}
}

func TestSQLiteRejectsBothDefaultLedgers(t *testing.T) {
	db := sqliteDB(t, filepath.Join(t.TempDir(), "migrations.db"))
	ctx := t.Context()
	migration := Migration{Version: 1, UpSQL: "SELECT 1;"}
	must(t, newRunner(t, db, Config{Driver: DriverSQLite, Table: LegacyDefaultTable}, SliceSource([]Migration{migration})).Apply(ctx))
	must(t, newRunner(t, db, Config{Driver: DriverSQLite, Table: DefaultTable}, SliceSource([]Migration{migration})).Apply(ctx))

	err := newRunner(t, db, Config{Driver: DriverSQLite}, SliceSource([]Migration{migration})).Apply(ctx)
	if err == nil || !strings.Contains(err.Error(), "both gosaz_migrations and forge_migrations exist; keep the one in use and drop the other") {
		t.Fatalf("got %v, want both-ledgers error", err)
	}
}

func TestSQLiteFreshDefaultLedger(t *testing.T) {
	db := sqliteDB(t, filepath.Join(t.TempDir(), "migrations.db"))
	must(t, newRunner(t, db, Config{Driver: DriverSQLite}, SliceSource([]Migration{{Version: 1, UpSQL: "SELECT 1;"}})).Apply(t.Context()))
	if count(t, db, "SELECT count(*) FROM sqlite_master WHERE name='gosaz_migrations'") != 1 ||
		count(t, db, "SELECT count(*) FROM sqlite_master WHERE name='forge_migrations'") != 0 {
		t.Fatal("fresh apply did not create only gosaz_migrations")
	}
}

func testCompetingWriters(t *testing.T, first, second *sql.DB, cfg Config) {
	t.Helper()
	ctx := t.Context()
	entered, release := make(chan struct{}), make(chan struct{})
	var calls atomic.Int32
	source := SliceSource([]Migration{NewGoMigration(1, "competing_writers", func(ctx context.Context, tx DBTX) error {
		if calls.Add(1) != 1 {
			return errors.New("migration executed twice")
		}
		close(entered)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-release:
		}
		_, err := tx.ExecContext(ctx, "CREATE TABLE widgets(id INTEGER)")
		return err
	})})
	r1 := newRunner(t, first, cfg, source)
	r2 := newRunner(t, second, cfg, source)
	cfg.LockWait = 100 * time.Millisecond
	blocked := newRunner(t, second, cfg, source)
	done, competing := make(chan error, 1), make(chan error, 1)
	go func() { done <- r1.Apply(ctx) }()
	select {
	case <-entered:
	case err := <-done:
		t.Fatalf("first writer exited before executing the migration: %v", err)
	}
	go func() { competing <- blocked.Apply(ctx) }()
	wantError(t, <-competing, context.DeadlineExceeded)
	go func() { competing <- r2.Apply(ctx) }()
	close(release)
	must(t, <-done)
	must(t, <-competing)
	if got := calls.Load(); got != 1 {
		t.Fatalf("migration executed %d times", got)
	}
}

func TestSQLiteOutOfOrderAndRollbackSequence(t *testing.T) {
	db := sqliteDB(t, filepath.Join(t.TempDir(), "migrations.db"))
	cfg := Config{Driver: "sqlite3"}
	m1 := Migration{Version: 1, UpSQL: "CREATE TABLE one(id)"}
	m2 := Migration{Version: 2, UpSQL: "CREATE TABLE two(id)", DownSQL: "DROP TABLE two"}
	m3 := Migration{Version: 3, UpSQL: "CREATE TABLE three(id)"}
	must(t, newRunner(t, db, cfg, SliceSource([]Migration{m1, m2, m3})).ApplyTo(t.Context(), 1))
	must(t, newRunner(t, db, cfg, SliceSource([]Migration{m1, m3})).Apply(t.Context()))
	source := SliceSource([]Migration{m3, m2, m1})
	strict := newRunner(t, db, cfg, source)
	plan, err := strict.Plan(t.Context())
	wantError(t, err, ErrOutOfOrder)
	if !reflect.DeepEqual(plan.OutOfOrder, []uint64{2}) {
		t.Fatalf("out-of-order versions = %v", plan.OutOfOrder)
	}
	wantError(t, strict.Apply(t.Context()), ErrOutOfOrder)
	cfg.AllowOutOfOrder = true
	permissive := newRunner(t, db, cfg, source)
	must(t, permissive.Apply(t.Context()))
	status, err := permissive.Status(t.Context())
	must(t, err)
	if len(status.Applied) != 3 || status.Applied[0].Version != 2 || status.Applied[0].AppliedSeq != 3 {
		t.Fatalf("unexpected ledger order: %+v", status.Applied)
	}
	must(t, permissive.Rollback(t.Context(), 1))
	if count(t, db, "SELECT count(*) FROM sqlite_master WHERE name IN ('one', 'three')") != 2 ||
		count(t, db, "SELECT count(*) FROM sqlite_master WHERE name = 'two'") != 0 {
		t.Fatal("rollback did not undo only version 2")
	}
}

func TestLateDownAndForwardOnlyPreflight(t *testing.T) {
	db := sqliteDB(t, filepath.Join(t.TempDir(), "migrations.db"))
	cfg := Config{Driver: "sqlite"}
	files := fstest.MapFS{
		"1_base.sql": {Data: []byte("CREATE TABLE base(id);")},
		"2_next.sql": {Data: []byte("CREATE TABLE next(id);\n-- forge:down\nDROP TABLE next;")},
	}
	r := newRunner(t, db, cfg, FSSource(files, "."))
	must(t, r.Apply(t.Context()))
	wantError(t, r.RollbackTo(t.Context(), 0), ErrForwardOnly)
	if count(t, db, "SELECT count(*) FROM next") != 0 || count(t, db, "SELECT count(*) FROM gosaz_migrations") != 2 {
		t.Fatal("forward-only preflight changed the database")
	}
	files["1_base.sql"].Data = []byte("CREATE TABLE base(id);\n-- forge:down\nDROP TABLE base;")
	_, err := r.Plan(t.Context())
	must(t, err)
	must(t, r.RollbackTo(t.Context(), 0))
	if got := count(t, db, "SELECT count(*) FROM gosaz_migrations"); got != 0 {
		t.Fatalf("ledger rows = %d, want 0", got)
	}
}

func TestRejectedMigrationSQL(t *testing.T) {
	for _, tc := range []struct {
		name, sql, message string
		mode               sqlfile.TxMode
	}{
		{"none", "SELECT 1", "SQLite", sqlfile.TxModeNone},
		{"begin", "BEGIN; SELECT 1; COMMIT;", "forge:txmode none", sqlfile.TxModeFile},
		{"concurrent index", "CREATE INDEX CONCURRENTLY ix ON widgets(id)", "forge:txmode none", sqlfile.TxModeFile},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := sqliteDB(t, filepath.Join(t.TempDir(), "migrations.db"))
			r := newRunner(t, db, Config{Driver: "sqlite"}, SliceSource([]Migration{{
				Version: 1, UpSQL: tc.sql, TxMode: tc.mode,
			}}))
			if err := r.Apply(t.Context()); err == nil || !strings.Contains(err.Error(), tc.message) {
				t.Fatalf("got %v, want error containing %q", err, tc.message)
			}
		})
	}
}

func TestLegacyLedger(t *testing.T) {
	for _, legacy := range []string{"schema_migrations", "forge_migration_checksums", "forge_framework_migrations"} {
		t.Run(legacy, func(t *testing.T) {
			db := sqliteDB(t, filepath.Join(t.TempDir(), "migrations.db"))
			execSQL(t, db, "CREATE TABLE "+legacy+"(version INTEGER, dirty INTEGER)")
			cfg := Config{Driver: "sqlite"}
			if legacy == "forge_framework_migrations" {
				cfg.Table = legacy
			}
			r := newRunner(t, db, cfg, SliceSource(nil))
			wantError(t, r.Apply(t.Context()), ErrLegacyLedger)
			if got := count(t, db, "SELECT count(*) FROM sqlite_master WHERE type='table'"); got != 1 {
				t.Fatalf("table count = %d, want 1", got)
			}
		})
	}
}

func TestReadOnlyReadiness(t *testing.T) {
	path := filepath.Join(t.TempDir(), "migrations.db")
	db := sqliteDB(t, path)
	execSQL(t, db, "CREATE TABLE app(id)")
	cfg := Config{Driver: "sqlite"}
	ro := sqliteDB(t, "file:"+path+"?mode=ro")
	m1 := Migration{Version: 1, UpSQL: "SELECT 1"}
	m2 := Migration{Version: 2, UpSQL: "SELECT 2"}
	r := newRunner(t, ro, cfg, SliceSource([]Migration{m1}))
	wantError(t, r.CheckMigrated(t.Context()), ErrNotMigrated)
	if got := count(t, db, "SELECT count(*) FROM sqlite_master WHERE name='gosaz_migrations'"); got != 0 {
		t.Fatal("readiness created the ledger")
	}
	must(t, newRunner(t, db, cfg, SliceSource([]Migration{m1, m2})).Apply(t.Context()))
	must(t, r.CheckMigrated(t.Context()))
	wantError(t, newRunner(t, ro, cfg, SliceSource([]Migration{{Version: 4}})).CheckMigrated(t.Context()), ErrNotMigrated)
	execSQL(t, db, "UPDATE gosaz_migrations SET status='failed' WHERE version=2")
	wantError(t, r.CheckMigrated(t.Context()), ErrNotMigrated)
}

func TestPlanChecksCatalogOnceAndReportsPolicyErrors(t *testing.T) {
	db := sqliteDB(t, filepath.Join(t.TempDir(), "migrations.db"))
	ctx := t.Context()
	cfg := Config{Driver: "sqlite"}
	m4 := Migration{Version: 4, UpSQL: "SELECT 4"}
	must(t, newRunner(t, db, cfg, SliceSource([]Migration{m4})).Apply(ctx))
	var loads, checked int
	source := loadFunc(func() ([]Migration, error) {
		loads++
		return []Migration{m4, {Version: 1, UpSQL: "DROP TABLE a"}, {Version: 3, UpSQL: "DROP TABLE b"}}, nil
	})
	cfg.DestructiveChecker = func(upSQL string) ([]string, error) {
		checked++
		return []string{upSQL}, nil
	}
	plan, err := newRunner(t, db, cfg, source).Plan(ctx)
	wantError(t, err, ErrOutOfOrder)
	if !reflect.DeepEqual(plan.OutOfOrder, []uint64{1, 3}) || loads != 1 {
		t.Fatalf("out-of-order versions = %v, source loads = %d", plan.OutOfOrder, loads)
	}
	cfg.AllowOutOfOrder = true
	plan, err = newRunner(t, db, cfg, source).Plan(ctx)
	wantError(t, err, ErrDestructiveBlocked)
	if len(plan.Destructive) != 2 || loads != 2 || checked != 2 {
		t.Fatalf("destructive operations = %v, source loads = %d, checker calls = %d", plan.Destructive, loads, checked)
	}
	cfg.AllowDestructive = true
	_, err = newRunner(t, db, cfg, source).Plan(ctx)
	must(t, err)
}

func TestPlanRejectsMissingAndChangedUp(t *testing.T) {
	db := sqliteDB(t, filepath.Join(t.TempDir(), "migrations.db"))
	cfg := Config{Driver: "sqlite"}
	ctx := t.Context()
	version := Migration{Version: 1, UpSQL: "SELECT 1"}
	must(t, newRunner(t, db, cfg, SliceSource([]Migration{version})).Apply(ctx))
	_, err := newRunner(t, db, cfg, SliceSource(nil)).Plan(ctx)
	wantError(t, err, ErrMigrationMissing)
	version.UpSQL = "SELECT 2"
	r := newRunner(t, db, cfg, SliceSource([]Migration{version}))
	_, err = r.Plan(ctx)
	wantError(t, err, ErrChecksumMismatch)
	wantError(t, r.Apply(ctx), ErrChecksumMismatch)
}

func TestApplyPropagatesSourceAndCheckerErrors(t *testing.T) {
	db := sqliteDB(t, filepath.Join(t.TempDir(), "migrations.db"))
	cfg := Config{Driver: "sqlite", AllowDestructive: true}
	ctx := t.Context()
	sourceErr := errors.New("source error")
	source := loadFunc(func() ([]Migration, error) { return nil, sourceErr })
	wantError(t, newRunner(t, db, cfg, source).Apply(ctx), sourceErr)
	checkErr := errors.New("checker error")
	cfg.DestructiveChecker = func(string) ([]string, error) { return nil, checkErr }
	r := newRunner(t, db, cfg, SliceSource([]Migration{{Version: 1, UpSQL: "SELECT 1"}}))
	wantError(t, r.Apply(ctx), checkErr)
	if count(t, db, "SELECT count(*) FROM sqlite_master WHERE name='gosaz_migrations'") != 0 {
		t.Fatal("source or checker failure created the ledger")
	}
}

func TestSQLiteDownFailurePreservesAppliedMigration(t *testing.T) {
	db := sqliteDB(t, filepath.Join(t.TempDir(), "migrations.db"))
	r := newRunner(t, db, Config{Driver: "sqlite", Table: "9_Custom"}, SliceSource([]Migration{{
		Version: 1,
		UpSQL:   "CREATE TABLE widgets(id);",
		DownSQL: "DROP TABLE widgets; DELETE FROM missing;",
	}}))
	ctx := t.Context()
	must(t, r.Apply(ctx))
	if err := r.Rollback(ctx, 1); err == nil {
		t.Fatal("expected SQL execution error")
	}
	must(t, r.CheckMigrated(ctx))
	if count(t, db, "SELECT count(*) FROM widgets") != 0 {
		t.Fatal("unexpected widgets rows")
	}
	if _, err := New(db, Config{Driver: "sqlite", Table: "invalid table"}, SliceSource(nil)); err == nil {
		t.Fatal("expected unsafe ledger name to be rejected")
	}
	if _, err := New(db, Config{Driver: "sqlite", LegacyTable: "invalid table"}, SliceSource(nil)); err == nil {
		t.Fatal("expected unsafe legacy ledger name to be rejected")
	}
	if _, err := New(db, Config{Driver: "sqlite", Table: "same", LegacyTable: "same"}, SliceSource(nil)); err == nil {
		t.Fatal("expected identical current and legacy ledger names to be rejected")
	}
}

func TestLedgerFormatVersionAndSharedSchemaMigrations(t *testing.T) {
	db := sqliteDB(t, filepath.Join(t.TempDir(), "migrations.db"))
	// A non-golang-migrate schema_migrations table (no dirty column) must not block Forge.
	execSQL(t, db, "CREATE TABLE schema_migrations(version TEXT PRIMARY KEY)")
	r := newRunner(t, db, Config{Driver: "sqlite"}, SliceSource([]Migration{{Version: 1, UpSQL: "CREATE TABLE widgets(id);"}}))
	must(t, r.Apply(t.Context()))

	var ver string
	must(t, db.QueryRowContext(t.Context(), "SELECT value FROM gosaz_migrations_meta WHERE key = 'format_version'").Scan(&ver))
	if ver != "1" {
		t.Fatalf("format_version = %q, want 1", ver)
	}

	execSQL(t, db, "UPDATE gosaz_migrations_meta SET value = '99' WHERE key = 'format_version'")
	if err := r.Apply(t.Context()); err == nil || !strings.Contains(err.Error(), "newer than this binary supports") {
		t.Fatalf("expected newer format_version error, got %v", err)
	}
}
