package generate

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/forgego/forge/db/migrate/core"
	"github.com/forgego/forge/db/migrate/sql"
	"github.com/forgego/forge/db/migrate/sqlfile"
	"github.com/forgego/forge/db/migrate/state"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGenerateMigrations_FirstMigrationOmitsBookkeepingTable(t *testing.T) {
	modelsDir := t.TempDir()
	migrationsDir := t.TempDir()

	modelSrc := `package testmodels

import (
	"github.com/forgego/forge/schema"
)

type Item struct {
	schema.BaseSchema
}

func (Item) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64("id").Primary().AutoIncrement().Build(),
		schema.String("name").Required().MaxLength(255).Build(),
	}
}

func (Item) Meta() schema.Meta {
	return schema.Meta{
		TableName: "items",
	}
}
`
	modelFile := filepath.Join(modelsDir, "item.go")
	require.NoError(t, os.WriteFile(modelFile, []byte(modelSrc), 0644))

	gen, err := NewMigrationGeneratorForDriver(modelsDir, migrationsDir, core.DriverSQLite)
	require.NoError(t, err)

	err = gen.GenerateMigrationsWithOptions("create_items", GenerateOptions{WithDown: true})
	require.NoError(t, err)

	data, err := os.ReadFile(filepath.Join(migrationsDir, "000001_create_items.sql"))
	require.NoError(t, err)
	assert.NotContains(t, string(data), "schema_migrations")
	assert.NotContains(t, string(data), "forge_migrations")
	assert.NotContains(t, string(data), "gosaz_migrations")
	assert.Contains(t, string(data), "-- forge:down")
}

func TestGenerateMigrationsSetsNonTransactionalMode(t *testing.T) {
	models := t.TempDir()
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(models, "models.go"), []byte(idempotencyModelsSrc), 0600))
	builder, err := sql.NewSQLBuilder(core.DriverPostgreSQL)
	require.NoError(t, err)
	gen, err := NewMigrationGeneratorWithDriver(models, dir, core.DriverPostgreSQL,
		NewDetectorForDriver(core.DriverPostgreSQL), nonTransactionalBuilder{builder}, state.NewInMemoryState())
	require.NoError(t, err)
	require.NoError(t, gen.GenerateMigrations("create_index"))
	data, err := os.ReadFile(filepath.Join(dir, "000001_create_index.sql"))
	require.NoError(t, err)
	file, err := sqlfile.ParseFile("000001_create_index.sql", string(data))
	require.NoError(t, err)
	require.Equal(t, sqlfile.TxModeNone, file.TxMode)
	require.False(t, file.HasDown)
}

type nonTransactionalBuilder struct{ sql.SQLBuilder }

func (nonTransactionalBuilder) BuildUpSQL([]core.Change) (string, error) {
	return "CREATE INDEX CONCURRENTLY title_idx ON tasks (title);", nil
}
