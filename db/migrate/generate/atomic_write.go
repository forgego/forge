package generate

import (
	"os"
	"path/filepath"
)

// writeMigrationFile publishes a complete migration without overwriting an existing file.
func writeMigrationFile(path string, content []byte) error {
	tmp, err := writeTempFile(filepath.Dir(path), content)
	if err != nil {
		return err
	}
	defer os.Remove(tmp)
	return os.Link(tmp, path)
}

// writeTempFile writes content to a temporary file in dir with mode 0644, fsyncs, and closes it.
func writeTempFile(dir string, content []byte) (string, error) {
	tmpFile, err := os.CreateTemp(dir, ".migration-*.tmp")
	if err != nil {
		return "", err
	}
	tmpPath := tmpFile.Name()

	if err := tmpFile.Chmod(0644); err != nil {
		_ = tmpFile.Close()
		_ = os.Remove(tmpPath)
		return "", err
	}

	if _, err := tmpFile.Write(content); err != nil {
		_ = tmpFile.Close()
		_ = os.Remove(tmpPath)
		return "", err
	}

	if err := tmpFile.Sync(); err != nil {
		_ = tmpFile.Close()
		_ = os.Remove(tmpPath)
		return "", err
	}

	if err := tmpFile.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return "", err
	}

	return tmpPath, nil
}
