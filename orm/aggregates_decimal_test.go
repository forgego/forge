package orm

import (
	"context"
	"testing"

	"github.com/gosaz-dev/gosaz/schema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type aggregateDecimalItem struct {
	schema.BaseSchema
	ID    int64   `db:"id"`
	Price float64 `db:"price"`
}

func (aggregateDecimalItem) Meta() schema.Meta {
	return schema.Meta{TableName: "aggregate_decimal_items"}
}

func (aggregateDecimalItem) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.DecimalField("price", schema.MaxDigits(10), schema.DecimalPlaces(2), schema.Required()),
	}
}

func TestAggregateValues_DecimalField(t *testing.T) {
	database := setupRelationTestDB(t)
	ctx := context.Background()

	_, err := database.ExecContext(ctx, `CREATE TABLE aggregate_decimal_items (id INTEGER PRIMARY KEY AUTOINCREMENT, price REAL NOT NULL)`)
	require.NoError(t, err)
	_, err = database.ExecContext(ctx, `INSERT INTO aggregate_decimal_items (price) VALUES (10.50), (20.50), (29.00)`)
	require.NoError(t, err)

	qs, err := NewQuerySet[aggregateDecimalItem]("aggregate_decimal_items")
	require.NoError(t, err)
	base := qs.SetDB(database)

	values, err := AggregateValues(ctx, base, Count("id"), Sum("price"), Avg("price"), Min("price"), Max("price"))
	require.NoError(t, err)
	assert.Equal(t, int64(3), values["count"])
	assert.InDelta(t, 60.0, values["sum"], 0.001)
	assert.InDelta(t, 20.0, values["avg"], 0.001)
	assert.InDelta(t, 10.5, values["min"], 0.001)
	assert.InDelta(t, 29.0, values["max"], 0.001)
}
