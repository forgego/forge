package runner

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gosaz-dev/gosaz/db/migrate/core"
	migrateSQL "github.com/gosaz-dev/gosaz/db/migrate/sql"
	"github.com/gosaz-dev/gosaz/db/migrate/sqlfile"
)

func TestGoMigrationIdentityChecksumAndValidation(t *testing.T) {
	c1 := GoMigrationChecksum(1, "backfill", sqlfile.TxModeFile)
	c2 := GoMigrationChecksum(2, "backfill", sqlfile.TxModeFile)
	c3 := GoMigrationChecksum(1, "backfill", sqlfile.TxModeNone)
	if len(c1) != 64 || c1 == c2 || c1 == c3 {
		t.Fatalf("unexpected checksums: %q %q %q", c1, c2, c3)
	}

	db := sqliteDB(t, filepath.Join(t.TempDir(), "test.db"))
	cases := []struct {
		name string
		migs []Migration
		want string
	}{
		{
			name: "empty checksum on Go callback",
			migs: []Migration{{Version: 1, Name: "a", UpFunc: func(context.Context, DBTX) error { return nil }}},
			want: "UpChecksum",
		},
		{
			name: "UpFunc and UpSQL together",
			migs: []Migration{{
				Version: 1, Name: "a", UpSQL: "SELECT 1;",
				UpChecksum: GoMigrationChecksum(1, "a", sqlfile.TxModeFile),
				UpFunc:     func(context.Context, DBTX) error { return nil },
			}},
			want: "cannot mix",
		},
		{
			name: "UpFunc and UpBatchFunc together",
			migs: []Migration{{
				Version: 1, Name: "a",
				UpChecksum:  GoMigrationChecksum(1, "a", sqlfile.TxModeFile),
				UpFunc:      func(context.Context, DBTX) error { return nil },
				UpBatchFunc: func(context.Context, BatchHandle) error { return nil },
			}},
			want: "cannot set both",
		},
		{
			name: "UpFunc with TxModeNone",
			migs: []Migration{{
				Version: 1, Name: "a", TxMode: sqlfile.TxModeNone,
				UpChecksum: GoMigrationChecksum(1, "a", sqlfile.TxModeNone),
				UpFunc:     func(context.Context, DBTX) error { return nil },
			}},
			want: "TxModeFile",
		},
		{
			name: "UpBatchFunc with TxModeFile",
			migs: []Migration{{
				Version: 1, Name: "a", TxMode: sqlfile.TxModeFile,
				UpChecksum:  GoMigrationChecksum(1, "a", sqlfile.TxModeFile),
				UpBatchFunc: func(context.Context, BatchHandle) error { return nil },
			}},
			want: "TxModeNone",
		},
		{
			name: "duplicate version names",
			migs: []Migration{
				NewGoMigration(1, "dup_a", func(context.Context, DBTX) error { return nil }),
				NewGoMigration(1, "dup_b", func(context.Context, DBTX) error { return nil }),
			},
			want: `"dup_a" and "dup_b"`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := newRunner(t, db, Config{Driver: DriverSQLite}, CompositeSource(SliceSource(tc.migs)))
			err := r.Apply(t.Context())
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Apply() error = %v, want substring %q", err, tc.want)
			}
		})
	}
}

func TestGoMigrationRestrictedDBTXCannotEscapeTx(t *testing.T) {
	db := sqliteDB(t, filepath.Join(t.TempDir(), "test.db"))
	r := newRunner(t, db, Config{Driver: DriverSQLite}, SliceSource([]Migration{
		NewGoMigration(1, "restricted", func(ctx context.Context, tx DBTX) error {
			if _, ok := tx.(*sql.Tx); ok {
				return errors.New("exposed *sql.Tx")
			}
			if _, ok := tx.(*sql.Conn); ok {
				return errors.New("exposed *sql.Conn")
			}
			_, err := tx.ExecContext(ctx, "CREATE TABLE widgets(id INTEGER PRIMARY KEY)")
			return err
		}),
	}))
	must(t, r.Apply(t.Context()))
}

func TestGoMigrationDestructiveGuard(t *testing.T) {
	db := sqliteDB(t, filepath.Join(t.TempDir(), "test.db"))
	src := SliceSource([]Migration{
		NewGoMigration(1, "purge", func(ctx context.Context, tx DBTX) error {
			return nil
		}, WithGoDestructive()),
	})
	blocked := newRunner(t, db, Config{Driver: DriverSQLite}, src)
	wantError(t, blocked.Apply(t.Context()), ErrDestructiveBlocked)

	allowed := newRunner(t, db, Config{Driver: DriverSQLite, AllowDestructive: true}, src)
	must(t, allowed.Apply(t.Context()))
}

func TestSQLiteBatchHandleSavepoints(t *testing.T) {
	db := sqliteDB(t, filepath.Join(t.TempDir(), "test.db"))
	src := CompositeSource(
		SliceSource([]Migration{{
			Version: 1, Name: "init",
			UpSQL:   "CREATE TABLE items(id INTEGER PRIMARY KEY, label TEXT);",
			DownSQL: "DROP TABLE items;", HasDown: true,
		}}),
		SliceSource([]Migration{
			NewGoBatchMigration(2, "seed_batches",
				func(ctx context.Context, b BatchHandle) error {
					if err := b.InTx(ctx, func(tx DBTX) error {
						_, err := tx.ExecContext(ctx, "INSERT INTO items(id, label) VALUES (1, 'ok')")
						return err
					}); err != nil {
						return err
					}
					// Failed batch savepoint must roll back id=2 without losing id=1.
					err := b.InTx(ctx, func(tx DBTX) error {
						if _, err := tx.ExecContext(ctx, "INSERT INTO items(id, label) VALUES (2, 'rolled_back')"); err != nil {
							return err
						}
						return errors.New("abort batch 2")
					})
					if err == nil {
						return errors.New("expected batch error")
					}
					return nil
				},
				WithGoBatchDown(func(ctx context.Context, b BatchHandle) error {
					return b.InTx(ctx, func(tx DBTX) error {
						_, err := tx.ExecContext(ctx, "DELETE FROM items")
						return err
					})
				}),
			),
		}),
	)

	r := newRunner(t, db, Config{Driver: DriverSQLite}, src)
	must(t, r.Apply(t.Context()))

	var count int
	must(t, db.QueryRowContext(t.Context(), "SELECT count(*) FROM items").Scan(&count))
	if count != 1 {
		t.Fatalf("items count = %d, want 1", count)
	}
	must(t, r.Rollback(t.Context(), 1))
	must(t, db.QueryRowContext(t.Context(), "SELECT count(*) FROM items").Scan(&count))
	if count != 0 {
		t.Fatalf("items count after rollback = %d, want 0", count)
	}
}

func TestRunGoSQLBuilderErrors(t *testing.T) {
	for _, driver := range []core.Driver{core.DriverPostgreSQL, core.DriverSQLite} {
		b, err := migrateSQL.NewSQLBuilder(driver)
		if err != nil {
			t.Fatal(err)
		}
		change := &core.RunGo{UpFunc: "doStuff", DownFunc: "undoStuff", CanReverse: true}
		if _, err := b.BuildUpSQL([]core.Change{change}); err == nil {
			t.Fatalf("%s BuildUpSQL(RunGo) succeeded, want error", driver)
		}
		if _, err := b.BuildDownSQL([]core.Change{change}); err == nil {
			t.Fatalf("%s BuildDownSQL(RunGo) succeeded, want error", driver)
		}
	}
}
