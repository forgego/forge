package checksum

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/forgego/forge/db/migrate/sqlfile"
	"github.com/stretchr/testify/require"
)

func TestMigrationFileChecksumsUsesCanonicalUp(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "000001_table.sql")
	const upSQL = "CREATE TABLE items (id INT);"
	for _, mode := range []sqlfile.TxMode{sqlfile.TxModeFile, sqlfile.TxModeNone} {
		for _, downSQL := range []string{"", "DROP TABLE items;"} {
			content := sqlfile.RenderFile(upSQL, downSQL, mode)
			require.NoError(t, os.WriteFile(path, []byte(content), 0600))
			up, down, err := MigrationFileChecksums(dir, 1)
			require.NoError(t, err)
			require.Equal(t, sqlfile.UpChecksum(mode, upSQL), up)
			require.Nil(t, down)
		}
	}
	_, _, err := MigrationFileChecksums(dir, 2)
	require.ErrorIs(t, err, ErrUpFileNotFound)
}
