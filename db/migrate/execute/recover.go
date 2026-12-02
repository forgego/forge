package execute

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/forgego/forge/db/migrate/runner"
	"github.com/forgego/forge/db/migrate/sqlfile"
	"github.com/lib/pq"
	"github.com/mattn/go-sqlite3"
)

// BaselineStatus represents the status of an applied migration compared against the baseline.
type BaselineStatus string

const (
	BaselineVerified   BaselineStatus = "verified"
	BaselineMismatched BaselineStatus = "mismatched"
	BaselineMissing    BaselineStatus = "missing"
	BaselineUnverified BaselineStatus = "unverified"

	BaselineStatusVerified   = BaselineVerified
	BaselineStatusMismatched = BaselineMismatched
	BaselineStatusMissing    = BaselineMissing
	BaselineStatusUnverified = BaselineUnverified
)

// BaselineEntry represents the baseline verification result for a single migration version.
type BaselineEntry struct {
	Version uint
	Status  BaselineStatus
	Detail  string
}

// BaselineReport represents the aggregate report of baseline verification.
type BaselineReport struct {
	Entries []BaselineEntry
}

// AllVerified returns true if every applied migration entry is verified.
func (r *BaselineReport) AllVerified() bool {
	if r == nil || len(r.Entries) == 0 {
		return true
	}
	for _, e := range r.Entries {
		if e.Status != BaselineStatusVerified {
			return false
		}
	}
	return true
}

// HasBlocking returns true when any entry is mismatched or missing.
func (r *BaselineReport) HasBlocking() bool {
	if r == nil {
		return false
	}
	for _, e := range r.Entries {
		if e.Status == BaselineStatusMismatched || e.Status == BaselineStatusMissing {
			return true
		}
	}
	return false
}

// Counts returns the count of entries by status.
func (r *BaselineReport) Counts() map[BaselineStatus]int {
	counts := map[BaselineStatus]int{
		BaselineStatusVerified:   0,
		BaselineStatusMismatched: 0,
		BaselineStatusMissing:    0,
		BaselineStatusUnverified: 0,
	}
	if r == nil {
		return counts
	}
	for _, e := range r.Entries {
		counts[e.Status]++
	}
	return counts
}

// Recovery inspects and resolves incomplete native migrations.
type Recovery struct {
	db *sql.DB
}

func NewRecovery(db *sql.DB) *Recovery { return &Recovery{db: db} }

func (r *Recovery) driver() (string, error) {
	if r.db == nil {
		return "", errors.New("database connection is nil")
	}
	switch r.db.Driver().(type) {
	case *pq.Driver:
		return runner.DriverPostgres, nil
	case *sqlite3.SQLiteDriver:
		return runner.DriverSQLite, nil
	default:
		return "", fmt.Errorf("unsupported migration driver %T", r.db.Driver())
	}
}

func (r *Recovery) native(source runner.Source) (*runner.Runner, error) {
	driver, err := r.driver()
	if err != nil {
		return nil, err
	}
	return runner.New(r.db, runner.Config{Driver: driver}, source)
}

func (r *Recovery) ledgerStatus(ctx context.Context) (runner.StatusResult, error) {
	native, err := r.native(runner.SliceSource(nil))
	if err != nil {
		return runner.StatusResult{}, err
	}
	return native.Status(ctx)
}

// RecoveryMigrationInfo represents the version and recovery state of a ledger entry.
type RecoveryMigrationInfo struct {
	Version uint
	Dirty   bool
}

// DirtyMigration describes an incomplete migration.
type DirtyMigration struct {
	Version    uint
	Applied    bool
	ErrorMsg   string
	Statements []string
}

// RecoverDirtyState reports the newest incomplete ledger entry.
func (r *Recovery) RecoverDirtyState(ctx context.Context, _ string) (*DirtyMigration, error) {
	status, err := r.ledgerStatus(ctx)
	if err != nil {
		return nil, err
	}
	record := dirtyRecord(status)
	if record == nil {
		return nil, nil
	}
	return &DirtyMigration{
		Version:  uint(record.Version),
		Applied:  record.Direction == "down" || record.AppliedStatements != 0,
		ErrorMsg: describeIncomplete(record),
	}, nil
}

// MarkMigrationClean marks an incomplete migration as applied.
func (r *Recovery) MarkMigrationClean(ctx context.Context, version uint) error {
	native, err := r.native(runner.SliceSource(nil))
	if err != nil {
		return err
	}
	return native.Resolve(ctx, uint64(version), runner.ResolveMarkApplied)
}

// ForceCleanState is equivalent to MarkMigrationClean.
func (r *Recovery) ForceCleanState(ctx context.Context, version uint) error {
	return r.MarkMigrationClean(ctx, version)
}

// GetDirtyMigrationInfo reports the newest incomplete entry, or the current applied version.
func (r *Recovery) GetDirtyMigrationInfo(ctx context.Context) (*RecoveryMigrationInfo, error) {
	status, err := r.ledgerStatus(ctx)
	if err != nil {
		return nil, err
	}
	if record := dirtyRecord(status); record != nil {
		return &RecoveryMigrationInfo{Version: uint(record.Version), Dirty: true}, nil
	}
	return &RecoveryMigrationInfo{Version: uint(status.MaxAppliedVersion)}, nil
}

// VerifyAgainstBaseline compares each ledger record with the source's up checksum.
func (r *Recovery) VerifyAgainstBaseline(ctx context.Context, migrationsDir string) (*BaselineReport, error) {
	status, err := r.ledgerStatus(ctx)
	if err != nil {
		return nil, err
	}
	checksums, err := r.ValidateMigrationIntegrity(migrationsDir)
	if err != nil {
		return nil, err
	}
	report := &BaselineReport{}
	for _, record := range status.Applied {
		entry := BaselineEntry{Version: uint(record.Version), Status: BaselineVerified}
		actual, present := checksums[entry.Version]
		switch {
		case !present:
			entry.Status = BaselineMissing
			entry.Detail = fmt.Sprintf("migration file for version %d is missing", record.Version)
		case actual != record.UpChecksum:
			entry.Status = BaselineMismatched
			entry.Detail = fmt.Sprintf("up checksum changed (ledger %s, source %s)", record.UpChecksum, actual)
		case record.Status != "applied":
			entry.Status = BaselineUnverified
			entry.Detail = fmt.Sprintf("migration is %s", record.Status)
		}
		report.Entries = append(report.Entries, entry)
	}
	slices.SortFunc(report.Entries, func(a, b BaselineEntry) int { return cmp.Compare(a.Version, b.Version) })
	return report, nil
}

// ValidateMigrationIntegrity loads the up checksums in a single-file catalog.
func (r *Recovery) ValidateMigrationIntegrity(migrationsDir string) (map[uint]string, error) {
	migrations, err := runner.DirSource(migrationsDir).Load()
	if err != nil {
		return nil, err
	}
	checksums := make(map[uint]string, len(migrations))
	for _, migration := range migrations {
		checksums[uint(migration.Version)] = migration.UpChecksum
	}
	return checksums, nil
}

// CompareChecksums lists stored versions whose files are missing or changed.
func (r *Recovery) CompareChecksums(migrationsDir string, storedChecksums map[uint]string) ([]uint, error) {
	checksums, err := r.ValidateMigrationIntegrity(migrationsDir)
	if err != nil {
		return nil, err
	}
	var mismatched []uint
	for version, expected := range storedChecksums {
		if actual, ok := checksums[version]; !ok || actual != expected {
			mismatched = append(mismatched, version)
		}
	}
	slices.Sort(mismatched)
	return mismatched, nil
}

func (r *Recovery) GetRecoverySteps(version string, errorMsg string) []string {
	steps := []string{
		"1. Review the error message, migration file and database logs",
		"2. Verify which statements completed and whether the operation was up or down",
		"3. Repair the migration or database as needed",
	}
	if strings.Contains(errorMsg, "constraint") {
		steps = append(steps, "Check the relevant constraints and the rows they protect")
	}
	if strings.Contains(errorMsg, "column") {
		steps = append(steps, "Verify the affected column exists with the expected type")
	}
	if strings.Contains(errorMsg, "table") {
		steps = append(steps, "Verify the affected table and its structure")
	}
	return append(steps, fmt.Sprintf("If you verified the up changes are fully applied, mark the version applied: forge migrate recover --clean --version %s", version))
}

// RollbackPartialMigration executes repair SQL and removes the failed entry in
// one transaction. Running migrations must be resolved separately because
// their owning process may still be executing SQL.
func (r *Recovery) RollbackPartialMigration(ctx context.Context, version uint, downSQL string) (err error) {
	statements, err := sqlfile.SplitStatements(downSQL)
	if err != nil {
		return fmt.Errorf("parse repair SQL: %w", err)
	}
	if len(statements) == 0 {
		return errors.New("partial rollback requires repair SQL")
	}
	if _, found := sqlfile.ContainsTxControl(statements); found {
		return errors.New("repair SQL must leave transaction control to recovery")
	}
	state, err := r.ledgerStatus(ctx)
	if err != nil {
		return err
	}
	if !state.LedgerExists {
		return runner.ErrNotMigrated
	}
	driver, err := r.driver()
	if err != nil {
		return err
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin partial rollback: %w", err)
	}
	defer func() {
		if rollbackErr := tx.Rollback(); rollbackErr != nil && !errors.Is(rollbackErr, sql.ErrTxDone) {
			err = errors.Join(err, fmt.Errorf("roll back partial recovery transaction: %w", rollbackErr))
		}
	}()

	schema, placeholder := "main", "?"
	if driver == runner.DriverPostgres {
		placeholder = "$1"
		if err := tx.QueryRowContext(ctx, "SELECT current_schema()").Scan(&schema); err != nil {
			return fmt.Errorf("locate migration ledger: %w", err)
		}
		schema = pq.QuoteIdentifier(schema)
	}
	// Claim the failed row before executing repair SQL. A concurrent resolve
	// must wait for this transaction and then recheck the row state.
	result, err := tx.ExecContext(ctx, "DELETE FROM "+schema+".forge_migrations WHERE version = "+placeholder+" AND status = 'failed'", version)
	if err != nil {
		return fmt.Errorf("remove failed migration record: %w", err)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("check failed migration record removal: %w", err)
	}
	if count != 1 {
		return fmt.Errorf("migration %d is not in failed state", version)
	}
	for i, statement := range statements {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("execute repair statement %d: %w", i+1, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit partial rollback: %w", err)
	}
	return nil
}

// GetAppliedMigrations lists the recorded versions in ascending order.
func (r *Recovery) GetAppliedMigrations(ctx context.Context) ([]RecoveryMigrationInfo, error) {
	status, err := r.ledgerStatus(ctx)
	if err != nil {
		return nil, err
	}
	migrations := make([]RecoveryMigrationInfo, 0, len(status.Applied))
	for _, record := range status.Applied {
		migrations = append(migrations, RecoveryMigrationInfo{Version: uint(record.Version), Dirty: record.Status != "applied"})
	}
	slices.SortFunc(migrations, func(a, b RecoveryMigrationInfo) int { return cmp.Compare(a.Version, b.Version) })
	return migrations, nil
}
