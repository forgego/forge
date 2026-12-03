package filters

import (
	"context"
	"testing"

	"github.com/gosaz-dev/gosaz/db"
	"github.com/gosaz-dev/gosaz/orm"
	"github.com/gosaz-dev/gosaz/schema"
	_ "github.com/mattn/go-sqlite3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type charFilterTestItem struct {
	schema.BaseSchema
	ID   int64  `db:"id"`
	Name string `db:"name"`
}

func (charFilterTestItem) Meta() schema.Meta {
	return schema.Meta{TableName: "char_filter_test_items"}
}

func (charFilterTestItem) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.StringField("name", schema.Required()),
	}
}

func setupCharFilterTestQS(t *testing.T) orm.QuerySet[charFilterTestItem] {
	t.Helper()
	database, err := db.NewDBWithDriver("sqlite3", ":memory:", db.WithMaxOpenConns(1))
	require.NoError(t, err)
	t.Cleanup(func() { _ = database.Close() })

	_, err = database.Exec(`
		CREATE TABLE char_filter_test_items (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL
		);
		INSERT INTO char_filter_test_items (name) VALUES
			('AbC'),
			('abX'),
			('xAbY'),
			('xab'),
			('xAB');
	`)
	require.NoError(t, err)

	qs, err := orm.NewQuerySet[charFilterTestItem]("char_filter_test_items")
	require.NoError(t, err)
	return qs.SetDB(database)
}

func TestCharFilter_IStartsWithAndIEndsWith(t *testing.T) {
	ctx := context.Background()

	t.Run("builder methods set lookup and build prefix/suffix expressions", func(t *testing.T) {
		starts := NewCharFilter[charFilterTestItem]("name").IStartsWith()
		assert.Equal(t, "istartswith", starts.GetLookup())
		startsExpr, err := starts.ToExpression("name", "AB")
		require.NoError(t, err)
		startsComp, ok := startsExpr.(orm.ComparisonExpression[string])
		require.True(t, ok)
		assert.Equal(t, orm.OpIStartsWith, startsComp.Op)

		ends := NewCharFilter[charFilterTestItem]("name").IEndsWith()
		assert.Equal(t, "iendswith", ends.GetLookup())
		endsExpr, err := ends.ToExpression("name", "AB")
		require.NoError(t, err)
		endsComp, ok := endsExpr.(orm.ComparisonExpression[string])
		require.True(t, ok)
		assert.Equal(t, orm.OpIEndsWith, endsComp.Op)

		byLookup := NewCharFilter[charFilterTestItem]("name").Lookup("istartswith")
		assert.Equal(t, "istartswith", byLookup.GetLookup())
		byLookupExpr, err := byLookup.ToExpression("name", "AB")
		require.NoError(t, err)
		byLookupComp, ok := byLookupExpr.(orm.ComparisonExpression[string])
		require.True(t, ok)
		assert.Equal(t, orm.OpIStartsWith, byLookupComp.Op)
	})

	t.Run("istartswith matches prefix only and not substrings", func(t *testing.T) {
		qs := setupCharFilterTestQS(t)
		f := NewCharFilter[charFilterTestItem]("name").IStartsWith()

		filtered, err := f.Apply(ctx, qs, "AB")
		require.NoError(t, err)
		rows, err := filtered.OrderBy("id").All(ctx)
		require.NoError(t, err)
		require.Len(t, rows, 2)
		assert.Equal(t, []string{"AbC", "abX"}, []string{rows[0].Name, rows[1].Name})
	})

	t.Run("iendswith matches suffix only and not substrings", func(t *testing.T) {
		qs := setupCharFilterTestQS(t)
		f := NewCharFilter[charFilterTestItem]("name").IEndsWith()

		filtered, err := f.Apply(ctx, qs, "ab")
		require.NoError(t, err)
		rows, err := filtered.OrderBy("id").All(ctx)
		require.NoError(t, err)
		require.Len(t, rows, 2)
		assert.Equal(t, []string{"xab", "xAB"}, []string{rows[0].Name, rows[1].Name})
	})
}
