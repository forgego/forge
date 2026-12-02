// Package runner executes single-file SQL and Go migrations against a native ledger.
package runner

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/forgego/forge/db/migrate/sqlfile"
)

const (
	DriverPostgres = "postgres"
	DriverSQLite   = "sqlite3"
)

var (
	ErrChecksumMismatch   = errors.New("migration up checksum mismatch")
	ErrMigrationMissing   = errors.New("migration missing from source")
	ErrOutOfOrder         = errors.New("out-of-order migration")
	ErrDestructiveBlocked = errors.New("destructive migration blocked")
	ErrLegacyLedger       = errors.New("legacy migration ledger")
	ErrReadOnlyDatabase   = errors.New("database is read-only")
	ErrDirtyState         = errors.New("migration ledger requires explicit recovery")
	ErrForwardOnly        = errors.New("migration is forward-only")
	ErrNotMigrated        = errors.New("database is not migrated")
)

// DBTX is the active transaction or pinned connection supplied to a Go migration.
type DBTX interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// Migration describes the up and down operations for one version. A Go
// callback takes precedence over SQL in its direction and must leave
// transaction control to the runner. Set UpChecksum to identify Go revisions.
type Migration struct {
	Version    uint64
	Name       string
	UpSQL      string
	DownSQL    string
	HasDown    bool
	TxMode     sqlfile.TxMode
	UpChecksum string
	UpFunc     func(context.Context, DBTX) error
	DownFunc   func(context.Context, DBTX) error
}

// Source loads one catalog snapshot per runner operation.
type Source interface {
	Load() ([]Migration, error)
}

type loadFunc func() ([]Migration, error)

func (f loadFunc) Load() ([]Migration, error) { return f() }

// FSSource reads single-file SQL migrations from dir in fsys.
func FSSource(fsys fs.FS, dir string) Source {
	return loadFunc(func() ([]Migration, error) {
		files, err := sqlfile.ParseCatalog(fsys, dir)
		if err != nil {
			return nil, err
		}
		migrations := make([]Migration, len(files))
		for i, file := range files {
			migrations[i] = Migration{
				Version: file.Version, Name: file.Name, UpSQL: file.UpSQL,
				DownSQL: file.DownSQL, HasDown: file.HasDown,
				TxMode: file.TxMode, UpChecksum: file.UpChecksum,
			}
		}
		return migrations, nil
	})
}

// DirSource reads single-file SQL migrations from a local directory.
func DirSource(path string) Source { return FSSource(os.DirFS(path), ".") }

// SliceSource snapshots a slice of migrations.
func SliceSource(migrations []Migration) Source {
	snapshot := slices.Clone(migrations)
	return loadFunc(func() ([]Migration, error) { return slices.Clone(snapshot), nil })
}

// Config controls the ledger, database lock, and migration policy.
type Config struct {
	Table              string // Defaults to forge_migrations.
	Schema             string // PostgreSQL schema for ledger and lock key (defaults to public).
	Driver             string
	LockWait           time.Duration // Advisory lock / SQLite busy wait timeout (defaults to 15m).
	DDLLockTimeout     time.Duration // PostgreSQL SET LOCAL lock_timeout per migration (0 keeps session default).
	StatementTimeout   time.Duration // PostgreSQL only. Zero keeps the connection setting.
	AllowOutOfOrder    bool
	AllowDestructive   bool
	DestructiveChecker func(upSQL string) ([]string, error) // Defaults to sqlfile.DestructiveOperations.
}

// AppliedRecord is a ledger row, including progress for an incomplete migration.
type AppliedRecord struct {
	Version           uint64
	AppliedSeq        int64
	Name              string
	Direction         string
	Status            string
	UpChecksum        string
	AppliedStatements int
	TotalStatements   int
	ErrorMessage      string
	ExecutionMS       int64
	AppliedAt         time.Time
}

// StatusResult describes the current ledger and source without enforcing policy.
type StatusResult struct {
	LedgerExists      bool
	Applied           []AppliedRecord // All ledger rows, newest application first.
	Pending           []Migration     // Source versions absent from the ledger, in version order.
	MaxAppliedVersion uint64
	Dirty             bool
}

// PlanResult includes policy diagnostics for pending migrations.
type PlanResult struct {
	StatusResult
	OutOfOrder  []uint64
	Destructive map[uint64][]string
}

// ResolveAction describes the state an operator has verified after repairing a migration.
type ResolveAction string

const (
	ResolveMarkApplied  ResolveAction = "mark-applied"  // The up operation is complete.
	ResolveDeleteFailed ResolveAction = "delete-failed" // The up operation is absent or the down operation is complete.
)

var tableIdentifier = regexp.MustCompile(`^[A-Za-z0-9_]+$`)

// New creates a runner over a caller-owned database pool.
func New(db *sql.DB, cfg Config, source Source) (*Runner, error) {
	if db == nil || source == nil {
		return nil, errors.New("migration runner requires a database and source")
	}
	switch cfg.Driver {
	case "postgresql", DriverPostgres:
		cfg.Driver = DriverPostgres
	case "sqlite", DriverSQLite:
		cfg.Driver = DriverSQLite
	default:
		return nil, fmt.Errorf("unsupported migration driver %q", cfg.Driver)
	}
	if cfg.Table == "" {
		cfg.Table = "forge_migrations"
	}
	if !tableIdentifier.MatchString(cfg.Table) {
		return nil, fmt.Errorf("invalid migration ledger table %q: expected an ASCII identifier", cfg.Table)
	}
	if cfg.Driver == DriverPostgres {
		if cfg.Schema == "" {
			cfg.Schema = "public"
		}
		if !tableIdentifier.MatchString(cfg.Schema) {
			return nil, fmt.Errorf("invalid migration ledger schema %q: expected an ASCII identifier", cfg.Schema)
		}
	}
	if cfg.LockWait < 0 || cfg.DDLLockTimeout < 0 || cfg.StatementTimeout < 0 {
		return nil, errors.New("migration timeouts cannot be negative")
	}
	if cfg.DestructiveChecker == nil {
		cfg.DestructiveChecker = sqlfile.DestructiveOperations
	}
	return &Runner{db: db, cfg: cfg, source: source}, nil
}

func loadCatalog(source Source) ([]Migration, error) {
	migrations, err := source.Load()
	if err != nil {
		return nil, fmt.Errorf("load migration source: %w", err)
	}
	migrations = slices.Clone(migrations)
	slices.SortFunc(migrations, func(a, b Migration) int {
		return cmp.Compare(a.Version, b.Version)
	})
	for i := range migrations {
		m := &migrations[i]
		if m.Version == 0 || m.Version > math.MaxInt64 {
			return nil, fmt.Errorf("migration version %d is outside the ledger's positive BIGINT range", m.Version)
		}
		if i > 0 && migrations[i-1].Version == m.Version {
			return nil, fmt.Errorf("duplicate migration version %d", m.Version)
		}
		if m.TxMode == "" {
			m.TxMode = sqlfile.TxModeFile
		}
		if m.TxMode != sqlfile.TxModeFile && m.TxMode != sqlfile.TxModeNone {
			return nil, fmt.Errorf("migration %d has invalid transaction mode %q", m.Version, m.TxMode)
		}
		if m.UpChecksum == "" {
			m.UpChecksum = sqlfile.UpChecksum(m.TxMode, m.UpSQL)
		}
		if digest, err := hex.DecodeString(m.UpChecksum); err != nil || len(digest) != 32 {
			return nil, fmt.Errorf("migration %d has an invalid SHA-256 up checksum", m.Version)
		}
		m.UpChecksum = strings.ToLower(m.UpChecksum)
	}
	return migrations, nil
}
