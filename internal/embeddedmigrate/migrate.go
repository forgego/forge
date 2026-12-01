package embeddedmigrate

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strconv"
	"strings"

	"github.com/forgego/forge/db"
	"github.com/golang-migrate/migrate/v4"
	migratedb "github.com/golang-migrate/migrate/v4/database"
	"github.com/golang-migrate/migrate/v4/database/postgres"
	"github.com/golang-migrate/migrate/v4/database/sqlite3"
	"github.com/golang-migrate/migrate/v4/source/iofs"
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
	// Description is an optional human-readable label for Migrate error messages
	// (defaults to Name).
	Description string
	// ErrNotMigrated is an optional sentinel error wrapped by CheckMigrated
	// (defaults to embeddedmigrate.ErrNotMigrated).
	ErrNotMigrated error
	// MigrateCommand is an optional CLI command hint included in CheckMigrated
	// errors (e.g. "forge migrate up").
	MigrateCommand string
}

// DriverDir maps a Forge database driver name to its migration subdirectory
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

func migrationsDir(name, driver string) (string, error) {
	return DriverDir(name, driver)
}

func validateTable(name, table string) error {
	if table == "" {
		return fmt.Errorf("%s: migration table name is empty", name)
	}
	for i := 0; i < len(table); i++ {
		c := table[i]
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_') {
			return fmt.Errorf("%s: invalid migration table name %q", name, table)
		}
	}
	return nil
}

// LatestVersion is the newest migration version in set for driver.
func LatestVersion(driver string, set Set) (uint64, error) {
	dir, err := migrationsDir(set.Name, driver)
	if err != nil {
		return 0, err
	}
	if set.FS == nil {
		return 0, fmt.Errorf("%s: migration filesystem is nil", set.Name)
	}
	entries, err := fs.ReadDir(set.FS, dir)
	if err != nil {
		return 0, err
	}
	var latest uint64
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasSuffix(name, ".up.sql") {
			continue
		}
		prefix, _, _ := strings.Cut(name, "_")
		version, err := strconv.ParseUint(prefix, 10, 64)
		if err != nil {
			return 0, fmt.Errorf("%s: bad migration file name %q", set.Name, name)
		}
		latest = max(latest, version)
	}
	if latest == 0 {
		return 0, fmt.Errorf("%s: no migrations for %s", set.Name, driver)
	}
	return latest, nil
}

// Migrate applies pending migrations from set to database. It is safe to run
// repeatedly: already-applied migrations are skipped.
func Migrate(ctx context.Context, database *db.DB, set Set) error {
	return withMigrator(ctx, database, set, func(m *migrate.Migrate) error {
		if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
			desc := set.Description
			if desc == "" {
				desc = set.Name
			}
			return fmt.Errorf("applying %s migrations: %w", desc, err)
		}
		return nil
	})
}

// Version reports the applied migration version for set (0 when none is
// applied) and whether the last migration failed half-way.
func Version(ctx context.Context, database *db.DB, set Set) (version uint64, dirty bool, err error) {
	err = withMigrator(ctx, database, set, func(m *migrate.Migrate) error {
		v, d, verr := m.Version()
		if errors.Is(verr, migrate.ErrNilVersion) {
			return nil
		}
		version, dirty = uint64(v), d
		return verr
	})
	return version, dirty, err
}

// CheckMigrated returns an error wrapping Set.ErrNotMigrated (or
// embeddedmigrate.ErrNotMigrated) unless every migration in set is applied to
// database.
func CheckMigrated(ctx context.Context, database *db.DB, set Set) error {
	if database == nil || database.DB == nil {
		return fmt.Errorf("%s: database is nil", set.Name)
	}
	if err := validateTable(set.Name, set.Table); err != nil {
		return err
	}
	latest, err := LatestVersion(database.Driver, set)
	if err != nil {
		return err
	}
	notMigrated := set.ErrNotMigrated
	if notMigrated == nil {
		notMigrated = ErrNotMigrated
	}
	var version uint64
	var dirty bool
	// set.Table is validated above to contain only ASCII identifier characters.
	// nosemgrep: go.lang.security.audit.database.string-formatted-query.string-formatted-query, go.lang.security.audit.database.string-formatted-query
	query := fmt.Sprintf("SELECT version, dirty FROM %s LIMIT 1", set.Table)
	row := database.QueryRowContext(ctx, query)
	if err := row.Scan(&version, &dirty); err != nil {
		if set.MigrateCommand != "" {
			return fmt.Errorf("%w (run `%s`): %v", notMigrated, set.MigrateCommand, err)
		}
		return fmt.Errorf("%w: %v", notMigrated, err)
	}
	if dirty {
		return fmt.Errorf("%w: version %d is dirty", notMigrated, version)
	}
	if version < latest {
		if set.MigrateCommand != "" {
			return fmt.Errorf("%w: version %d, want %d (run `%s`)", notMigrated, version, latest, set.MigrateCommand)
		}
		return fmt.Errorf("%w: version %d, want %d", notMigrated, version, latest)
	}
	return nil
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
		query = "SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = $1"
	default:
		return false, fmt.Errorf("embeddedmigrate: unsupported database driver %q", database.Driver)
	}
	var count int
	if err := database.QueryRowContext(ctx, query, table).Scan(&count); err != nil {
		return false, err
	}
	return count > 0, nil
}

// withMigrator runs fn with a golang-migrate instance over the embedded
// migrations in set. It never closes database: for PostgreSQL it works on one
// dedicated connection, which it closes itself.
func withMigrator(ctx context.Context, database *db.DB, set Set, fn func(*migrate.Migrate) error) error {
	if database == nil || database.DB == nil {
		return fmt.Errorf("%s: database is nil", set.Name)
	}
	if err := validateTable(set.Name, set.Table); err != nil {
		return err
	}
	if set.FS == nil {
		return fmt.Errorf("%s: migration filesystem is nil", set.Name)
	}
	dir, err := migrationsDir(set.Name, database.Driver)
	if err != nil {
		return err
	}
	source, err := iofs.New(set.FS, dir)
	if err != nil {
		return fmt.Errorf("%s: reading embedded migrations: %w", set.Name, err)
	}
	defer source.Close()

	var driver migratedb.Driver
	var driverName string
	switch database.Driver {
	case "postgres", "postgresql":
		conn, err := database.DB.Conn(ctx)
		if err != nil {
			return fmt.Errorf("%s: opening a migration connection: %w", set.Name, err)
		}
		defer conn.Close()
		driver, err = postgres.WithConnection(ctx, conn, &postgres.Config{MigrationsTable: set.Table})
		if err != nil {
			return fmt.Errorf("%s: preparing migrations: %w", set.Name, err)
		}
		driverName = "postgres"
	default:
		// sqlite3.WithInstance keeps a reference to database but only
		// closes it from Close, which is never called here.
		driver, err = sqlite3.WithInstance(database.DB, &sqlite3.Config{MigrationsTable: set.Table})
		if err != nil {
			return fmt.Errorf("%s: preparing migrations: %w", set.Name, err)
		}
		driverName = "sqlite3"
	}

	m, err := migrate.NewWithInstance("iofs", source, driverName, driver)
	if err != nil {
		return fmt.Errorf("%s: preparing migrations: %w", set.Name, err)
	}
	return fn(m)
}
