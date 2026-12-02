package db

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"

	"github.com/forgego/forge/db/migrate/checksum"
	"github.com/forgego/forge/db/migrate/execute"
	"github.com/forgego/forge/db/migrate/parse"
	"github.com/forgego/forge/db/migrate/runner"
)

// ErrChecksumBaselineBlocked identifies an applied migration with a changed up checksum.
var ErrChecksumBaselineBlocked = fmt.Errorf("checksum baseline verification blocked: %w", runner.ErrChecksumMismatch)

// ErrOutOfOrderMigration identifies an unapplied version below an applied version.
var ErrOutOfOrderMigration = fmt.Errorf("out-of-order migration detected: %w", runner.ErrOutOfOrder)

type MigrationRunner struct {
	native   *runner.Runner
	approved *runner.Runner
}

// NewMigrationRunner prepares a native runner over the caller's connection pool.
func NewMigrationRunner(database *DB, migrationsPath string) (*MigrationRunner, error) {
	if database == nil || database.DB == nil {
		return nil, errors.New("database connection is nil")
	}
	if database.Driver == "" {
		return nil, errors.New("database driver is unknown")
	}
	absPath, err := filepath.Abs(migrationsPath)
	if err != nil {
		return nil, fmt.Errorf("resolve migrations directory: %w", err)
	}
	info, err := os.Stat(absPath)
	if err != nil {
		return nil, fmt.Errorf("inspect migrations directory: %w", err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("migrations path is not a directory: %s", absPath)
	}

	source := runner.DirSource(absPath)
	cfg := runner.Config{Driver: database.Driver, DestructiveChecker: parse.DestructiveOperations}
	native, err := runner.New(database.DB, cfg, source)
	if err != nil {
		return nil, err
	}
	cfg.AllowDestructive = true
	approved, err := runner.New(database.DB, cfg, source)
	if err != nil {
		return nil, err
	}
	return &MigrationRunner{native: native, approved: approved}, nil
}

func (mr *MigrationRunner) applyRunner(ctx context.Context) *runner.Runner {
	if execute.DestructiveOperationsAllowed(ctx) {
		return mr.approved
	}
	return mr.native
}

func migrationError(err error) error {
	switch {
	case errors.Is(err, runner.ErrChecksumMismatch):
		return fmt.Errorf("%w: %w", ErrChecksumBaselineBlocked, err)
	case errors.Is(err, runner.ErrOutOfOrder):
		return fmt.Errorf("%w: %w", ErrOutOfOrderMigration, err)
	default:
		return err
	}
}

// Migrate applies all pending migrations.
func (mr *MigrationRunner) Migrate(ctx context.Context) error {
	return migrationError(mr.applyRunner(ctx).Apply(ctx))
}

// Up applies all pending migrations.
func (mr *MigrationRunner) Up(ctx context.Context) error { return mr.Migrate(ctx) }

// MigrateTo applies pending migrations through version.
func (mr *MigrationRunner) MigrateTo(ctx context.Context, version uint) error {
	status, err := mr.native.Status(ctx)
	if err != nil {
		return err
	}
	target := uint64(version)
	if target < status.MaxAppliedVersion {
		return fmt.Errorf("target version %d is below current version %d; use RollbackTo", version, status.MaxAppliedVersion)
	}
	for _, migration := range status.Pending {
		if migration.Version == target {
			return migrationError(mr.applyRunner(ctx).ApplyTo(ctx, target))
		}
	}
	for _, record := range status.Applied {
		if record.Version == target {
			return migrationError(mr.applyRunner(ctx).ApplyTo(ctx, target))
		}
	}
	return fmt.Errorf("migration target version %d is missing from source", version)
}

// Rollback reverts the most recently applied migration.
func (mr *MigrationRunner) Rollback(ctx context.Context) error { return mr.RollbackSteps(ctx, 1) }

// RollbackSteps reverts migrations in reverse application order.
func (mr *MigrationRunner) RollbackSteps(ctx context.Context, steps int) error {
	return migrationError(mr.native.Rollback(ctx, steps))
}

// RollbackTo reverts applied versions above version.
func (mr *MigrationRunner) RollbackTo(ctx context.Context, version uint) error {
	return migrationError(mr.native.RollbackTo(ctx, uint64(version)))
}

// Version reports the highest applied version and whether the ledger is dirty.
func (mr *MigrationRunner) Version(ctx context.Context) (uint, bool, error) {
	status, err := mr.native.Status(ctx)
	if err != nil {
		return 0, false, err
	}
	return uint(status.MaxAppliedVersion), status.Dirty, nil
}

// Status reports the highest applied version and whether the ledger is dirty.
func (mr *MigrationRunner) Status(ctx context.Context) (*MigrationStatus, error) {
	version, dirty, err := mr.Version(ctx)
	if err != nil {
		return nil, err
	}
	return &MigrationStatus{Version: version, Dirty: dirty}, nil
}

// GetDetailedStatus describes the applied and pending migrations.
func (mr *MigrationRunner) GetDetailedStatus(ctx context.Context) (*DetailedMigrationStatus, error) {
	detailed, err := execute.NewStatusReporter(mr.native).GetDetailedStatus(ctx)
	if err != nil {
		return nil, err
	}
	return &DetailedMigrationStatus{
		Current:    detailed.Current,
		Next:       detailed.Next,
		Applied:    formatMigrations(detailed.Applied),
		Pending:    formatMigrations(detailed.Pending),
		OutOfOrder: formatMigrations(detailed.OutOfOrder),
		Status:     detailed.Status,
		Dirty:      detailed.Status == "DIRTY",
		Error:      detailed.Error,
	}, nil
}

func formatMigrations(migrations []execute.MigrationInfo) []string {
	result := make([]string, len(migrations))
	for i, migration := range migrations {
		result[i] = fmt.Sprintf("[%s] %s", migration.Version, migration.Name)
	}
	return result
}

// MigrationStatus represents the status of migrations.
type MigrationStatus struct {
	Version uint
	Dirty   bool
}

// DetailedMigrationStatus represents detailed migration status.
type DetailedMigrationStatus struct {
	Current    string
	Next       string
	Applied    []string
	Pending    []string
	OutOfOrder []string
	Status     string
	Dirty      bool
	Error      string
}

// Force marks an incomplete version as applied after the operator verifies its changes.
func (mr *MigrationRunner) Force(ctx context.Context, version uint) error {
	if version > math.MaxInt {
		return errors.New("migration version exceeds maximum supported value")
	}
	return mr.native.Resolve(ctx, uint64(version), runner.ResolveMarkApplied)
}

// Close leaves the caller-owned database pool open.
func (mr *MigrationRunner) Close() error { return nil }

// AdoptChecksumBaseline verifies the existing native baseline. The native runner
// records checksums at apply time, so there are no versions to adopt.
func (mr *MigrationRunner) AdoptChecksumBaseline(ctx context.Context) ([]uint, error) {
	_, err := mr.native.Plan(ctx)
	if errors.Is(err, runner.ErrOutOfOrder) || errors.Is(err, runner.ErrDestructiveBlocked) {
		return nil, nil // Applied records were verified before checking pending migrations.
	}
	return nil, migrationError(err)
}

// MigrationFileChecksums computes the hashes for a legacy migration file pair.
//
// Deprecated: use sqlfile.ParseFile for native migration up checksums.
func MigrationFileChecksums(path string, version uint) (string, *string, error) {
	return checksum.MigrationFileChecksums(path, version)
}
