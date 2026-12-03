package orm

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/gosaz-dev/gosaz/db"
	"github.com/gosaz-dev/gosaz/internal/testutils"
	"github.com/gosaz-dev/gosaz/schema"
	_ "github.com/mattn/go-sqlite3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type deferTestArticle struct {
	schema.BaseSchema
	ID      int64  `db:"id"`
	Title   string `db:"title"`
	Summary string `db:"summary"`
	Body    string `db:"body"`
	Score   int64  `db:"score"`
}

func (deferTestArticle) Meta() schema.Meta {
	return schema.Meta{TableName: "defer_test_articles"}
}

func (deferTestArticle) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.StringField("title", schema.Required()),
		schema.StringField("summary"),
		schema.StringField("body"),
		schema.Int64Field("score"),
	}
}

type deferTestBackend struct {
	database *db.DB
	table    string
}

func forEachDeferTestBackend(t *testing.T, fn func(t *testing.T, backend deferTestBackend)) {
	t.Run("sqlite", func(t *testing.T) {
		database, err := db.NewDBWithDriver("sqlite3", ":memory:", db.WithMaxOpenConns(1))
		require.NoError(t, err)
		t.Cleanup(func() { _ = database.Close() })

		_, err = database.Exec(`
			CREATE TABLE defer_test_articles (
				id INTEGER PRIMARY KEY AUTOINCREMENT,
				title TEXT NOT NULL,
				summary TEXT NOT NULL DEFAULT '',
				body TEXT NOT NULL DEFAULT '',
				score INTEGER NOT NULL DEFAULT 0
			)
		`)
		require.NoError(t, err)

		_, err = database.Exec(`
			INSERT INTO defer_test_articles (title, summary, body, score) VALUES
			('Alpha', 'short alpha', 'very long alpha body', 10),
			('Beta', 'short beta', 'very long beta body', 30),
			('Gamma', 'short gamma', 'very long gamma body', 20)
		`)
		require.NoError(t, err)

		fn(t, deferTestBackend{database: database, table: "defer_test_articles"})
	})

	t.Run("postgres", func(t *testing.T) {
		sqlDB := testutils.SetupTestDB(t)
		pg := &db.DB{DB: sqlDB, Driver: "postgres"}
		table := fmt.Sprintf("defer_test_articles_%d", time.Now().UnixNano())
		escaped := EscapeIdentifier(table)

		_, err := pg.Exec(fmt.Sprintf(`
			CREATE TABLE %s (
				id SERIAL PRIMARY KEY,
				title TEXT NOT NULL,
				summary TEXT NOT NULL DEFAULT '',
				body TEXT NOT NULL DEFAULT '',
				score BIGINT NOT NULL DEFAULT 0
			)
		`, escaped))
		require.NoError(t, err)
		t.Cleanup(func() {
			_, _ = pg.Exec(`DROP TABLE IF EXISTS ` + escaped)
			_ = sqlDB.Close()
		})

		_, err = pg.Exec(fmt.Sprintf(`
			INSERT INTO %s (title, summary, body, score) VALUES
			('Alpha', 'short alpha', 'very long alpha body', 10),
			('Beta', 'short beta', 'very long beta body', 30),
			('Gamma', 'short gamma', 'very long gamma body', 20)
		`, escaped))
		require.NoError(t, err)

		fn(t, deferTestBackend{database: pg, table: table})
	})
}

func TestQuerySet_Defer_SQLGeneration(t *testing.T) {
	qs, err := NewQuerySet[deferTestArticle]("defer_test_articles")
	require.NoError(t, err)

	t.Run("excludes deferred column and includes non-deferred columns", func(t *testing.T) {
		deferred := qs.Defer("body").(*BaseQuerySet[deferTestArticle])
		sqlStr, _, err := deferred.buildSQL()
		require.NoError(t, err)

		assert.Contains(t, sqlStr, `"id"`)
		assert.Contains(t, sqlStr, `"title"`)
		assert.Contains(t, sqlStr, `"summary"`)
		assert.Contains(t, sqlStr, `"score"`)
		assert.NotContains(t, sqlStr, `"body"`)
		assert.NotContains(t, sqlStr, "SELECT *")
	})

	t.Run("accepts typed Field expression", func(t *testing.T) {
		bodyField := NewField[string]("body", "defer_test_articles")
		deferred := qs.Defer(bodyField).(*BaseQuerySet[deferTestArticle])
		sqlStr, _, err := deferred.buildSQL()
		require.NoError(t, err)

		assert.NotContains(t, sqlStr, `"body"`)
		assert.Contains(t, sqlStr, `"title"`)
	})

	t.Run("never defers primary key", func(t *testing.T) {
		deferred := qs.Defer("id", "body").(*BaseQuerySet[deferTestArticle])
		sqlStr, _, err := deferred.buildSQL()
		require.NoError(t, err)

		assert.Contains(t, sqlStr, `"id"`)
		assert.Contains(t, sqlStr, `"title"`)
		assert.NotContains(t, sqlStr, `"body"`)
	})

	t.Run("table-qualifies columns when path joins exist", func(t *testing.T) {
		_, err := GetModelSchema[TestCompany]()
		require.NoError(t, err)
		customerQS, err := NewQuerySet[TestCustomer]("customers")
		require.NoError(t, err)

		deferred := customerQS.
			Filter(Where("company__name", OpEquals, "Acme")).
			Defer("credit").(*BaseQuerySet[TestCustomer])
		sqlStr, _, err := deferred.buildSQL()
		require.NoError(t, err)

		assert.Contains(t, sqlStr, `"customers"."id"`)
		assert.Contains(t, sqlStr, `"customers"."name"`)
		assert.Contains(t, sqlStr, `"customers"."company_id"`)
		assert.NotContains(t, sqlStr, `"credit"`)
	})

	t.Run("only takes precedence over defer", func(t *testing.T) {
		combined := qs.Defer("body").Only("id", "title").(*BaseQuerySet[deferTestArticle])
		sqlStr, _, err := combined.buildSQL()
		require.NoError(t, err)

		assert.Equal(t, `SELECT "id", "title" FROM "defer_test_articles"`, sqlStr)
	})
}

func TestQuerySet_Defer_Execution(t *testing.T) {
	forEachDeferTestBackend(t, func(t *testing.T, backend deferTestBackend) {
		ctx := context.Background()

		t.Run("deferred field is zero while other fields and PK are populated", func(t *testing.T) {
			qs, err := NewQuerySet[deferTestArticle](backend.table)
			require.NoError(t, err)
			qs = qs.SetDB(backend.database)

			rows, err := qs.Defer("body").OrderBy("id").All(ctx)
			require.NoError(t, err)
			require.Len(t, rows, 3)

			assert.Greater(t, rows[0].ID, int64(0))
			assert.Equal(t, "Alpha", rows[0].Title)
			assert.Equal(t, "short alpha", rows[0].Summary)
			assert.Equal(t, "", rows[0].Body)
			assert.Equal(t, int64(10), rows[0].Score)
		})

		t.Run("attempting to defer primary key still populates PK", func(t *testing.T) {
			qs, err := NewQuerySet[deferTestArticle](backend.table)
			require.NoError(t, err)
			qs = qs.SetDB(backend.database)

			rows, err := qs.Defer("id", "body").OrderBy("id").All(ctx)
			require.NoError(t, err)
			require.Len(t, rows, 3)

			for _, row := range rows {
				assert.Greater(t, row.ID, int64(0))
				assert.Equal(t, "", row.Body)
				assert.NotEmpty(t, row.Title)
			}
		})

		t.Run("Defer combined with Filter and OrderBy", func(t *testing.T) {
			qs, err := NewQuerySet[deferTestArticle](backend.table)
			require.NoError(t, err)
			qs = qs.SetDB(backend.database)

			scoreField := NewField[int64]("score", backend.table)
			rows, err := qs.
				Defer("body", "summary").
				Filter(scoreField.Gte(20)).
				OrderBy("-score").
				All(ctx)
			require.NoError(t, err)
			require.Len(t, rows, 2)

			assert.Equal(t, "Beta", rows[0].Title)
			assert.Equal(t, int64(30), rows[0].Score)
			assert.Equal(t, "", rows[0].Summary)
			assert.Equal(t, "", rows[0].Body)
			assert.Greater(t, rows[0].ID, int64(0))

			assert.Equal(t, "Gamma", rows[1].Title)
			assert.Equal(t, int64(20), rows[1].Score)
			assert.Equal(t, "", rows[1].Summary)
			assert.Equal(t, "", rows[1].Body)
		})

		t.Run("unknown field errors like Only", func(t *testing.T) {
			qs, err := NewQuerySet[deferTestArticle](backend.table)
			require.NoError(t, err)
			qs = qs.SetDB(backend.database)

			_, onlyErr := qs.Only("nonexistent_column").All(ctx)
			require.Error(t, onlyErr)

			_, deferErr := qs.Defer("nonexistent_column").All(ctx)
			require.Error(t, deferErr)
		})
	})
}

type deferRelatedAuthor struct {
	schema.BaseSchema
	ID        int64     `db:"id"`
	Name      string    `db:"name"`
	CreatedAt time.Time `db:"created_at"`
}

func (deferRelatedAuthor) Meta() schema.Meta {
	return schema.Meta{TableName: "defer_related_authors"}
}

func (deferRelatedAuthor) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.StringField("name", schema.Required()),
		schema.TimeField("created_at"),
	}
}

type deferRelatedPost struct {
	schema.BaseSchema
	ID        int64               `db:"id"`
	Title     string              `db:"title"`
	Content   string              `db:"content"`
	AuthorID  int64               `db:"author_id"`
	Author    *deferRelatedAuthor `db:"author"`
	CreatedAt time.Time           `db:"created_at"`
}

func (deferRelatedPost) Meta() schema.Meta {
	return schema.Meta{TableName: "defer_related_posts"}
}

func (deferRelatedPost) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.StringField("title", schema.Required()),
		schema.StringField("content"),
		schema.Int64Field("author_id"),
		schema.TimeField("created_at"),
	}
}

func (deferRelatedPost) Relations() []schema.Relation {
	return []schema.Relation{
		schema.ForeignKeyField("Author", "deferRelatedAuthor"),
	}
}

func TestQuerySet_SelectRelated_DeferAndOnly_SQL(t *testing.T) {
	_, err := GetModelSchema[deferRelatedAuthor]()
	require.NoError(t, err)
	qs, err := NewQuerySet[deferRelatedPost]("defer_related_posts")
	require.NoError(t, err)

	t.Run("SelectRelated with Defer qualifies base columns", func(t *testing.T) {
		sqlStr, _, err := qs.SelectRelated("Author").Defer("content").(*BaseQuerySet[deferRelatedPost]).buildSQL()
		require.NoError(t, err)

		assert.Contains(t, sqlStr, `"defer_related_posts"."id"`)
		assert.Contains(t, sqlStr, `"defer_related_posts"."title"`)
		assert.Contains(t, sqlStr, `"defer_related_posts"."author_id"`)
		assert.Contains(t, sqlStr, `"defer_related_posts"."created_at"`)
		assert.NotContains(t, sqlStr, `"defer_related_posts"."content"`)
		assert.Contains(t, sqlStr, `"Author"."id" AS "Author__id"`)
		assert.Contains(t, sqlStr, `"Author"."name" AS "Author__name"`)
	})

	t.Run("SelectRelated with Only qualifies base columns", func(t *testing.T) {
		sqlStr, _, err := qs.SelectRelated("Author").Only("id", "title").(*BaseQuerySet[deferRelatedPost]).buildSQL()
		require.NoError(t, err)

		selectPart, _, _ := strings.Cut(sqlStr, " FROM ")
		assert.Contains(t, selectPart, `SELECT "defer_related_posts"."id", "defer_related_posts"."title", "Author"."id"`)
		assert.NotContains(t, selectPart, `"defer_related_posts"."content"`)
		assert.NotContains(t, selectPart, `"defer_related_posts"."author_id"`)
		assert.NotContains(t, selectPart, `"defer_related_posts"."created_at"`)
	})

	t.Run("SelectRelated alone qualifies base star", func(t *testing.T) {
		sqlStr, _, err := qs.SelectRelated("Author").(*BaseQuerySet[deferRelatedPost]).buildSQL()
		require.NoError(t, err)

		assert.Contains(t, sqlStr, `SELECT "defer_related_posts".*, "Author"."id"`)
	})
}

func TestQuerySet_SelectRelated_DeferAndOnly_Execution(t *testing.T) {
	run := func(t *testing.T, database *db.DB) {
		ctx := context.Background()
		_, err := GetModelSchema[deferRelatedAuthor]()
		require.NoError(t, err)
		qs, err := NewQuerySet[deferRelatedPost]("defer_related_posts")
		require.NoError(t, err)
		qs = qs.SetDB(database)

		t.Run("SelectRelated + Defer avoids ambiguous columns", func(t *testing.T) {
			rows, err := qs.SelectRelated("Author").Defer("content").OrderBy("id").All(ctx)
			require.NoError(t, err)
			require.Len(t, rows, 2)

			assert.Equal(t, int64(1), rows[0].ID)
			assert.Equal(t, "First Post", rows[0].Title)
			assert.Equal(t, "", rows[0].Content)
			require.NotNil(t, rows[0].Author)
			assert.Equal(t, "Alice", rows[0].Author.Name)
			assert.Equal(t, int64(10), rows[0].Author.ID)

			assert.Equal(t, int64(2), rows[1].ID)
			assert.Equal(t, "Second Post", rows[1].Title)
			assert.Equal(t, "", rows[1].Content)
			require.NotNil(t, rows[1].Author)
			assert.Equal(t, "Bob", rows[1].Author.Name)
			assert.Equal(t, int64(20), rows[1].Author.ID)
		})

		t.Run("SelectRelated + Only avoids ambiguous columns", func(t *testing.T) {
			rows, err := qs.SelectRelated("Author").Only("id", "title").OrderBy("id").All(ctx)
			require.NoError(t, err)
			require.Len(t, rows, 2)

			assert.Equal(t, int64(1), rows[0].ID)
			assert.Equal(t, "First Post", rows[0].Title)
			assert.Equal(t, "", rows[0].Content)
			assert.Equal(t, int64(0), rows[0].AuthorID)
			require.NotNil(t, rows[0].Author)
			assert.Equal(t, "Alice", rows[0].Author.Name)
			assert.Equal(t, int64(10), rows[0].Author.ID)
		})
	}

	now := time.Date(2025, 1, 2, 3, 4, 5, 0, time.UTC)

	t.Run("sqlite", func(t *testing.T) {
		database, err := db.NewDBWithDriver("sqlite3", ":memory:", db.WithMaxOpenConns(1))
		require.NoError(t, err)
		t.Cleanup(func() { _ = database.Close() })

		_, err = database.Exec(`
			CREATE TABLE defer_related_authors (
				id INTEGER PRIMARY KEY,
				name TEXT NOT NULL,
				created_at TIMESTAMP NOT NULL
			);
			CREATE TABLE defer_related_posts (
				id INTEGER PRIMARY KEY,
				title TEXT NOT NULL,
				content TEXT NOT NULL,
				author_id INTEGER NOT NULL,
				created_at TIMESTAMP NOT NULL
			);
		`)
		require.NoError(t, err)
		_, err = database.Exec(`INSERT INTO defer_related_authors (id, name, created_at) VALUES (10, 'Alice', ?), (20, 'Bob', ?)`, now, now)
		require.NoError(t, err)
		_, err = database.Exec(`INSERT INTO defer_related_posts (id, title, content, author_id, created_at) VALUES (1, 'First Post', 'Secret Body 1', 10, ?), (2, 'Second Post', 'Secret Body 2', 20, ?)`, now, now)
		require.NoError(t, err)

		run(t, database)
	})

	t.Run("postgres", func(t *testing.T) {
		sqlDB := testutils.SetupTestDB(t)
		pg := &db.DB{DB: sqlDB, Driver: "postgres"}
		_, err := pg.Exec(`
			DROP TABLE IF EXISTS defer_related_posts CASCADE;
			DROP TABLE IF EXISTS defer_related_authors CASCADE;
			CREATE TABLE defer_related_authors (
				id BIGINT PRIMARY KEY,
				name TEXT NOT NULL,
				created_at TIMESTAMPTZ NOT NULL
			);
			CREATE TABLE defer_related_posts (
				id BIGINT PRIMARY KEY,
				title TEXT NOT NULL,
				content TEXT NOT NULL,
				author_id BIGINT NOT NULL REFERENCES defer_related_authors(id),
				created_at TIMESTAMPTZ NOT NULL
			);
		`)
		require.NoError(t, err)
		t.Cleanup(func() {
			_, _ = pg.Exec(`DROP TABLE IF EXISTS defer_related_posts CASCADE; DROP TABLE IF EXISTS defer_related_authors CASCADE;`)
			_ = sqlDB.Close()
		})

		_, err = pg.Exec(`INSERT INTO defer_related_authors (id, name, created_at) VALUES (10, 'Alice', $1), (20, 'Bob', $1)`, now)
		require.NoError(t, err)
		_, err = pg.Exec(`INSERT INTO defer_related_posts (id, title, content, author_id, created_at) VALUES (1, 'First Post', 'Secret Body 1', 10, $1), (2, 'Second Post', 'Secret Body 2', 20, $1)`, now)
		require.NoError(t, err)

		run(t, pg)
	})
}
