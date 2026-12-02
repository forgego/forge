package execute

import (
	"testing"

	"github.com/forgego/forge/db/migrate/runner"
	"github.com/forgego/forge/db/migrate/sqlfile"
	"github.com/stretchr/testify/require"
)

func TestChecksumValidatorUsesNativeUpChecksum(t *testing.T) {
	const up = "CREATE TABLE items (id INT);"
	directory := t.TempDir()
	validator := NewChecksumValidator(directory)
	path := writeMigrationFile(t, directory, "000001_init.sql", up+"\n-- forge:down\nDROP TABLE items;")
	checksum := CalculateChecksum(up)
	require.Equal(t, sqlfile.UpChecksum(sqlfile.TxModeFile, up), checksum)
	require.NoError(t, validator.ValidateMigration("000001_init", checksum))
	require.NoError(t, validator.ValidateChecksum(path, checksum))
	require.ErrorIs(t, ValidateChecksum("SELECT 1;", checksum), runner.ErrChecksumMismatch)

	writeMigrationFile(t, directory, "000001_init.sql", "-- forge:txmode none\n"+up)
	require.ErrorIs(t, validator.ValidateChecksum(path, checksum), runner.ErrChecksumMismatch)
}
