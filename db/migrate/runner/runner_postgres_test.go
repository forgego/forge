package runner

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/forgego/forge/db/migrate/sqlfile"
	_ "github.com/lib/pq"
)

func postgresDB(t *testing.T, dsn string) *sql.DB {
	t.Helper()
	db, err := sql.Open("postgres", dsn)
	must(t, err)
	t.Cleanup(func() { must(t, db.Close()) })
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	must(t, db.PingContext(ctx))
	return db
}

func testPostgres(t *testing.T) (*sql.DB, string, string) {
	t.Helper()
	dsn := os.Getenv("FORGE_TEST_DATABASE_URL")
	if dsn == "" {
		if os.Getenv("FORGE_REQUIRE_DB") == "1" {
			t.Fatal("FORGE_TEST_DATABASE_URL is required for PostgreSQL migration tests")
		}
		t.Skip("FORGE_TEST_DATABASE_URL is unset")
	}
	admin := postgresDB(t, dsn)
	schema := fmt.Sprintf("runner_test_%d", time.Now().UnixNano())
	execSQL(t, admin, "CREATE SCHEMA "+schema)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, err := admin.ExecContext(ctx, "DROP SCHEMA "+schema+" CASCADE")
		must(t, err)
	})
	dsn = withPostgresParam(t, dsn, "search_path", schema)
	return postgresDB(t, dsn), dsn, schema
}

func withPostgresParam(t *testing.T, dsn, key, value string) string {
	t.Helper()
	if strings.HasPrefix(dsn, "postgres://") || strings.HasPrefix(dsn, "postgresql://") {
		u, err := url.Parse(dsn)
		must(t, err)
		q := u.Query()
		q.Set(key, value)
		u.RawQuery = q.Encode()
		return u.String()
	}
	return dsn + " " + key + "=" + value
}

func TestPostgresCompetingWriters(t *testing.T) {
	db, dsn, schema := testPostgres(t)
	testCompetingWriters(t, db, postgresDB(t, dsn), Config{Driver: "postgresql", Schema: schema})
}

func TestPostgresAdoptsDefaultLegacyLedger(t *testing.T) {
	db, _, schema := testPostgres(t)
	ctx := t.Context()
	first := Migration{Version: 1, Name: "first", UpSQL: "CREATE TABLE first(id INTEGER);"}
	second := Migration{Version: 2, Name: "second", UpSQL: "CREATE TABLE second(id INTEGER);"}

	legacy := newRunner(t, db, Config{Driver: DriverPostgres, Schema: schema, Table: "forge_migrations"}, SliceSource([]Migration{first}))
	must(t, legacy.Apply(ctx))

	current := newRunner(t, db, Config{Driver: DriverPostgres, Schema: schema}, SliceSource([]Migration{first, second}))
	status, err := current.Status(ctx)
	must(t, err)
	if len(status.Applied) != 1 || status.Applied[0].Version != 1 || len(status.Pending) != 1 || status.Pending[0].Version != 2 {
		t.Fatalf("status before adoption = %+v", status)
	}
	if count(t, db, "SELECT count(*) FROM pg_tables WHERE schemaname=current_schema() AND tablename='forge_migrations'") != 1 ||
		count(t, db, "SELECT count(*) FROM pg_tables WHERE schemaname=current_schema() AND tablename='gosaz_migrations'") != 0 {
		t.Fatal("read-only status renamed the legacy ledger")
	}

	must(t, current.Apply(ctx))
	if count(t, db, "SELECT count(*) FROM pg_tables WHERE schemaname=current_schema() AND tablename IN ('gosaz_migrations', 'gosaz_migrations_meta')") != 2 ||
		count(t, db, "SELECT count(*) FROM pg_tables WHERE schemaname=current_schema() AND tablename IN ('forge_migrations', 'forge_migrations_meta')") != 0 {
		t.Fatal("apply did not rename the legacy ledger and metadata")
	}
	if count(t, db, "SELECT count(*) FROM gosaz_migrations") != 2 {
		t.Fatal("apply did not preserve the ledger rows and apply only the pending migration")
	}
}

func TestPostgresRejectsBothDefaultLedgers(t *testing.T) {
	db, _, schema := testPostgres(t)
	ctx := t.Context()
	migration := Migration{Version: 1, UpSQL: "SELECT 1;"}
	must(t, newRunner(t, db, Config{Driver: DriverPostgres, Schema: schema, Table: LegacyDefaultTable}, SliceSource([]Migration{migration})).Apply(ctx))
	must(t, newRunner(t, db, Config{Driver: DriverPostgres, Schema: schema, Table: DefaultTable}, SliceSource([]Migration{migration})).Apply(ctx))

	err := newRunner(t, db, Config{Driver: DriverPostgres, Schema: schema}, SliceSource([]Migration{migration})).Apply(ctx)
	if err == nil || !strings.Contains(err.Error(), "both gosaz_migrations and forge_migrations exist; keep the one in use and drop the other") {
		t.Fatalf("got %v, want both-ledgers error", err)
	}
}

func TestPostgresFreshDefaultLedger(t *testing.T) {
	db, _, schema := testPostgres(t)
	must(t, newRunner(t, db, Config{Driver: DriverPostgres, Schema: schema}, SliceSource([]Migration{{Version: 1, UpSQL: "SELECT 1;"}})).Apply(t.Context()))
	if count(t, db, "SELECT count(*) FROM pg_tables WHERE schemaname=current_schema() AND tablename='gosaz_migrations'") != 1 ||
		count(t, db, "SELECT count(*) FROM pg_tables WHERE schemaname=current_schema() AND tablename='forge_migrations'") != 0 {
		t.Fatal("fresh apply did not create only gosaz_migrations")
	}
}

func TestPostgresTransactionalFailure(t *testing.T) {
	db, _, schema := testPostgres(t)
	failure := errors.New("stop after creating the table")
	cfg := Config{Driver: DriverPostgres, Schema: schema, DDLLockTimeout: 250 * time.Millisecond, StatementTimeout: 500 * time.Millisecond}
	r := newRunner(t, db, cfg, SliceSource([]Migration{NewGoMigration(1, "tx_failure", func(ctx context.Context, tx DBTX) error {
		if _, ok := tx.(*sql.Tx); ok {
			return fmt.Errorf("Go migration exposed raw *sql.Tx")
		}
		var lock, statement string
		if err := tx.QueryRowContext(ctx, "SELECT current_setting('lock_timeout'), current_setting('statement_timeout')").
			Scan(&lock, &statement); err != nil {
			return err
		}
		if lock != "250ms" || statement != "500ms" {
			return fmt.Errorf("unexpected local timeouts %q and %q", lock, statement)
		}
		if _, err := tx.ExecContext(ctx, "CREATE TABLE widgets(id INTEGER)"); err != nil {
			return err
		}
		return failure
	})}))
	wantError(t, r.Apply(t.Context()), failure)
	if count(t, db, "SELECT count(*) FROM gosaz_migrations") != 0 ||
		count(t, db, "SELECT count(*) FROM pg_tables WHERE schemaname = current_schema() AND tablename = 'widgets'") != 0 {
		t.Fatal("transactional failure left database changes")
	}
}

func TestPostgresNonTransactionalProgressAndRecovery(t *testing.T) {
	db, _, schema := testPostgres(t)
	cfg := Config{Driver: DriverPostgres, Schema: schema, StatementTimeout: 5 * time.Second}
	m := Migration{
		Version: 1, Name: "widgets", TxMode: sqlfile.TxModeNone,
		UpSQL: `CREATE TABLE widgets(id INTEGER);
CREATE INDEX CONCURRENTLY widgets_idx ON widgets(id);
DO $$
BEGIN
	IF NOT EXISTS (
		SELECT 1 FROM gosaz_migrations WHERE version=1 AND status='running'
		AND direction='up' AND applied_statements=2 AND total_statements=4
	) THEN
		RAISE EXCEPTION 'running progress was not visible';
	END IF;
END $$;
INSERT INTO late VALUES (1);`,
		DownSQL: `DROP INDEX CONCURRENTLY widgets_idx; DROP TABLE absent; DROP TABLE widgets;`,
	}
	r := newRunner(t, db, cfg, SliceSource([]Migration{m}))
	ctx := t.Context()
	wantError(t, r.CheckMigrated(ctx), ErrNotMigrated)
	if err := r.Apply(ctx); err == nil || !strings.Contains(err.Error(), "statement 4") {
		t.Fatalf("got %v, want the fourth statement to fail", err)
	}
	assertIncomplete := func(direction string, applied, total int) {
		t.Helper()
		status, err := r.Status(ctx)
		must(t, err)
		if len(status.Applied) != 1 {
			t.Fatalf("want one ledger record, got %+v", status.Applied)
		}
		record := status.Applied[0]
		if !status.Dirty || record.Status != "failed" || record.Direction != direction ||
			record.AppliedStatements != applied || record.TotalStatements != total || record.ErrorMessage == "" {
			t.Fatalf("unexpected failed record: %+v", record)
		}
		_, err = r.Plan(ctx)
		wantError(t, err, ErrDirtyState)
		wantError(t, r.Apply(ctx), ErrDirtyState)
		wantError(t, r.CheckMigrated(ctx), ErrNotMigrated)
	}
	assertIncomplete("up", 3, 4)
	execSQL(t, db, "CREATE TABLE late(id INTEGER); INSERT INTO late VALUES (1)")
	must(t, r.Resolve(ctx, 1, ResolveMarkApplied))
	must(t, r.CheckMigrated(ctx))
	if err := r.Rollback(ctx, 1); err == nil || !strings.Contains(err.Error(), "statement 2") {
		t.Fatalf("got %v, want the second down statement to fail", err)
	}
	assertIncomplete("down", 1, 3)
	execSQL(t, db, "DROP TABLE widgets")
	must(t, r.Resolve(ctx, 1, ResolveDeleteFailed))
	if count(t, db, "SELECT count(*) FROM gosaz_migrations") != 0 {
		t.Fatal("recovered row remains in the ledger")
	}
}

func TestPostgresNonTransactionalGoAndTimeoutReset(t *testing.T) {
	db, _, schema := testPostgres(t)
	db.SetMaxOpenConns(1)
	execSQL(t, db, "SET statement_timeout = '2s'")
	r := newRunner(t, db, Config{Driver: DriverPostgres, Schema: schema, StatementTimeout: 500 * time.Millisecond}, SliceSource([]Migration{{
		Version: 1, Name: "non_tx_sql", TxMode: sqlfile.TxModeNone,
		UpSQL:   "CREATE TABLE widgets(id INTEGER);",
		DownSQL: "DROP TABLE widgets;",
		HasDown: true,
	}}))
	ctx := t.Context()
	must(t, r.Apply(ctx))
	status, err := r.Status(ctx)
	must(t, err)
	if len(status.Applied) != 1 || status.Applied[0].AppliedStatements != 1 || status.Applied[0].Status != "applied" {
		t.Fatalf("unexpected ledger: %+v", status.Applied)
	}
	must(t, r.Rollback(ctx, 1))
	var timeout string
	must(t, db.QueryRowContext(ctx, "SHOW statement_timeout").Scan(&timeout))
	if timeout != "2s" {
		t.Fatalf("statement timeout after migration = %q, want 2s", timeout)
	}
}

func TestPostgresReadOnlyGuard(t *testing.T) {
	rw, dsn, schema := testPostgres(t)
	readOnly := postgresDB(t, withPostgresParam(t, dsn, "default_transaction_read_only", "on"))
	cfg := Config{Driver: DriverPostgres, Schema: schema, Table: "Test_Migration"}
	source := SliceSource([]Migration{{Version: 1, UpSQL: "SELECT 1"}})
	r := newRunner(t, readOnly, cfg, source)
	ctx := t.Context()
	wantError(t, r.Apply(ctx), ErrReadOnlyDatabase)
	wantError(t, r.CheckMigrated(ctx), ErrNotMigrated)
	must(t, newRunner(t, rw, cfg, source).Apply(ctx))
	must(t, r.CheckMigrated(ctx))
}

func TestPostgresLegacyLedgers(t *testing.T) {
	for _, legacy := range []string{"schema_migrations", "forge_identity_migrations"} {
		t.Run(legacy, func(t *testing.T) {
			db, _, schema := testPostgres(t)
			execSQL(t, db, "CREATE TABLE "+legacy+"(version BIGINT, dirty BOOLEAN)")
			cfg := Config{Driver: DriverPostgres, Schema: schema}
			if legacy != "schema_migrations" {
				cfg.Table = legacy
			}
			r := newRunner(t, db, cfg, SliceSource(nil))
			wantError(t, r.Apply(t.Context()), ErrLegacyLedger)
			if count(t, db, "SELECT count(*) FROM pg_tables WHERE schemaname = current_schema()") != 1 {
				t.Fatal("legacy refusal created a table")
			}
		})
	}
}

func TestPostgresCancellationDiscardsSession(t *testing.T) {
	db, _, schema := testPostgres(t)
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var pid int
	r := newRunner(t, db, Config{Driver: DriverPostgres, Schema: schema}, SliceSource([]Migration{
		NewGoBatchMigration(1, "cancel_session", func(ctx context.Context, q BatchHandle) error {
			if err := q.QueryRowContext(ctx, "SELECT pg_backend_pid()").Scan(&pid); err != nil {
				return err
			}
			cancel()
			return ctx.Err()
		}),
	}))
	wantError(t, r.Apply(ctx), context.Canceled)
	var newPID int
	must(t, db.QueryRowContext(t.Context(), "SELECT pg_backend_pid()").Scan(&newPID))
	if pid == 0 || pid == newPID {
		t.Fatalf("migration session %d was reused as %d", pid, newPID)
	}
	wantError(t, r.Apply(t.Context()), ErrDirtyState)
}

func TestPostgresMixedSQLAndGoBatchMigration(t *testing.T) {
	db, _, schema := testPostgres(t)
	src := CompositeSource(
		SliceSource([]Migration{{
			Version: 1, Name: "create_items",
			UpSQL:   "CREATE TABLE items (id BIGINT PRIMARY KEY, status TEXT NOT NULL DEFAULT 'new'); INSERT INTO items (id) VALUES (1), (2);",
			DownSQL: "DROP TABLE items;", HasDown: true,
		}}),
		SliceSource([]Migration{
			NewGoBatchMigration(2, "backfill_items",
				func(ctx context.Context, b BatchHandle) error {
					return b.InTx(ctx, func(tx DBTX) error {
						_, err := tx.ExecContext(ctx, "UPDATE items SET status = 'ready'")
						return err
					})
				},
				WithGoBatchDown(func(ctx context.Context, b BatchHandle) error {
					return b.InTx(ctx, func(tx DBTX) error {
						_, err := tx.ExecContext(ctx, "UPDATE items SET status = 'new'")
						return err
					})
				}),
			),
		}),
	)

	r := newRunner(t, db, Config{Driver: DriverPostgres, Schema: schema}, src)
	ctx := t.Context()
	must(t, r.Apply(ctx))

	var ready int
	must(t, db.QueryRowContext(ctx, "SELECT count(*) FROM items WHERE status = 'ready'").Scan(&ready))
	if ready != 2 {
		t.Fatalf("ready count = %d, want 2", ready)
	}

	must(t, r.Rollback(ctx, 1))
	must(t, db.QueryRowContext(ctx, "SELECT count(*) FROM items WHERE status = 'new'").Scan(&ready))
	if ready != 2 {
		t.Fatalf("new count after rollback = %d, want 2", ready)
	}
}

func TestPostgresBatchAbortedTxRecoveryAndDiscard(t *testing.T) {
	db, _, schema := testPostgres(t)
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	var pid int
	r := newRunner(t, db, Config{Driver: DriverPostgres, Schema: schema}, SliceSource([]Migration{
		NewGoBatchMigration(1, "leftover_aborted_tx", func(ctx context.Context, b BatchHandle) error {
			if err := b.QueryRowContext(ctx, "SELECT pg_backend_pid()").Scan(&pid); err != nil {
				return err
			}
			if _, err := b.ExecContext(ctx, "BEGIN"); err != nil {
				return err
			}
			_, err := b.ExecContext(ctx, "SELECT * FROM nonexistent_table_abc")
			return err
		}),
	}))

	ctx := t.Context()
	if err := r.Apply(ctx); err == nil {
		t.Fatal("expected failure from nonexistent table")
	}

	var newPID int
	must(t, db.QueryRowContext(ctx, "SELECT pg_backend_pid()").Scan(&newPID))
	if pid == 0 || pid == newPID {
		t.Fatalf("batch connection %d was reused as %d", pid, newPID)
	}

	status, err := r.Status(ctx)
	must(t, err)
	if !status.Dirty || len(status.Applied) != 1 || status.Applied[0].Status != "failed" {
		t.Fatalf("expected failed ledger record after aborted tx, got %+v", status.Applied)
	}
}
