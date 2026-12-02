package checksum

import (
	"errors"
	"fmt"
	"os"

	"github.com/forgego/forge/db/migrate/sqlfile"
)

// ErrUpFileNotFound identifies a version without a migration file.
var ErrUpFileNotFound = errors.New("up migration file not found")

// FileIndex is a snapshot of canonical up checksums by version.
type FileIndex map[uint64]string

// IndexMigrationFiles parses the single-file catalog and indexes its up checksums.
func IndexMigrationFiles(path string) (FileIndex, error) {
	root, err := os.OpenRoot(path)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	files, err := sqlfile.ParseCatalog(root.FS(), ".")
	if err != nil {
		return nil, err
	}
	index := make(FileIndex, len(files))
	for _, file := range files {
		index[file.Version] = file.UpChecksum
	}
	return index, nil
}

// Checksums returns the version's up checksum. The legacy down result is always nil.
func (index FileIndex) Checksums(version uint) (string, *string, error) {
	up, ok := index[uint64(version)]
	if !ok {
		return "", nil, fmt.Errorf("version %d: %w", version, ErrUpFileNotFound)
	}
	return up, nil, nil
}

// MigrationFileChecksums computes the canonical up checksum for one version.
func MigrationFileChecksums(path string, version uint) (string, *string, error) {
	index, err := IndexMigrationFiles(path)
	if err != nil {
		return "", nil, err
	}
	return index.Checksums(version)
}
