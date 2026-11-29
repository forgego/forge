package orm

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/forgego/forge/db"
	"github.com/forgego/forge/internal/testutils"
	"github.com/forgego/forge/schema"
	_ "github.com/mattn/go-sqlite3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type metaOrderedEvent struct {
	schema.BaseSchema
	ID        int64     `db:"id"`
	Name      string    `db:"name"`
	CreatedAt time.Time `db:"created_at"`
}

func (metaOrderedEvent) Meta() schema.Meta {
	return schema.Meta{
		TableName: "meta_ordered_events",
		OrderBy:   []string{"-created_at", "name"},
	}
}

func (metaOrderedEvent) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.StringField("name", schema.Required()),
		schema.TimeField("created_at", schema.Required()),
	}
}

type metaOrderedCustomCol struct {
	schema.BaseSchema
	ID   int64  `db:"item_id"`
	Name string `db:"display_name"`
}

func (metaOrderedCustomCol) Meta() schema.Meta {
	return schema.Meta{
		TableName: "meta_ordered_custom_cols",
		OrderBy:   []string{"-name"},
	}
}

func (metaOrderedCustomCol) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement(), schema.DBColumn("item_id")),
		schema.StringField("name", schema.DBColumn("display_name")),
	}
}

type metaOrderBackend struct {
	database *db.DB
	table    string
}

func forEachMetaOrderBackend(t *testing.T, fn func(t *testing.T, backend metaOrderBackend)) {
	t1 := time.Date(2024, 1, 1, 10, 0, 0, 0, time.UTC)
	t2 := time.Date(2024, 6, 1, 10, 0, 0, 0, time.UTC)
	t3 := time.Date(2024, 12, 1, 10, 0, 0, 0, time.UTC)

	t.Run("sqlite", func(t *testing.T) {
		database, err := db.NewDBWithDriver("sqlite3", ":memory:", db.WithMaxOpenConns(1))
		require.NoError(t, err)
		t.Cleanup(func() { _ = database.Close() })

		_, err = database.Exec(`
			CREATE TABLE meta_ordered_events (
				id INTEGER PRIMARY KEY AUTOINCREMENT,
				name TEXT NOT NULL,
				created_at TIMESTAMP NOT NULL
			)
		`)
		require.NoError(t, err)

		_, err = database.Exec(`INSERT INTO meta_ordered_events (name, created_at) VALUES (?, ?)`, "Oldest", t1)
		require.NoError(t, err)
		_, err = database.Exec(`INSERT INTO meta_ordered_events (name, created_at) VALUES (?, ?)`, "Newest", t3)
		require.NoError(t, err)
		_, err = database.Exec(`INSERT INTO meta_ordered_events (name, created_at) VALUES (?, ?)`, "MiddleB", t2)
		require.NoError(t, err)
		_, err = database.Exec(`INSERT INTO meta_ordered_events (name, created_at) VALUES (?, ?)`, "MiddleA", t2)
		require.NoError(t, err)

		fn(t, metaOrderBackend{database: database, table: "meta_ordered_events"})
	})

	t.Run("postgres", func(t *testing.T) {
		sqlDB := testutils.SetupTestDB(t)
		pg := &db.DB{DB: sqlDB, Driver: "postgres"}
		table := fmt.Sprintf("meta_ordered_events_%d", time.Now().UnixNano())
		escaped := EscapeIdentifier(table)

		_, err := pg.Exec(fmt.Sprintf(`
			CREATE TABLE %s (
				id SERIAL PRIMARY KEY,
				name TEXT NOT NULL,
				created_at TIMESTAMPTZ NOT NULL
			)
		`, escaped))
		require.NoError(t, err)
		t.Cleanup(func() {
			_, _ = pg.Exec(`DROP TABLE IF EXISTS ` + escaped)
			_ = sqlDB.Close()
		})

		_, err = pg.Exec(fmt.Sprintf(`INSERT INTO %s (name, created_at) VALUES ($1, $2)`, escaped), "Oldest", t1)
		require.NoError(t, err)
		_, err = pg.Exec(fmt.Sprintf(`INSERT INTO %s (name, created_at) VALUES ($1, $2)`, escaped), "Newest", t3)
		require.NoError(t, err)
		_, err = pg.Exec(fmt.Sprintf(`INSERT INTO %s (name, created_at) VALUES ($1, $2)`, escaped), "MiddleB", t2)
		require.NoError(t, err)
		_, err = pg.Exec(fmt.Sprintf(`INSERT INTO %s (name, created_at) VALUES ($1, $2)`, escaped), "MiddleA", t2)
		require.NoError(t, err)

		fn(t, metaOrderBackend{database: pg, table: table})
	})
}

func TestQuerySet_MetaOrderBy_SQL(t *testing.T) {
	qs, err := NewQuerySet[metaOrderedEvent]("meta_ordered_events")
	require.NoError(t, err)

	t.Run("default query applies Meta.OrderBy", func(t *testing.T) {
		sqlStr, _, err := qs.(*BaseQuerySet[metaOrderedEvent]).buildSQL()
		require.NoError(t, err)
		assert.Contains(t, sqlStr, `ORDER BY "created_at" DESC, "name" ASC`)
	})

	t.Run("explicit OrderBy replaces Meta.OrderBy without double ordering", func(t *testing.T) {
		ordered := qs.OrderBy("name").(*BaseQuerySet[metaOrderedEvent])
		sqlStr, _, err := ordered.buildSQL()
		require.NoError(t, err)
		assert.Contains(t, sqlStr, `ORDER BY "name" ASC`)
		assert.NotContains(t, sqlStr, `"created_at"`)
	})

	t.Run("Count SQL has no ORDER BY", func(t *testing.T) {
		sqlStr, _, err := qs.(*BaseQuerySet[metaOrderedEvent]).buildCountSQL()
		require.NoError(t, err)
		assert.NotContains(t, sqlStr, "ORDER BY")
	})

	t.Run("Exists SQL has no ORDER BY", func(t *testing.T) {
		sqlStr, _, err := qs.(*BaseQuerySet[metaOrderedEvent]).buildExistsSQL()
		require.NoError(t, err)
		assert.NotContains(t, sqlStr, "ORDER BY")
	})

	t.Run("Aggregate SQL has no ORDER BY", func(t *testing.T) {
		base := qs.(*BaseQuerySet[metaOrderedEvent])
		resolved, err := base.resolveAggregates([]Aggregate{Count("id")})
		require.NoError(t, err)
		sqlStr, _, err := base.buildAggregateSQL(resolved)
		require.NoError(t, err)
		assert.NotContains(t, sqlStr, "ORDER BY")
	})

	t.Run("Meta.OrderBy resolves schema field name to DBColumn", func(t *testing.T) {
		customQS, err := NewQuerySet[metaOrderedCustomCol]("meta_ordered_custom_cols")
		require.NoError(t, err)
		sqlStr, _, err := customQS.(*BaseQuerySet[metaOrderedCustomCol]).buildSQL()
		require.NoError(t, err)
		assert.Contains(t, sqlStr, `ORDER BY "display_name" DESC`)
	})
}

func TestParseOrderByHelpers(t *testing.T) {
	t.Run("ParseOrderField parses ascending, descending, whitespace, and blanks", func(t *testing.T) {
		f, ok := ParseOrderField("created_at")
		require.True(t, ok)
		assert.Equal(t, OrderField{Field: "created_at", Ascending: true}, f)

		f, ok = ParseOrderField(" -created_at ")
		require.True(t, ok)
		assert.Equal(t, OrderField{Field: "created_at", Ascending: false}, f)

		_, ok = ParseOrderField("   ")
		assert.False(t, ok)

		_, ok = ParseOrderField("-")
		assert.False(t, ok)
	})

	t.Run("ParseOrderBy skips empty entries", func(t *testing.T) {
		got := ParseOrderBy([]string{"-created_at", " ", "name", "-"})
		assert.Equal(t, []OrderField{
			{Field: "created_at", Ascending: false},
			{Field: "name", Ascending: true},
		}, got)
	})

	t.Run("DefaultModelOrderBy returns copy of Meta.OrderBy", func(t *testing.T) {
		got := DefaultModelOrderBy(&metaOrderedEvent{})
		assert.Equal(t, []string{"-created_at", "name"}, got)
		assert.Nil(t, DefaultModelOrderBy(struct{}{}))
	})
}

func TestQuerySet_MetaOrderBy_Execution(t *testing.T) {
	forEachMetaOrderBackend(t, func(t *testing.T, backend metaOrderBackend) {
		ctx := context.Background()

		qs, err := NewQuerySet[metaOrderedEvent](backend.table)
		require.NoError(t, err)
		qs = qs.SetDB(backend.database)

		t.Run("All uses Meta.OrderBy by default", func(t *testing.T) {
			rows, err := qs.All(ctx)
			require.NoError(t, err)
			require.Len(t, rows, 4)
			assert.Equal(t, []string{"Newest", "MiddleA", "MiddleB", "Oldest"}, []string{
				rows[0].Name, rows[1].Name, rows[2].Name, rows[3].Name,
			})
		})

		t.Run("explicit OrderBy overrides Meta.OrderBy", func(t *testing.T) {
			rows, err := qs.OrderBy("created_at", "-name").All(ctx)
			require.NoError(t, err)
			require.Len(t, rows, 4)
			assert.Equal(t, []string{"Oldest", "MiddleB", "MiddleA", "Newest"}, []string{
				rows[0].Name, rows[1].Name, rows[2].Name, rows[3].Name,
			})
		})

		t.Run("First and Last respect Meta.OrderBy", func(t *testing.T) {
			first, err := qs.First(ctx)
			require.NoError(t, err)
			require.NotNil(t, first)
			assert.Equal(t, "Newest", first.Name)

			last, err := qs.Last(ctx)
			require.NoError(t, err)
			require.NotNil(t, last)
			assert.Equal(t, "Oldest", last.Name)
		})

		t.Run("Count, Exists, Aggregate, Update, and Delete work without ORDER BY", func(t *testing.T) {
			count, err := qs.Count(ctx)
			require.NoError(t, err)
			assert.Equal(t, int64(4), count)

			exists, err := qs.Exists(ctx)
			require.NoError(t, err)
			assert.True(t, exists)

			agg, err := AggregateValues(ctx, qs, Aggregate{Name: "total", Field: "id", Func: string(AggCount)})
			require.NoError(t, err)
			assert.Equal(t, int64(4), agg["total"])

			updated, err := qs.Filter(Where("name", OpEquals, "Oldest")).Update(ctx, UpdateMap{"name": "OldestUpdated"})
			require.NoError(t, err)
			assert.Equal(t, int64(1), updated)

			deleted, err := qs.Filter(Where("name", OpEquals, "OldestUpdated")).Delete(ctx)
			require.NoError(t, err)
			assert.Equal(t, int64(1), deleted)
		})
	})
}
