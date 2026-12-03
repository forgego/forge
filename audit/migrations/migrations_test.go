package migrations

import (
	"context"
	"testing"

	"github.com/gosaz-dev/gosaz/stores/storestest"
	"github.com/stretchr/testify/require"
)

func TestMigrateAppliesAuditSchemaOnce(t *testing.T) {
	for _, backend := range storestest.Backends() {
		t.Run(backend.Name, func(t *testing.T) {
			ctx := context.Background()
			database := storestest.Open(t, backend.Driver, backend.NewDSN(t))

			require.NoError(t, Migrate(ctx, database))
			require.NoError(t, Migrate(ctx, database))

			var version uint64
			require.NoError(t, database.QueryRowContext(ctx, "SELECT max(version) FROM gosaz_audit_migrations").Scan(&version))
			require.EqualValues(t, 1, version)
			var count int
			require.NoError(t, database.QueryRowContext(ctx, "SELECT count(*) FROM gosaz_audit_events").Scan(&count))
			require.Zero(t, count)
		})
	}
}
