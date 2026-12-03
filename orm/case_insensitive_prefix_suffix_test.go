package orm

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/gosaz-dev/gosaz/db"
	"github.com/gosaz-dev/gosaz/db/dialect"
	"github.com/gosaz-dev/gosaz/internal/testutils"
	"github.com/gosaz-dev/gosaz/schema"
	_ "github.com/mattn/go-sqlite3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type ciLookupModel struct {
	schema.BaseSchema
	ID   int64  `db:"id"`
	Name string `db:"name"`
}

func (ciLookupModel) Meta() schema.Meta {
	return schema.Meta{TableName: "ci_lookup_items"}
}

func (ciLookupModel) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.StringField("name", schema.Required()),
	}
}

func TestCaseInsensitivePrefixSuffix_SQLParity(t *testing.T) {
	dialects := []struct {
		name string
		d    dialect.Dialect
	}{
		{name: "sqlite", d: dialect.NewSQLiteDialect()},
		{name: "postgres", d: dialect.NewPostgreSQLDialect()},
	}

	for _, tc := range dialects {
		t.Run(tc.name, func(t *testing.T) {
			nameField := NewField[string]("name", "")
			nameRef := F("name")

			// IStartsWith parity with Where(OpIStartsWith)
			bWhere := NewSQLBuilderWithDialect(tc.d)
			wantSQL, wantArgs, err := Where("name", OpIStartsWith, "AB").ToSQL(bWhere)
			require.NoError(t, err)

			bField := NewSQLBuilderWithDialect(tc.d)
			gotFieldSQL, gotFieldArgs, err := nameField.IStartsWith("AB").ToSQL(bField)
			require.NoError(t, err)
			assert.Equal(t, wantSQL, gotFieldSQL)
			assert.Equal(t, wantArgs, gotFieldArgs)

			bRef := NewSQLBuilderWithDialect(tc.d)
			gotRefSQL, gotRefArgs, err := nameRef.IStartsWith("AB").ToSQL(bRef)
			require.NoError(t, err)
			assert.Equal(t, wantSQL, gotRefSQL)
			assert.Equal(t, wantArgs, gotRefArgs)

			// IEndsWith parity with Where(OpIEndsWith)
			bWhereEnd := NewSQLBuilderWithDialect(tc.d)
			wantEndSQL, wantEndArgs, err := Where("name", OpIEndsWith, "BC").ToSQL(bWhereEnd)
			require.NoError(t, err)

			bFieldEnd := NewSQLBuilderWithDialect(tc.d)
			gotFieldEndSQL, gotFieldEndArgs, err := nameField.IEndsWith("BC").ToSQL(bFieldEnd)
			require.NoError(t, err)
			assert.Equal(t, wantEndSQL, gotFieldEndSQL)
			assert.Equal(t, wantEndArgs, gotFieldEndArgs)

			bRefEnd := NewSQLBuilderWithDialect(tc.d)
			gotRefEndSQL, gotRefEndArgs, err := nameRef.IEndsWith("BC").ToSQL(bRefEnd)
			require.NoError(t, err)
			assert.Equal(t, wantEndSQL, gotRefEndSQL)
			assert.Equal(t, wantEndArgs, gotRefEndArgs)
		})
	}

	t.Run("FieldExpr IStartsWith and IEndsWith match NewFieldQueryExpr", func(t *testing.T) {
		fe := NewFieldExpr[string]("name", "")

		wantStartSQL, wantStartArgs, wantStartNext := NewFieldQueryExpr("name", OpIStartsWith, "AB").ToSQL(1)
		gotStartSQL, gotStartArgs, gotStartNext := fe.IStartsWith("AB").ToSQL(1)
		assert.Equal(t, wantStartSQL, gotStartSQL)
		assert.Equal(t, wantStartArgs, gotStartArgs)
		assert.Equal(t, wantStartNext, gotStartNext)

		wantEndSQL, wantEndArgs, wantEndNext := NewFieldQueryExpr("name", OpIEndsWith, "BC").ToSQL(1)
		gotEndSQL, gotEndArgs, gotEndNext := fe.IEndsWith("BC").ToSQL(1)
		assert.Equal(t, wantEndSQL, gotEndSQL)
		assert.Equal(t, wantEndArgs, gotEndArgs)
		assert.Equal(t, wantEndNext, gotEndNext)
	})
}

func TestCaseInsensitivePrefixSuffix_Execution(t *testing.T) {
	run := func(t *testing.T, database *db.DB, table string) {
		ctx := context.Background()
		qs, err := NewQuerySet[ciLookupModel](table)
		require.NoError(t, err)
		qs = qs.SetDB(database)

		nameField := NewField[string]("name", table)
		nameRef := F("name")
		nameExpr := NewFieldExpr[string]("name", table)

		t.Run("Field.IStartsWith matches case-insensitively", func(t *testing.T) {
			rows, err := qs.Filter(nameField.IStartsWith("AB")).OrderBy("name").All(ctx)
			require.NoError(t, err)
			require.Len(t, rows, 2)
			assert.ElementsMatch(t, []string{"AbX", "abc"}, []string{rows[0].Name, rows[1].Name})
		})

		t.Run("Field.IEndsWith matches case-insensitively", func(t *testing.T) {
			rows, err := qs.Filter(nameField.IEndsWith("BC")).OrderBy("name").All(ctx)
			require.NoError(t, err)
			require.Len(t, rows, 2)
			assert.ElementsMatch(t, []string{"abc", "xBc"}, []string{rows[0].Name, rows[1].Name})
		})

		t.Run("FieldRef.IStartsWith matches case-insensitively", func(t *testing.T) {
			rows, err := qs.Filter(nameRef.IStartsWith("AB")).OrderBy("name").All(ctx)
			require.NoError(t, err)
			require.Len(t, rows, 2)
			assert.ElementsMatch(t, []string{"AbX", "abc"}, []string{rows[0].Name, rows[1].Name})
		})

		t.Run("FieldRef.IEndsWith matches case-insensitively", func(t *testing.T) {
			rows, err := qs.Filter(nameRef.IEndsWith("BC")).OrderBy("name").All(ctx)
			require.NoError(t, err)
			require.Len(t, rows, 2)
			assert.ElementsMatch(t, []string{"abc", "xBc"}, []string{rows[0].Name, rows[1].Name})
		})

		t.Run("FieldExpr.IStartsWith and IEndsWith execute via adapter", func(t *testing.T) {
			rowsStart, err := qs.Filter(newQueryExprAdapter(nameExpr.IStartsWith("AB"))).OrderBy("name").All(ctx)
			require.NoError(t, err)
			require.Len(t, rowsStart, 2)
			assert.ElementsMatch(t, []string{"AbX", "abc"}, []string{rowsStart[0].Name, rowsStart[1].Name})

			rowsEnd, err := qs.Filter(newQueryExprAdapter(nameExpr.IEndsWith("BC"))).OrderBy("name").All(ctx)
			require.NoError(t, err)
			require.Len(t, rowsEnd, 2)
			assert.ElementsMatch(t, []string{"abc", "xBc"}, []string{rowsEnd[0].Name, rowsEnd[1].Name})
		})
	}

	t.Run("sqlite", func(t *testing.T) {
		database, err := db.NewDBWithDriver("sqlite3", ":memory:", db.WithMaxOpenConns(1))
		require.NoError(t, err)
		t.Cleanup(func() { _ = database.Close() })

		_, err = database.Exec(`
			CREATE TABLE ci_lookup_items (
				id INTEGER PRIMARY KEY AUTOINCREMENT,
				name TEXT NOT NULL
			);
			INSERT INTO ci_lookup_items (name) VALUES ('abc'), ('AbX'), ('xBc'), ('def');
		`)
		require.NoError(t, err)
		run(t, database, "ci_lookup_items")
	})

	t.Run("postgres", func(t *testing.T) {
		sqlDB := testutils.SetupTestDB(t)
		pg := &db.DB{DB: sqlDB, Driver: "postgres"}
		table := fmt.Sprintf("ci_lookup_items_%d", time.Now().UnixNano())
		escaped := EscapeIdentifier(table)

		_, err := pg.Exec(fmt.Sprintf(`
			CREATE TABLE %s (
				id SERIAL PRIMARY KEY,
				name TEXT NOT NULL
			);
			INSERT INTO %s (name) VALUES ('abc'), ('AbX'), ('xBc'), ('def');
		`, escaped, escaped))
		require.NoError(t, err)
		t.Cleanup(func() {
			_, _ = pg.Exec(`DROP TABLE IF EXISTS ` + escaped)
			_ = sqlDB.Close()
		})
		run(t, pg, table)
	})
}
