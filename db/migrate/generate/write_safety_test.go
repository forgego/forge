package generate

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestWriteMigrationFilePublishesWithoutReplacing(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "000001_init.sql")
	content := []byte("CREATE TABLE users (id int);")
	require.NoError(t, writeMigrationFile(path, content))
	require.ErrorIs(t, writeMigrationFile(path, []byte("replacement")), os.ErrExist)

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, content, data)
	info, err := os.Stat(path)
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0644), info.Mode().Perm())
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	require.Len(t, entries, 1)
}

func TestGetNextVersion(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "README.md"), nil, 0644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "000007_example.sql"), nil, 0644))
	version, err := getNextVersion(dir)
	require.NoError(t, err)
	require.Equal(t, "000008", version)

	require.NoError(t, os.WriteFile(filepath.Join(dir, "9223372036854775807_overflow.sql"), nil, 0644))
	_, err = getNextVersion(dir)
	require.ErrorContains(t, err, "overflow")
}
