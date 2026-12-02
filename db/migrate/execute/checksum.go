package execute

import (
	"fmt"
	"path/filepath"

	"github.com/forgego/forge/db/migrate/runner"
	"github.com/forgego/forge/db/migrate/sqlfile"
)

// ChecksumValidator validates single-file migration up checksums.
type ChecksumValidator struct {
	dir string
}

func NewChecksumValidator(migrationsDir string) *ChecksumValidator {
	return &ChecksumValidator{dir: migrationsDir}
}

func (v *ChecksumValidator) CalculateChecksum(filePath string) (string, error) {
	file, err := readSQLFile(filePath)
	if err != nil {
		return "", err
	}
	return file.UpChecksum, nil
}

func (v *ChecksumValidator) ValidateChecksum(filePath, expected string) error {
	actual, err := v.CalculateChecksum(filePath)
	if err != nil {
		return err
	}
	if err := compareChecksum(actual, expected); err != nil {
		return fmt.Errorf("%s: %w", filePath, err)
	}
	return nil
}

func (v *ChecksumValidator) GetMigrationChecksum(migrationName string) (string, error) {
	return v.CalculateChecksum(filepath.Join(v.dir, migrationName+".sql"))
}

func (v *ChecksumValidator) ValidateMigration(migrationName, storedChecksum string) error {
	if storedChecksum == "" {
		return nil
	}
	return v.ValidateChecksum(filepath.Join(v.dir, migrationName+".sql"), storedChecksum)
}

// CalculateChecksum hashes up SQL using the default file transaction mode.
func CalculateChecksum(sql string) string { return sqlfile.UpChecksum(sqlfile.TxModeFile, sql) }

func ValidateChecksum(sql, expectedChecksum string) error {
	return compareChecksum(CalculateChecksum(sql), expectedChecksum)
}

func compareChecksum(actual, expected string) error {
	if actual != expected {
		return fmt.Errorf("%w: expected %s, got %s", runner.ErrChecksumMismatch, expected, actual)
	}
	return nil
}
