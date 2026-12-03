package orm

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/gosaz-dev/gosaz/db"
	"github.com/gosaz-dev/gosaz/internal/testutils"
	"github.com/gosaz-dev/gosaz/schema"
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

type metaOrderJoinedAuthor struct {
	schema.BaseSchema
	ID        int64     `db:"id"`
	Name      string    `db:"name"`
	CreatedAt time.Time `db:"created_at"`
}

func (metaOrderJoinedAuthor) Meta() schema.Meta {
	return schema.Meta{TableName: "meta_order_joined_authors"}
}

func (metaOrderJoinedAuthor) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.StringField("name", schema.Required()),
		schema.TimeField("created_at", schema.Required()),
	}
}

type metaOrderJoinedArticle struct {
	schema.BaseSchema
	ID        int64                  `db:"id"`
	Name      string                 `db:"name"`
	AuthorID  int64                  `db:"author_id"`
	Author    *metaOrderJoinedAuthor `db:"author"`
	CreatedAt time.Time              `db:"created_at"`
}

func (metaOrderJoinedArticle) Meta() schema.Meta {
	return schema.Meta{
		TableName: "meta_order_joined_articles",
		OrderBy:   []string{"-created_at", "name"},
	}
}

func (metaOrderJoinedArticle) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.StringField("name", schema.Required()),
		schema.Int64Field("author_id", schema.Required()),
		schema.TimeField("created_at", schema.Required()),
	}
}

func (metaOrderJoinedArticle) Relations() []schema.Relation {
	return []schema.Relation{
		schema.ForeignKeyField("Author", "metaOrderJoinedAuthor"),
	}
}

func TestQuerySet_MetaOrderBy_WithJoins(t *testing.T) {
	_, err := GetModelSchema[metaOrderJoinedAuthor]()
	require.NoError(t, err)
	qs, err := NewQuerySet[metaOrderJoinedArticle]("meta_order_joined_articles")
	require.NoError(t, err)

	t.Run("SelectRelated qualifies local Meta.OrderBy columns", func(t *testing.T) {
		sqlStr, _, err := qs.SelectRelated("Author").(*BaseQuerySet[metaOrderJoinedArticle]).buildSQL()
		require.NoError(t, err)
		assert.Contains(t, sqlStr, `ORDER BY "meta_order_joined_articles"."created_at" DESC, "meta_order_joined_articles"."name" ASC`)
	})

	t.Run("path join filter qualifies local Meta.OrderBy columns", func(t *testing.T) {
		sqlStr, _, err := qs.Filter(Where("author__name", OpEquals, "Alice")).(*BaseQuerySet[metaOrderJoinedArticle]).buildSQL()
		require.NoError(t, err)
		assert.Contains(t, sqlStr, `ORDER BY "meta_order_joined_articles"."created_at" DESC, "meta_order_joined_articles"."name" ASC`)
	})

	t.Run("OrderBy with joins qualifies schema columns but leaves annotation alias unqualified", func(t *testing.T) {
		ann := NewExpressionAnnotation("rank_score", NewField[int64]("id", "meta_order_joined_articles"))
		sqlStr, _, err := qs.SelectRelated("Author").Annotate(ann).OrderBy("-rank_score", "id").(*BaseQuerySet[metaOrderJoinedArticle]).buildSQL()
		require.NoError(t, err)
		assert.Contains(t, sqlStr, `ORDER BY "rank_score" DESC, "meta_order_joined_articles"."id" ASC`)
	})

	runExec := func(t *testing.T, database *db.DB) {
		ctx := context.Background()
		dbQS := qs.SetDB(database)

		rows, err := dbQS.SelectRelated("Author").All(ctx)
		require.NoError(t, err)
		require.Len(t, rows, 3)
		assert.Equal(t, []string{"Beta", "AlphaA", "AlphaB"}, []string{rows[0].Name, rows[1].Name, rows[2].Name})
		require.NotNil(t, rows[0].Author)
		assert.Equal(t, "Bob", rows[0].Author.Name)

		filtered, err := dbQS.Filter(Where("author__name", OpEquals, "Alice")).All(ctx)
		require.NoError(t, err)
		require.Len(t, filtered, 2)
		assert.Equal(t, []string{"AlphaA", "AlphaB"}, []string{filtered[0].Name, filtered[1].Name})

		deferred, err := dbQS.SelectRelated("Author").Defer("name").All(ctx)
		require.NoError(t, err)
		require.Len(t, deferred, 3)
		assert.Equal(t, int64(3), deferred[0].ID)

		ann := NewExpressionAnnotation("rank_score", NewField[int64]("id", "meta_order_joined_articles"))
		annSQL, annArgs, err := dbQS.SelectRelated("Author").Annotate(ann).OrderBy("-rank_score", "id").(*BaseQuerySet[metaOrderJoinedArticle]).buildSQL()
		require.NoError(t, err)
		rawRows, err := database.Query(annSQL, annArgs...)
		require.NoError(t, err)
		require.NoError(t, rawRows.Close())
	}

	t1 := time.Date(2024, 1, 1, 10, 0, 0, 0, time.UTC)
	t2 := time.Date(2024, 6, 1, 10, 0, 0, 0, time.UTC)

	t.Run("sqlite execution", func(t *testing.T) {
		database, err := db.NewDBWithDriver("sqlite3", ":memory:", db.WithMaxOpenConns(1))
		require.NoError(t, err)
		t.Cleanup(func() { _ = database.Close() })

		_, err = database.Exec(`
			CREATE TABLE meta_order_joined_authors (
				id INTEGER PRIMARY KEY,
				name TEXT NOT NULL,
				created_at TIMESTAMP NOT NULL
			);
			CREATE TABLE meta_order_joined_articles (
				id INTEGER PRIMARY KEY,
				name TEXT NOT NULL,
				author_id INTEGER NOT NULL,
				created_at TIMESTAMP NOT NULL
			);
		`)
		require.NoError(t, err)
		_, err = database.Exec(`INSERT INTO meta_order_joined_authors (id, name, created_at) VALUES (1, 'Alice', ?), (2, 'Bob', ?)`, t2, t1)
		require.NoError(t, err)
		_, err = database.Exec(`INSERT INTO meta_order_joined_articles (id, name, author_id, created_at) VALUES (1, 'AlphaB', 1, ?), (2, 'AlphaA', 1, ?), (3, 'Beta', 2, ?)`, t1, t1, t2)
		require.NoError(t, err)

		runExec(t, database)
	})

	t.Run("postgres execution", func(t *testing.T) {
		sqlDB := testutils.SetupTestDB(t)
		pg := &db.DB{DB: sqlDB, Driver: "postgres"}
		_, err := pg.Exec(`
			DROP TABLE IF EXISTS meta_order_joined_articles CASCADE;
			DROP TABLE IF EXISTS meta_order_joined_authors CASCADE;
			CREATE TABLE meta_order_joined_authors (
				id BIGINT PRIMARY KEY,
				name TEXT NOT NULL,
				created_at TIMESTAMPTZ NOT NULL
			);
			CREATE TABLE meta_order_joined_articles (
				id BIGINT PRIMARY KEY,
				name TEXT NOT NULL,
				author_id BIGINT NOT NULL REFERENCES meta_order_joined_authors(id),
				created_at TIMESTAMPTZ NOT NULL
			);
		`)
		require.NoError(t, err)
		t.Cleanup(func() {
			_, _ = pg.Exec(`DROP TABLE IF EXISTS meta_order_joined_articles CASCADE; DROP TABLE IF EXISTS meta_order_joined_authors CASCADE;`)
			_ = sqlDB.Close()
		})

		_, err = pg.Exec(`INSERT INTO meta_order_joined_authors (id, name, created_at) VALUES (1, 'Alice', $1), (2, 'Bob', $2)`, t2, t1)
		require.NoError(t, err)
		_, err = pg.Exec(`INSERT INTO meta_order_joined_articles (id, name, author_id, created_at) VALUES (1, 'AlphaB', 1, $1), (2, 'AlphaA', 1, $1), (3, 'Beta', 2, $2)`, t1, t2)
		require.NoError(t, err)

		runExec(t, pg)
	})
}
