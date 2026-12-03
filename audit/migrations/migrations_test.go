package migrations

import (
	"context"
	"testing"

	"github.com/forgego/forge/db/migrate/runner"
	"github.com/forgego/forge/stores/storestest"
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
			require.NoError(t, database.QueryRowContext(ctx, "SELECT max(version) FROM forge_audit_migrations").Scan(&version))
			require.EqualValues(t, 2, version)
			var count int
			require.NoError(t, database.QueryRowContext(ctx, "SELECT count(*) FROM gosaz_audit_events").Scan(&count))
			require.Zero(t, count)
		})
	}
}

func TestMigrateRenamesLegacyAuditTableInPlace(t *testing.T) {
	for _, backend := range storestest.Backends() {
		t.Run(backend.Name, func(t *testing.T) {
			ctx := context.Background()
			database := storestest.Open(t, backend.Driver, backend.NewDSN(t))
			dir := "sqlite3"
			if backend.Driver == "postgres" {
				dir = "postgres"
			}
			native, err := runner.New(database.DB, runner.Config{
				Driver: backend.Driver,
				Table:  migrationSet.Table,
			}, runner.FSSource(migrationSet.FS, dir))
			require.NoError(t, err)

			require.NoError(t, native.ApplyTo(ctx, 1))
			_, err = database.ExecContext(ctx, `INSERT INTO forge_audit_events
				(occurred_at, actor_id, actor_kind, operation, outcome, correlation_id, source)
				VALUES (CURRENT_TIMESTAMP, 'alice', 'user', 'legacy.operation', 'success', 'legacy-request', 'test')`)
			require.NoError(t, err)

			require.NoError(t, native.Apply(ctx))
			var operation string
			require.NoError(t, database.QueryRowContext(ctx, "SELECT operation FROM gosaz_audit_events WHERE correlation_id = $1", "legacy-request").Scan(&operation))
			require.Equal(t, "legacy.operation", operation)

			require.NoError(t, native.Rollback(ctx, 1))
			require.NoError(t, database.QueryRowContext(ctx, "SELECT operation FROM forge_audit_events WHERE correlation_id = $1", "legacy-request").Scan(&operation))
		})
	}
}
