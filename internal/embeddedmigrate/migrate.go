package embeddedmigrate

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"time"

	"github.com/forgego/forge/db"
	"github.com/forgego/forge/db/migrate/runner"
)

// ErrNotMigrated is the default sentinel error returned by CheckMigrated when
// Set.ErrNotMigrated is nil.
var ErrNotMigrated = errors.New("tables are not migrated")

// Set describes an embedded set of per-driver SQL migrations.
// FS must contain "postgres" and "sqlite3" subdirectories.
type Set struct {
	// Name identifies this migration set in error prefixes (e.g. "stores", "identity").
	Name string
	// FS contains "postgres/" and "sqlite3/" migration subdirectories.
	FS fs.FS
	// Table is the database table recording applied versions for this set.
	Table string
	// LegacyTable is an older ledger name adopted when Table does not exist.
	LegacyTable string
	// Description is an optional human-readable label for Migrate error messages
	// (defaults to Name).
	Description string
	// ErrNotMigrated is an optional sentinel error wrapped by CheckMigrated
	// (defaults to embeddedmigrate.ErrNotMigrated).
	ErrNotMigrated error
	// MigrateCommand is an optional CLI command hint included in CheckMigrated
	// errors (e.g. "saz migrate up").
	MigrateCommand string
}

// DriverDir maps a Gosaz database driver name to its migration subdirectory
// ("postgres" or "sqlite3").
func DriverDir(name, driver string) (string, error) {
	switch driver {
	case "postgres", "postgresql":
		return "postgres", nil
	case "sqlite", "sqlite3":
		return "sqlite3", nil
	default:
		return "", fmt.Errorf("%s: unsupported database driver %q", name, driver)
	}
}

func sourceFor(driver string, set Set) (runner.Source, error) {
	dir, err := DriverDir(set.Name, driver)
	if err != nil {
		return nil, err
	}
	if set.FS == nil {
		return nil, fmt.Errorf("%s: migration filesystem is nil", set.Name)
	}
	return runner.FSSource(set.FS, dir), nil
}

// Options configures runner timeouts and schema pinning for embedded streams.
type Options struct {
	Schema           string
	LockWait         time.Duration
	DDLLockTimeout   time.Duration
	StatementTimeout time.Duration
}

func newRunner(database *db.DB, set Set, opts Options) (*runner.Runner, error) {
	if database == nil || database.DB == nil {
		return nil, fmt.Errorf("%s: database is nil", set.Name)
	}
	if set.Table == "" {
		return nil, fmt.Errorf("%s: migration table name is empty", set.Name)
	}
	source, err := sourceFor(database.Driver, set)
	if err != nil {
		return nil, err
	}
	native, err := runner.New(database.DB, runner.Config{
		Driver:           database.Driver,
		Table:            set.Table,
		LegacyTable:      set.LegacyTable,
		Schema:           opts.Schema,
		LockWait:         opts.LockWait,
		DDLLockTimeout:   opts.DDLLockTimeout,
		StatementTimeout: opts.StatementTimeout,
	}, source)
	if err != nil {
		return nil, fmt.Errorf("%s: prepare migrations: %w", set.Name, err)
	}
	return native, nil
}

// LatestVersion is the newest migration version in set for driver.
func LatestVersion(driver string, set Set) (uint64, error) {
	source, err := sourceFor(driver, set)
	if err != nil {
		return 0, err
	}
	migrations, err := source.Load()
	if err != nil {
		return 0, fmt.Errorf("%s: read migrations: %w", set.Name, err)
	}
	if len(migrations) == 0 {
		return 0, fmt.Errorf("%s: no migrations for %s", set.Name, driver)
	}
	return migrations[len(migrations)-1].Version, nil
}

// Migrate applies pending migrations from set to database.
func Migrate(ctx context.Context, database *db.DB, set Set) error {
	return MigrateWithOptions(ctx, database, set, Options{})
}

// MigrateWithOptions applies pending migrations from set using the given runner options.
func MigrateWithOptions(ctx context.Context, database *db.DB, set Set, opts Options) error {
	native, err := newRunner(database, set, opts)
	if err != nil {
		return err
	}
	if err := native.Apply(ctx); err != nil {
		description := set.Description
		if description == "" {
			description = set.Name
		}
		return fmt.Errorf("applying %s migrations: %w", description, err)
	}
	return nil
}

// Version reports the highest applied version and whether the ledger is dirty.
func Version(ctx context.Context, database *db.DB, set Set) (uint64, bool, error) {
	native, err := newRunner(database, set, Options{})
	if err != nil {
		return 0, false, err
	}
	status, err := native.Status(ctx)
	if err != nil {
		return 0, false, fmt.Errorf("%s: read migration status: %w", set.Name, err)
	}
	return status.MaxAppliedVersion, status.Dirty, nil
}

// CheckMigrated checks startup readiness without modifying the database.
func CheckMigrated(ctx context.Context, database *db.DB, set Set) error {
	native, err := newRunner(database, set, Options{})
	if err != nil {
		return err
	}
	err = native.CheckMigrated(ctx)
	if !errors.Is(err, runner.ErrNotMigrated) {
		return err
	}
	notMigrated := set.ErrNotMigrated
	if notMigrated == nil {
		notMigrated = ErrNotMigrated
	}
	if set.MigrateCommand != "" {
		return fmt.Errorf("%w (run %s): %w", notMigrated, set.MigrateCommand, err)
	}
	return fmt.Errorf("%w: %w", notMigrated, err)
}

// TableExists reports whether table exists in database without creating it.
func TableExists(ctx context.Context, database *db.DB, table string) (bool, error) {
	if database == nil || database.DB == nil {
		return false, errors.New("embeddedmigrate: database is nil")
	}
	var query string
	switch database.Driver {
	case "postgres", "postgresql":
		query = "SELECT count(*) FROM information_schema.tables WHERE table_name = $1 AND table_schema = current_schema()"
	case "sqlite", "sqlite3":
		query = "SELECT count(*) FROM sqlite_master WHERE type = 'table' AND lower(name) = lower(?)"
	default:
		return false, fmt.Errorf("embeddedmigrate: unsupported database driver %q", database.Driver)
	}
	var count int
	if err := database.QueryRowContext(ctx, query, table).Scan(&count); err != nil {
		return false, err
	}
	return count > 0, nil
}
