package runner

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"hash/fnv"
	"strconv"
	"strings"
	"time"
)

const (
	lockRetryDelay = 50 * time.Millisecond
	cleanupTimeout = 5 * time.Second
)

func joinError(result *error, err error, operation string) {
	if err != nil {
		*result = errors.Join(*result, fmt.Errorf("%s: %w", operation, err))
	}
}

func cleanupContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), cleanupTimeout)
}

func closeConn(conn *sql.Conn) error {
	err := conn.Close()
	if errors.Is(err, sql.ErrConnDone) {
		return nil // The driver or the runner already discarded this session.
	}
	return err
}

func discardConn(conn *sql.Conn) error {
	err := conn.Raw(func(any) error { return driver.ErrBadConn })
	if errors.Is(err, driver.ErrBadConn) || errors.Is(err, sql.ErrConnDone) {
		return nil
	}
	return err
}

func waitForLock(ctx context.Context) error {
	timer := time.NewTimer(lockRetryDelay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func (r *Runner) ledgerFor(ctx context.Context, q DBTX) (ledger, string, error) {
	l := ledger{driver: r.cfg.Driver, table: r.cfg.Table, schema: "main"}
	if l.driver == DriverSQLite {
		return l, "", nil
	}
	l.schema = r.cfg.Schema
	var database string
	var currentSchema sql.NullString
	var maxIdentLen int
	err := q.QueryRowContext(ctx, `SELECT current_database(), current_schema(), current_setting('max_identifier_length')::int`).
		Scan(&database, &currentSchema, &maxIdentLen)
	if err != nil {
		return l, "", fmt.Errorf("locate migration ledger database: %w", err)
	}
	if l.schema == "" {
		if currentSchema.Valid && currentSchema.String != "" {
			l.schema = currentSchema.String
		} else {
			l.schema = "public"
		}
	}
	if len(l.schema) > maxIdentLen {
		return l, "", fmt.Errorf("migration ledger schema %q exceeds PostgreSQL's %d-byte identifier limit", l.schema, maxIdentLen)
	}
	if len(l.table) > maxIdentLen {
		return l, "", fmt.Errorf("migration ledger table %q exceeds PostgreSQL's %d-byte identifier limit", l.table, maxIdentLen)
	}
	if len(r.cfg.LegacyTable) > maxIdentLen {
		return l, "", fmt.Errorf("legacy migration ledger table %q exceeds PostgreSQL's %d-byte identifier limit", r.cfg.LegacyTable, maxIdentLen)
	}
	return l, database, nil
}

type writerSession struct {
	conn           *sql.Conn
	ledger         ledger
	discardOnClose bool
}

func (r *Runner) withWriter(ctx context.Context, fn func(*writerSession) error) (err error) {
	connectCtx, cancel := context.WithTimeout(ctx, r.lockWait())
	conn, err := r.db.Conn(connectCtx)
	cancel()
	if err != nil {
		return fmt.Errorf("pin migration connection: %w", err)
	}
	defer func() { joinError(&err, closeConn(conn), "close migration connection") }()

	if r.cfg.Driver == DriverPostgres {
		if err := checkPostgresWritable(ctx, conn); err != nil {
			return err
		}
	}
	l, database, err := r.ledgerFor(ctx, conn)
	if err != nil {
		return err
	}
	session := &writerSession{conn: conn, ledger: l}
	run := func() error {
		if err := r.adoptLegacyLedger(ctx, session); err != nil {
			return err
		}
		return fn(session)
	}
	if l.driver == DriverSQLite {
		return withSQLiteBusyTimeout(ctx, conn, run)
	}
	return r.withAdvisoryLock(ctx, session, database, run)
}

func (r *Runner) adoptLegacyLedger(ctx context.Context, s *writerSession) error {
	if r.cfg.LegacyTable == "" {
		return nil
	}
	return r.transaction(ctx, s.conn, func(q DBTX) error {
		currentKind, err := s.ledger.tableKind(ctx, q, s.ledger.table)
		if err != nil {
			return err
		}
		legacy := s.ledger
		legacy.table = r.cfg.LegacyTable
		legacyKind, err := legacy.tableKind(ctx, q, legacy.table)
		if err != nil {
			return err
		}
		if currentKind != "" {
			if legacyKind != "" {
				return fmt.Errorf("both %s and %s exist; keep the one in use and drop the other", s.ledger.table, legacy.table)
			}
			return nil
		}
		if legacyKind == "" {
			return nil
		}
		if _, err := q.ExecContext(ctx, "ALTER TABLE "+legacy.qualified()+" RENAME TO "+quoteIdent(s.ledger.table)); err != nil {
			return fmt.Errorf("adopt legacy migration ledger %q: %w", legacy.table, err)
		}
		metaKind, err := legacy.tableKind(ctx, q, legacy.metaTable())
		if err != nil {
			return err
		}
		if metaKind != "" {
			if _, err := q.ExecContext(ctx, "ALTER TABLE "+legacy.qualifiedMeta()+" RENAME TO "+quoteIdent(s.ledger.metaTable())); err != nil {
				return fmt.Errorf("adopt legacy migration ledger metadata %q: %w", legacy.metaTable(), err)
			}
		}
		return nil
	})
}

func checkPostgresWritable(ctx context.Context, conn *sql.Conn) error {
	var recovery bool
	if err := conn.QueryRowContext(ctx, `SELECT pg_catalog.pg_is_in_recovery()`).Scan(&recovery); err != nil {
		return fmt.Errorf("check PostgreSQL recovery: %w", err)
	}
	var readOnly string
	if err := conn.QueryRowContext(ctx, `SHOW transaction_read_only`).Scan(&readOnly); err != nil {
		return fmt.Errorf("check PostgreSQL read-only setting: %w", err)
	}
	if recovery || readOnly == "on" {
		return ErrReadOnlyDatabase
	}
	return nil
}

func (r *Runner) withAdvisoryLock(ctx context.Context, s *writerSession, database string, fn func() error) (err error) {
	hash := fnv.New64a()
	lockTable := s.ledger.table
	if r.cfg.LegacyTable != "" {
		// Lock the legacy name so old and new binaries exclude each other during adoption.
		lockTable = r.cfg.LegacyTable
	}
	// hash.Hash.Write is documented to never return an error.
	_, _ = hash.Write([]byte(database + ":" + s.ledger.schema + ":" + lockTable))
	key := int64(hash.Sum64())
	if err := r.acquireAdvisoryLock(ctx, s.conn, key); err != nil {
		// Acquisition may have reached the server before the client saw an error.
		joinError(&err, discardConn(s.conn), "discard PostgreSQL migration connection")
		return err
	}
	defer func() {
		cleanup, cancel := cleanupContext(ctx)
		defer cancel()
		var unlocked bool
		unlockErr := s.conn.QueryRowContext(cleanup, `SELECT pg_catalog.pg_advisory_unlock($1)`, key).Scan(&unlocked)
		if errors.Is(unlockErr, sql.ErrConnDone) {
			return // Connection already discarded.
		}
		if unlockErr == nil && !unlocked {
			unlockErr = errors.New("migration advisory lock was not held by this session")
		}
		joinError(&err, unlockErr, "release PostgreSQL migration lock")
		if unlockErr != nil || ctx.Err() != nil || s.discardOnClose {
			joinError(&err, discardConn(s.conn), "discard PostgreSQL migration connection")
		}
	}()
	return fn()
}

func (r *Runner) lockWait() time.Duration {
	if r.cfg.LockWait == 0 {
		return 15 * time.Minute
	}
	return r.cfg.LockWait
}

func (r *Runner) acquireAdvisoryLock(ctx context.Context, conn *sql.Conn, key int64) error {
	ctx, cancel := context.WithTimeout(ctx, r.lockWait())
	defer cancel()
	for {
		var locked bool
		if err := conn.QueryRowContext(ctx, `SELECT pg_catalog.pg_try_advisory_lock($1)`, key).Scan(&locked); err != nil {
			return fmt.Errorf("acquire PostgreSQL migration lock: %w", errors.Join(err, ctx.Err()))
		}
		if locked {
			return nil
		}
		if err := waitForLock(ctx); err != nil {
			return fmt.Errorf("acquire PostgreSQL migration lock: %w", err)
		}
	}
}

func withSQLiteBusyTimeout(ctx context.Context, conn *sql.Conn, fn func() error) (err error) {
	var previous int
	if err := conn.QueryRowContext(ctx, `PRAGMA busy_timeout`).Scan(&previous); err != nil {
		return fmt.Errorf("read SQLite busy timeout: %w", err)
	}
	defer func() {
		cleanup, cancel := cleanupContext(ctx)
		defer cancel()
		_, resetErr := conn.ExecContext(cleanup, `PRAGMA busy_timeout = `+strconv.Itoa(previous))
		if errors.Is(resetErr, sql.ErrConnDone) {
			return // This connection has already been discarded.
		}
		joinError(&err, resetErr, "restore SQLite busy timeout")
		if resetErr != nil {
			joinError(&err, discardConn(conn), "discard SQLite migration connection")
		}
	}()
	// Keep SQLite's busy handler short so acquisition can honor ctx.
	if _, err := conn.ExecContext(ctx, `PRAGMA busy_timeout = 10`); err != nil {
		return fmt.Errorf("set SQLite busy timeout: %w", err)
	}
	return fn()
}

func (r *Runner) execSQLiteBoundary(ctx context.Context, conn *sql.Conn, command string) error {
	ctx, cancel := context.WithTimeout(ctx, r.lockWait())
	defer cancel()
	for {
		_, err := conn.ExecContext(ctx, command)
		if err == nil {
			return nil
		}
		msg := strings.ToLower(err.Error())
		if !strings.Contains(msg, "database is locked") &&
			!strings.Contains(msg, "database table is locked") &&
			!strings.Contains(msg, "sqlite_busy") {
			return fmt.Errorf("SQLite %s: %w", command, err)
		}
		if waitErr := waitForLock(ctx); waitErr != nil {
			return fmt.Errorf("SQLite %s: %w", command, errors.Join(err, waitErr))
		}
	}
}

func (r *Runner) transaction(ctx context.Context, conn *sql.Conn, fn func(DBTX) error) (err error) {
	if r.cfg.Driver == DriverSQLite {
		return r.sqliteTransaction(ctx, conn, fn)
	}
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin PostgreSQL migration transaction: %w", err)
	}
	defer func() {
		if rollbackErr := tx.Rollback(); rollbackErr != nil && !errors.Is(rollbackErr, sql.ErrTxDone) {
			joinError(&err, rollbackErr, "roll back PostgreSQL migration transaction")
			joinError(&err, discardConn(conn), "discard PostgreSQL migration connection")
		}
	}()
	for _, setting := range r.postgresTimeouts() {
		if _, err := tx.ExecContext(ctx, "SET LOCAL "+setting.name+" = '"+setting.value+"'"); err != nil {
			return fmt.Errorf("set local PostgreSQL %s: %w", setting.name, err)
		}
	}
	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit PostgreSQL migration transaction: %w", err)
	}
	return nil
}

func (r *Runner) sqliteTransaction(ctx context.Context, conn *sql.Conn, fn func(DBTX) error) (err error) {
	if err := r.execSQLiteBoundary(ctx, conn, "BEGIN IMMEDIATE"); err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			joinError(&err, discardConn(conn), "discard SQLite migration connection after canceled begin")
		}
		return err
	}
	committed := false
	defer func() {
		if committed {
			return
		}
		cleanup, cancel := cleanupContext(ctx)
		defer cancel()
		_, rollbackErr := conn.ExecContext(cleanup, "ROLLBACK")
		joinError(&err, rollbackErr, "roll back SQLite migration transaction")
		if rollbackErr != nil {
			joinError(&err, discardConn(conn), "discard SQLite migration connection")
		}
	}()
	if err := fn(conn); err != nil {
		return err
	}
	if err := r.execSQLiteBoundary(ctx, conn, "COMMIT"); err != nil {
		return err
	}
	committed = true
	return nil
}

type timeoutSetting struct {
	name  string
	value string
}

func (r *Runner) postgresTimeouts() []timeoutSetting {
	var settings []timeoutSetting
	for _, timeout := range []struct {
		name     string
		duration time.Duration
	}{
		{"lock_timeout", r.cfg.DDLLockTimeout},
		{"statement_timeout", r.cfg.StatementTimeout},
	} {
		if timeout.duration > 0 {
			ms := timeout.duration.Milliseconds()
			if timeout.duration%time.Millisecond != 0 {
				ms++
			}
			settings = append(settings, timeoutSetting{timeout.name, strconv.FormatInt(ms, 10) + "ms"})
		}
	}
	return settings
}

func (r *Runner) withPostgresTimeouts(ctx context.Context, conn *sql.Conn, fn func() error) (err error) {
	var previous []timeoutSetting
	defer func() {
		cleanup, cancel := cleanupContext(ctx)
		defer cancel()
		var restoreErr error
		for _, setting := range previous {
			_, resetErr := conn.ExecContext(cleanup, `SELECT pg_catalog.set_config($1, $2, false)`, setting.name, setting.value)
			joinError(&restoreErr, resetErr, "restore PostgreSQL "+setting.name)
		}
		if restoreErr != nil {
			err = errors.Join(err, restoreErr)
			joinError(&err, discardConn(conn), "discard PostgreSQL migration connection")
		}
	}()
	for _, setting := range r.postgresTimeouts() {
		var old string
		if err := conn.QueryRowContext(ctx, `SELECT pg_catalog.current_setting($1)`, setting.name).Scan(&old); err != nil {
			return fmt.Errorf("read PostgreSQL %s: %w", setting.name, err)
		}
		previous = append(previous, timeoutSetting{setting.name, old})
		if _, err := conn.ExecContext(ctx, `SELECT pg_catalog.set_config($1, $2, false)`, setting.name, setting.value); err != nil {
			return fmt.Errorf("set PostgreSQL %s: %w", setting.name, err)
		}
	}
	return fn()
}
