package sqlfile

import (
	"slices"
	"strings"
	"testing"
)

func TestSplitStatements(t *testing.T) {
	tests := []struct {
		name string
		sql  string
		want []string
	}{
		{
			name: "transactions",
			sql:  "BEGIN ISOLATION LEVEL SERIALIZABLE; SELECT 1; COMMIT;",
			want: []string{"BEGIN ISOLATION LEVEL SERIALIZABLE", "SELECT 1", "COMMIT"},
		},
		{
			name: "standard and escape strings",
			sql:  `SELECT 'C:\', 'it''s;a', E'a\\\'b;c', e'd\';e'; SELECT 2;`,
			want: []string{`SELECT 'C:\', 'it''s;a', E'a\\\'b;c', e'd\';e'`, "SELECT 2"},
		},
		{
			name: "quoted identifiers",
			sql:  `SELECT "a;""b", ` + "`a;b`" + `; SELECT 2;`,
			want: []string{`SELECT "a;""b", ` + "`a;b`", "SELECT 2"},
		},
		{
			name: "dollar quotes and parameters",
			sql:  "SELECT $$a;b$$, $tag$a;$$;b$tag$, $1, col$tag$, $ñ$a;b$ñ$; DO $$BEGIN PERFORM 1; END$$;",
			want: []string{"SELECT $$a;b$$, $tag$a;$$;b$tag$, $1, col$tag$, $ñ$a;b$ñ$", "DO $$BEGIN PERFORM 1; END$$"},
		},
		{
			name: "nested and line comments",
			sql:  "-- lead;\r\nSELECT 1 /* outer /* inner */ ; */; SELECT 2; -- tail;",
			want: []string{"SELECT 1 /* outer /* inner */ ; */", "SELECT 2"},
		},
		{
			name: "empty and comment-only statements",
			sql:  " ; /* nothing to execute */ ; -- nothing else",
		},
		{
			name: "SQLite trigger with nested case and keyword identifier",
			sql: "CREATE TEMP TRIGGER t AFTER UPDATE ON src WHEN new.begin > 0 BEGIN\n" +
				"INSERT INTO log VALUES (CASE WHEN new.ok THEN CASE WHEN new.n > 0 THEN 1 ELSE 2 END ELSE 0 END);\n" +
				"INSERT INTO log SELECT CASE WHEN x > 0 THEN x ELSE 0 END AS end FROM src;\nEND; CREATE TABLE next (id INT);",
			want: []string{
				"CREATE TEMP TRIGGER t AFTER UPDATE ON src WHEN new.begin > 0 BEGIN\n" +
					"INSERT INTO log VALUES (CASE WHEN new.ok THEN CASE WHEN new.n > 0 THEN 1 ELSE 2 END ELSE 0 END);\n" +
					"INSERT INTO log SELECT CASE WHEN x > 0 THEN x ELSE 0 END AS end FROM src;\nEND",
				"CREATE TABLE next (id INT)",
			},
		},
		{
			name: "PostgreSQL atomic function body",
			sql:  "CREATE FUNCTION f(x int) RETURNS int LANGUAGE SQL\nBEGIN /* body */ ATOMIC\nSELECT CASE WHEN x > 0 THEN x ELSE 0 END;\nEND; SELECT f(1);",
			want: []string{"CREATE FUNCTION f(x int) RETURNS int LANGUAGE SQL\nBEGIN /* body */ ATOMIC\nSELECT CASE WHEN x > 0 THEN x ELSE 0 END;\nEND", "SELECT f(1)"},
		},
		{
			name: "atomic block and ordinary adjacent identifiers",
			sql:  "BEGIN ATOMIC SELECT 1; END; SELECT begin atomic FROM t; SELECT 2;",
			want: []string{"BEGIN ATOMIC SELECT 1; END", "SELECT begin atomic FROM t", "SELECT 2"},
		},
		{
			name: "statement without terminator",
			sql:  " SELECT 1 ",
			want: []string{"SELECT 1"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := SplitStatements(tt.sql)
			if err != nil || !slices.Equal(got, tt.want) {
				t.Fatalf("SplitStatements() = %#v, %v; want %#v", got, err, tt.want)
			}
		})
	}
}

func TestSplitStatementsLexicalErrors(t *testing.T) {
	for sql, want := range map[string]string{
		"SELECT 'unclosed":       "unclosed quote",
		"SELECT \"unclosed":      "unclosed quote",
		`SELECT E'ending\`:       "unclosed quote",
		"SELECT $tag$unclosed":   "unclosed dollar-quoted string",
		"SELECT /* /* */":        "unclosed block comment",
		"BEGIN ATOMIC SELECT 1;": "unclosed BEGIN",
		"SELECT CASE WHEN 1":     "unclosed CASE",
	} {
		t.Run(sql, func(t *testing.T) {
			if _, err := SplitStatements(sql); err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("got error %v; want %q", err, want)
			}
		})
	}
}

func TestContainsTxControl(t *testing.T) {
	for _, stmt := range []string{
		"BEGIN ISOLATION LEVEL SERIALIZABLE", "start /* mode */ transaction", "COMMIT", "END", "ROLLBACK TO point", "ABORT", "PREPARE TRANSACTION 'tx1'",
	} {
		if got, ok := ContainsTxControl([]string{"SELECT 1", stmt, "COMMIT"}); !ok || got != stmt {
			t.Errorf("ContainsTxControl() = %q, %t; want %q, true", got, ok, stmt)
		}
	}
	stmts, err := SplitStatements("BEGIN ATOMIC SELECT 1; END; DO $$ BEGIN END $$; CREATE TRIGGER t AFTER INSERT ON a BEGIN SELECT 1; END;")
	if err != nil {
		t.Fatal(err)
	}
	stmts = append(stmts, "SELECT \"COMMIT\"", "BEGINNING", "START SOMETHING")
	if got, ok := ContainsTxControl(stmts); ok {
		t.Fatalf("unexpected transaction control match %q", got)
	}
}

func TestContainsNonTxDDL(t *testing.T) {
	for _, stmt := range []string{
		"CREATE INDEX CONCURRENTLY idx ON t (a)", "DROP INDEX CONCURRENTLY IF EXISTS idx",
		"CREATE UNIQUE INDEX /* options */ concurrently idx ON t (a)", "REINDEX TABLE CONCURRENTLY t",
		"REINDEX (VERBOSE) INDEX CONCURRENTLY idx", "REINDEX (VERBOSE, CONCURRENTLY ON) INDEX idx",
		"REINDEX (CONCURRENTLY) INDEX idx", "REINDEX (CONCURRENTLY 'true') INDEX idx", "  -- setting\nALTER SYSTEM SET work_mem = '1MB';",
		"VACUUM (ANALYZE) t", "CREATE DATABASE app", "DROP DATABASE app",
	} {
		if got, ok := ContainsNonTxDDL([]string{"SELECT 1", stmt}); !ok || got != stmt {
			t.Errorf("ContainsNonTxDDL() = %q, %t; want %q, true", got, ok, stmt)
		}
	}
	if got, ok := ContainsNonTxDDL([]string{
		`CREATE INDEX "CONCURRENTLY" ON t (a)`, "REINDEX TABLE public.concurrently", "REINDEX INDEX idx /* CONCURRENTLY */",
		"REINDEX (CONCURRENTLY FALSE) INDEX idx", "REINDEX (TABLESPACE concurrently) INDEX idx",
		"SELECT 'VACUUM'", "VACUUMED", "CREATE TABLE t (x text DEFAULT 'CREATE DATABASE')",
	}); ok {
		t.Fatalf("unexpected nontransactional DDL match %q", got)
	}
}
