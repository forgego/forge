package runner

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

const (
	statusRunning       = "running"
	statusApplied       = "applied"
	statusFailed        = "failed"
	directionUp         = "up"
	directionDown       = "down"
	currentFormatVer    = 1
	requiredColumnCount = 11
	requiredColumns     = `('version', 'applied_seq', 'name', 'direction', 'status', 'up_sha256',
		'applied_statements', 'total_statements', 'error_message', 'execution_ms', 'applied_at')`
)

var legacyTables = [...]string{"schema_migrations", "forge_migration_checksums"}

type ledger struct {
	driver string
	schema string
	table  string
}

func (l ledger) qualified() string     { return quoteIdent(l.schema) + "." + quoteIdent(l.table) }
func (l ledger) metaTable() string     { return l.table + "_meta" }
func (l ledger) qualifiedMeta() string { return quoteIdent(l.schema) + "." + quoteIdent(l.metaTable()) }

func quoteIdent(s string) string { return `"` + strings.ReplaceAll(s, `"`, `""`) + `"` }

func (l ledger) bind(index int) string {
	if l.driver == DriverPostgres {
		return "$" + strconv.Itoa(index)
	}
	return "?"
}

func (l ledger) binds(n int) string {
	binds := make([]string, n)
	for i := range binds {
		binds[i] = l.bind(i + 1)
	}
	return strings.Join(binds, ", ")
}

func (l ledger) tableKind(ctx context.Context, q DBTX, name string) (string, error) {
	var kind string
	var err error
	if l.driver == DriverPostgres {
		err = q.QueryRowContext(ctx, `
SELECT CASE WHEN c.relkind IN ('r', 'p') THEN 'table' ELSE c.relkind::text END
FROM pg_catalog.pg_class c JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
WHERE n.nspname = $1 AND c.relname = $2`, l.schema, name).Scan(&kind)
	} else {
		err = q.QueryRowContext(ctx, `
SELECT type FROM main.sqlite_master WHERE name = ? COLLATE NOCASE AND type <> 'trigger'`, name).Scan(&kind)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("inspect migration table %q: %w", name, err)
	}
	return kind, nil
}

func (l ledger) hasColumns(ctx context.Context, q DBTX, table string, names ...string) (bool, error) {
	quoted := make([]string, len(names))
	for i, n := range names {
		quoted[i] = "'" + strings.ReplaceAll(n, "'", "''") + "'"
	}
	inClause := "(" + strings.Join(quoted, ", ") + ")"
	var count int
	var err error
	if l.driver == DriverPostgres {
		err = q.QueryRowContext(ctx, `
SELECT count(*) FROM pg_catalog.pg_attribute a
JOIN pg_catalog.pg_class c ON c.oid = a.attrelid
JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
WHERE n.nspname = $1 AND c.relname = $2 AND NOT a.attisdropped
AND a.attname IN `+inClause, l.schema, table).Scan(&count)
	} else {
		err = q.QueryRowContext(ctx, `
SELECT count(*) FROM pragma_table_info(?, 'main')
WHERE name COLLATE NOCASE IN `+inClause, table).Scan(&count)
	}
	if err != nil {
		return false, err
	}
	return count == len(names), nil
}

func (l ledger) inspect(ctx context.Context, q DBTX) (bool, error) {
	kind, err := l.tableKind(ctx, q, l.table)
	if err != nil {
		return false, err
	}
	if kind == "" {
		// Only treat schema_migrations as legacy if Forge's ledger doesn't exist yet
		// AND schema_migrations has golang-migrate's (version, dirty) columns.
		smKind, err := l.tableKind(ctx, q, "schema_migrations")
		if err != nil {
			return false, err
		}
		if smKind != "" {
			isGoMigrate, err := l.hasColumns(ctx, q, "schema_migrations", "version", "dirty")
			if err != nil {
				return false, fmt.Errorf("inspect schema_migrations columns: %w", err)
			}
			if isGoMigrate {
				return false, l.legacyError("schema_migrations")
			}
		}
		csKind, err := l.tableKind(ctx, q, "forge_migration_checksums")
		if err != nil {
			return false, err
		}
		if csKind != "" {
			return false, l.legacyError("forge_migration_checksums")
		}
		return false, nil
	}
	if kind != "table" {
		return false, l.legacyError(l.table)
	}
	metaKind, err := l.tableKind(ctx, q, l.metaTable())
	if err != nil {
		return false, err
	}
	if metaKind == "table" {
		var raw string
		err := q.QueryRowContext(ctx, `SELECT value FROM `+l.qualifiedMeta()+` WHERE key = 'format_version'`).Scan(&raw)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return false, fmt.Errorf("read migration ledger format_version: %w", err)
		}
		if raw != "" {
			v, parseErr := strconv.Atoi(raw)
			if parseErr != nil {
				return false, fmt.Errorf("invalid migration ledger format_version %q: %w", raw, parseErr)
			}
			if v > currentFormatVer {
				return false, fmt.Errorf("ledger format version %d is newer than this binary supports (%d)", v, currentFormatVer)
			}
		}
	}
	var columns int
	if l.driver == DriverPostgres {
		err = q.QueryRowContext(ctx, `
SELECT count(*) FROM pg_catalog.pg_attribute a
JOIN pg_catalog.pg_class c ON c.oid = a.attrelid
JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
WHERE n.nspname = $1 AND c.relname = $2 AND NOT a.attisdropped
AND a.attname IN `+requiredColumns, l.schema, l.table).Scan(&columns)
	} else {
		err = q.QueryRowContext(ctx, `
SELECT count(*) FROM pragma_table_info(?, 'main')
WHERE name COLLATE NOCASE IN `+requiredColumns, l.table).Scan(&columns)
	}
	if err != nil {
		return false, fmt.Errorf("inspect migration ledger columns: %w", err)
	}
	if columns != requiredColumnCount {
		return false, l.legacyError(l.table)
	}
	return true, nil
}

func (l ledger) legacyError(table string) error {
	return fmt.Errorf("%w: %s.%s is incompatible. Back up required data, recreate the database or schema, and reapply the single-file migrations",
		ErrLegacyLedger, quoteIdent(l.schema), quoteIdent(table))
}

func (l ledger) create(ctx context.Context, q DBTX) error {
	for _, legacy := range legacyTables {
		if l.table == legacy || (l.driver == DriverSQLite && strings.EqualFold(l.table, legacy)) {
			return fmt.Errorf("migration ledger table %q is reserved for legacy migrations", l.table)
		}
	}
	version, integer, checksum, timestamp := "BIGINT", "BIGINT", "CHAR(64)", "TIMESTAMPTZ"
	if l.driver == DriverSQLite {
		version, integer, checksum, timestamp = "INTEGER", "INTEGER", "TEXT", "TIMESTAMP"
	}
	_, err := q.ExecContext(ctx, fmt.Sprintf(`
CREATE TABLE IF NOT EXISTS %s (
	version %s PRIMARY KEY,
	applied_seq %s NOT NULL UNIQUE,
	name TEXT NOT NULL,
	direction TEXT NOT NULL DEFAULT 'up',
	status TEXT NOT NULL,
	up_sha256 %s NOT NULL,
	applied_statements INTEGER NOT NULL DEFAULT 0,
	total_statements INTEGER NOT NULL DEFAULT 0,
	error_message TEXT,
	execution_ms %s NOT NULL DEFAULT 0,
	applied_at %s NOT NULL DEFAULT CURRENT_TIMESTAMP
)`, l.qualified(), version, integer, checksum, integer, timestamp))
	if err != nil {
		return fmt.Errorf("create migration ledger: %w", err)
	}
	return l.ensureMeta(ctx, q)
}

func (l ledger) ensureMeta(ctx context.Context, q DBTX) error {
	if _, err := q.ExecContext(ctx, fmt.Sprintf(`
CREATE TABLE IF NOT EXISTS %s (
	key TEXT PRIMARY KEY,
	value TEXT NOT NULL
)`, l.qualifiedMeta())); err != nil {
		return fmt.Errorf("create migration ledger metadata: %w", err)
	}
	_, err := q.ExecContext(ctx, fmt.Sprintf(`
INSERT INTO %s (key, value) VALUES ('format_version', '%d')
ON CONFLICT (key) DO NOTHING`, l.qualifiedMeta(), currentFormatVer))
	if err != nil {
		return fmt.Errorf("seed migration ledger metadata: %w", err)
	}
	return nil
}

func (l ledger) records(ctx context.Context, q DBTX) (_ []AppliedRecord, err error) {
	rows, err := q.QueryContext(ctx, `
SELECT version, applied_seq, name, direction, status, up_sha256, applied_statements,
	total_statements, COALESCE(error_message, ''), execution_ms, applied_at
FROM `+l.qualified()+` ORDER BY applied_seq DESC, version DESC`)
	if err != nil {
		return nil, fmt.Errorf("read migration ledger: %w", err)
	}
	defer func() { joinError(&err, rows.Close(), "close migration ledger rows") }()
	var records []AppliedRecord
	for rows.Next() {
		var record AppliedRecord
		if err := rows.Scan(&record.Version, &record.AppliedSeq, &record.Name, &record.Direction,
			&record.Status, &record.UpChecksum, &record.AppliedStatements, &record.TotalStatements,
			&record.ErrorMessage, &record.ExecutionMS, &record.AppliedAt); err != nil {
			return nil, fmt.Errorf("scan migration ledger: %w", err)
		}
		records = append(records, record)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read migration ledger rows: %w", err)
	}
	return records, nil
}

func (l ledger) insert(ctx context.Context, q DBTX, m Migration, seq int64, status string, applied, total int, elapsed int64) error {
	return execLedger(ctx, q, `INSERT INTO `+l.qualified()+`
		(version, applied_seq, name, status, up_sha256, applied_statements, total_statements, execution_ms)
		VALUES (`+l.binds(8)+`)`, m.Version, seq, m.Name, status, m.UpChecksum, applied, total, elapsed)
}

func (l ledger) startDown(ctx context.Context, q DBTX, version uint64, total int) error {
	return execLedger(ctx, q, `UPDATE `+l.qualified()+`
		SET direction = 'down', status = 'running', applied_statements = 0, total_statements = `+l.bind(1)+`,
		error_message = NULL, execution_ms = 0 WHERE version = `+l.bind(2), total, version)
}

func (l ledger) progress(ctx context.Context, q DBTX, version uint64, applied int) error {
	return execLedger(ctx, q, `UPDATE `+l.qualified()+` SET applied_statements = `+l.bind(1)+`
		WHERE version = `+l.bind(2)+` AND status = 'running'`, applied, version)
}

func (l ledger) fail(ctx context.Context, q DBTX, version uint64, failure error, elapsed int64) error {
	message := strings.ReplaceAll(strings.ToValidUTF8(failure.Error(), "�"), "\x00", "�")
	return execLedger(ctx, q, `UPDATE `+l.qualified()+` SET status = 'failed', error_message = `+l.bind(1)+`,
		execution_ms = `+l.bind(2)+` WHERE version = `+l.bind(3)+` AND status = 'running'`, message, elapsed, version)
}

func (l ledger) finishUp(ctx context.Context, q DBTX, version uint64, elapsed int64) error {
	return execLedger(ctx, q, `UPDATE `+l.qualified()+`
		SET status = 'applied', execution_ms = `+l.bind(1)+`, applied_at = CURRENT_TIMESTAMP
		WHERE version = `+l.bind(2)+` AND status = 'running'`, elapsed, version)
}

func (l ledger) delete(ctx context.Context, q DBTX, version uint64, condition string) error {
	return execLedger(ctx, q, `DELETE FROM `+l.qualified()+` WHERE version = `+l.bind(1)+condition, version)
}

func (l ledger) resolve(ctx context.Context, q DBTX, version uint64, action ResolveAction) error {
	const dirty = ` AND status IN ('running', 'failed')`
	if action == ResolveDeleteFailed {
		return l.delete(ctx, q, version, dirty)
	}
	return execLedger(ctx, q, `UPDATE `+l.qualified()+`
		SET applied_statements = CASE WHEN direction = 'up' THEN total_statements ELSE 0 END,
		total_statements = CASE WHEN direction = 'up' THEN total_statements ELSE 0 END,
		direction = 'up', status = 'applied', error_message = NULL, applied_at = CURRENT_TIMESTAMP
		WHERE version = `+l.bind(1)+dirty, version)
}

func execLedger(ctx context.Context, q DBTX, query string, args ...any) error {
	res, err := q.ExecContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("write migration ledger: %w", err)
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("check migration ledger write: %w", err)
	}
	if rows != 1 {
		return fmt.Errorf("migration ledger write affected %d rows, expected 1", rows)
	}
	return nil
}
