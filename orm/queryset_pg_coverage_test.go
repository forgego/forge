package orm

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func seedPGCoverageRows(t *testing.T, tableName string) QuerySet[TestModel] {
	t.Helper()
	database, actualTable := setupIsolatedTestTable(t)
	_ = tableName

	_, err := database.Exec(fmt.Sprintf(`
		INSERT INTO %s (name, email, price, available) VALUES
		('Alpha', 'a@example.com', 10.0, true),
		('Beta', 'b@example.com', 20.0, true),
		('Gamma', 'g@example.com', 20.0, false)
	`, EscapeIdentifier(actualTable)))
	require.NoError(t, err)

	qs, err := NewQuerySet[TestModel](actualTable)
	require.NoError(t, err)
	return qs.SetDB(database)
}

func TestQuerySet_PG_ValuesAndValuesList(t *testing.T) {
	ctx := context.Background()
	qs := seedPGCoverageRows(t, "")

	vals, err := qs.OrderBy("id").Values("name", "price").All(ctx)
	require.NoError(t, err)
	require.Len(t, vals, 3)
	assert.Equal(t, "Alpha", vals[0]["name"])
	assert.Equal(t, "Gamma", vals[2]["name"])

	tuples, err := qs.OrderBy("id").ValuesList("name", "available").All(ctx)
	require.NoError(t, err)
	require.Len(t, tuples, 3)
	assert.Equal(t, "Alpha", tuples[0][0])
	assert.Equal(t, true, tuples[0][1])
	assert.Equal(t, "Gamma", tuples[2][0])
	assert.Equal(t, false, tuples[2][1])
}

func TestQuerySet_PG_OnlyDeferSelect(t *testing.T) {
	ctx := context.Background()
	qs := seedPGCoverageRows(t, "")

	onlyRows, err := qs.Only("id", "name").OrderBy("id").All(ctx)
	require.NoError(t, err)
	require.Len(t, onlyRows, 3)
	assert.Equal(t, "Alpha", onlyRows[0].Name)
	assert.Empty(t, onlyRows[0].Email)

	deferRows, err := qs.Defer("email").OrderBy("id").All(ctx)
	require.NoError(t, err)
	require.Len(t, deferRows, 3)
	assert.Equal(t, "Beta", deferRows[1].Name)
	assert.Empty(t, deferRows[1].Email)
	assert.Equal(t, 20.0, deferRows[1].Price)

	selectRows, err := qs.Select("id", "name").OrderBy("id").All(ctx)
	require.NoError(t, err)
	require.Len(t, selectRows, 3)
	assert.Equal(t, "Gamma", selectRows[2].Name)
	assert.Empty(t, selectRows[2].Email)
}

func TestQuerySet_PG_DistinctReverseAnnotate(t *testing.T) {
	ctx := context.Background()
	qs := seedPGCoverageRows(t, "")

	distinctPrices, err := qs.Distinct("price").ValuesList("price").All(ctx)
	require.NoError(t, err)
	assert.Len(t, distinctPrices, 2)

	reversed, err := qs.OrderBy("id").Reverse().All(ctx)
	require.NoError(t, err)
	require.Len(t, reversed, 3)
	assert.Equal(t, "Gamma", reversed[0].Name)
	assert.Equal(t, "Alpha", reversed[2].Name)

	priceField := NewField[float64]("price", "")
	ann := NewExpressionAnnotation("is_expensive", priceField.Gt(15.0))
	annotated, err := qs.Annotate(ann).OrderBy("-is_expensive", "id").All(ctx)
	require.NoError(t, err)
	require.Len(t, annotated, 3)
	assert.Equal(t, "Beta", annotated[0].Name)
}

func TestQuerySet_PG_UpdateDeleteExistsAndBulkUpdate(t *testing.T) {
	ctx := context.Background()
	database, tableName := setupIsolatedTestTable(t)

	_, err := database.Exec(fmt.Sprintf(`
		INSERT INTO %s (name, email, price, available) VALUES
		('Alpha', 'a@example.com', 10.0, true),
		('Beta', 'b@example.com', 20.0, true),
		('Gamma', 'g@example.com', 30.0, false)
	`, EscapeIdentifier(tableName)))
	require.NoError(t, err)

	qs, err := NewQuerySet[TestModel](tableName)
	require.NoError(t, err)
	qs = qs.SetDB(database)

	availField := NewField[bool]("available", tableName)
	exists, err := qs.Filter(availField.Eq(false)).Exists(ctx)
	require.NoError(t, err)
	assert.True(t, exists)

	updated, err := qs.Filter(availField.Eq(false)).Update(ctx, UpdateMap{"price": 35.0})
	require.NoError(t, err)
	assert.Equal(t, int64(1), updated)

	// BulkUpdate rolls back atomically on error in PostgreSQL
	err = qs.BulkUpdate(ctx, []UpdateMap{
		{"price": 99.0},
		{"nonexistent_field": 1},
	})
	require.Error(t, err)

	nameField := NewField[string]("name", tableName)
	alpha, err := qs.Filter(nameField.Eq("Alpha")).First(ctx)
	require.NoError(t, err)
	assert.Equal(t, 10.0, alpha.Price)

	deleted, err := qs.Filter(availField.Eq(false)).Delete(ctx)
	require.NoError(t, err)
	assert.Equal(t, int64(1), deleted)

	existsAfterDelete, err := qs.Filter(availField.Eq(false)).Exists(ctx)
	require.NoError(t, err)
	assert.False(t, existsAfterDelete)
}
