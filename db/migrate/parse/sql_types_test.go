package parse

import (
	"fmt"
	"testing"

	"github.com/gosaz-dev/gosaz/codegen"
	"github.com/gosaz-dev/gosaz/db/migrate/core"
)

func TestColumnTypeExpressionsParseAcrossDDL(t *testing.T) {
	types := []struct {
		name string
		sql  string
		want string
	}{
		{name: "schema qualified", sql: "public.citext", want: "PUBLIC.CITEXT"},
		{name: "quoted schema qualified", sql: `"public"."citext"`, want: `"public"."citext"`},
		{name: "qualified with modifier", sql: "extensions.vector(1536)", want: "EXTENSIONS.VECTOR(1536)"},
		{name: "quoted type", sql: `"citext"`, want: `"citext"`},
		{name: "mixed case quoted type", sql: `"MyType"`, want: `"MyType"`},
		{name: "timestamp precision with zone", sql: "timestamp(3) with time zone", want: "TIMESTAMP(3) WITH TIME ZONE"},
		{name: "time precision without zone", sql: "time(6) without time zone", want: "TIME(6) WITHOUT TIME ZONE"},
		{name: "uppercase timestamp precision", sql: "TIMESTAMP(3) WITH TIME ZONE", want: "TIMESTAMP(3) WITH TIME ZONE"},
		{name: "double precision", sql: "double precision", want: "DOUBLE PRECISION"},
		{name: "character varying", sql: "character varying(255)", want: "CHARACTER VARYING(255)"},
		{name: "bit varying", sql: "bit varying(8)", want: "BIT VARYING(8)"},
		{name: "numeric modifier", sql: "numeric(10, 2)", want: "NUMERIC(10,2)"},
		{name: "varchar modifier", sql: "varchar(255)", want: "VARCHAR(255)"},
		{name: "simple array", sql: "text[]", want: "TEXT[]"},
		{name: "sized array", sql: "integer[3][]", want: "INTEGER[3][]"},
		{name: "qualified array", sql: "public.citext[]", want: "PUBLIC.CITEXT[]"},
		{name: "modified array", sql: "varchar(20)[]", want: "VARCHAR(20)[]"},
	}

	for _, tc := range types {
		t.Run(tc.name, func(t *testing.T) {
			create := fmt.Sprintf("CREATE TABLE things (value %s NOT NULL DEFAULT 'x' UNIQUE);", tc.sql)
			changes, err := NewSQLParser().ParseUpSQL(create)
			if err != nil {
				t.Fatal(err)
			}
			if len(changes) != 1 {
				t.Fatalf("CREATE TABLE changes = %d, want 1", len(changes))
			}
			created, ok := changes[0].(*core.CreateTable)
			if !ok || len(created.Table.Fields) != 1 {
				t.Fatalf("CREATE TABLE did not record one field: %#v", changes)
			}
			assertParsedTypeAndConstraints(t, created.Table.Fields[0], tc.want)

			add := fmt.Sprintf("ALTER TABLE things ADD COLUMN value %s NOT NULL DEFAULT 'x' UNIQUE;", tc.sql)
			changes, err = NewSQLParser().ParseUpSQL(add)
			if err != nil {
				t.Fatal(err)
			}
			if len(changes) != 1 {
				t.Fatalf("ADD COLUMN changes = %d, want 1", len(changes))
			}
			added, ok := changes[0].(*core.AddColumn)
			if !ok {
				t.Fatalf("ADD COLUMN change = %T, want *core.AddColumn", changes[0])
			}
			assertParsedTypeAndConstraints(t, added.Column, tc.want)

			alter := fmt.Sprintf("ALTER TABLE things ALTER COLUMN value TYPE %s;", tc.sql)
			changes, err = NewSQLParser().ParseUpSQL(alter)
			if err != nil {
				t.Fatal(err)
			}
			if len(changes) != 1 {
				t.Fatalf("ALTER COLUMN changes = %d, want 1", len(changes))
			}
			changed, ok := changes[0].(*core.AlterColumn)
			if !ok || changed.NewType == nil {
				t.Fatalf("ALTER COLUMN change = %#v, want type change", changes[0])
			}
			if got := changed.NewType.Options[SQLTypeOption]; got != tc.want {
				t.Errorf("ALTER COLUMN sql_type = %#v, want %q", got, tc.want)
			}
		})
	}
}

func assertParsedTypeAndConstraints(t *testing.T, field generator.FieldDefinition, wantType string) {
	t.Helper()
	if got := field.Options[SQLTypeOption]; got != wantType {
		t.Errorf("sql_type = %#v, want %q", got, wantType)
	}
	if !field.Required {
		t.Error("Required = false, want true")
	}
	if field.Default != "x" {
		t.Errorf("Default = %#v, want %q", field.Default, "x")
	}
	if field.Options["unique"] != true {
		t.Errorf("unique = %#v, want true", field.Options["unique"])
	}
}

func TestCanonicalSQLTypeAliases(t *testing.T) {
	for _, tc := range []struct {
		input string
		want  string
	}{
		{"INT8", "BIGINT"},
		{"INT4", "INTEGER"},
		{"INT", "INTEGER"},
		{"INT2", "SMALLINT"},
		{"BOOL", "BOOLEAN"},
		{"FLOAT8", "DOUBLE PRECISION"},
		{"FLOAT4", "REAL"},
		{"TIMESTAMPTZ", "TIMESTAMP WITH TIME ZONE"},
		{"timestamptz(3)", "TIMESTAMP(3) WITH TIME ZONE"},
		{"TIMETZ", "TIME WITH TIME ZONE"},
		{"character varying(255)", "VARCHAR(255)"},
		{"DECIMAL(10, 2)[]", "NUMERIC(10,2)[]"},
		{"pg_catalog.int8", "BIGINT"},
		{`"citext"`, "CITEXT"},
		{`"MyType"`, `"MyType"`},
		{"public.citext", "PUBLIC.CITEXT"},
		{"serial", "SERIAL"},
	} {
		t.Run(tc.input, func(t *testing.T) {
			if got := CanonicalSQLType(tc.input); got != tc.want {
				t.Errorf("CanonicalSQLType(%q) = %q, want %q", tc.input, got, tc.want)
			}
		})
	}
}

func TestIsBuiltInSQLType(t *testing.T) {
	for _, tc := range []struct {
		sqlType string
		want    bool
	}{
		{sqlType: "text", want: true},
		{sqlType: "varchar(32)", want: true},
		{sqlType: "int8", want: true},
		{sqlType: "pg_catalog.timestamptz(3)[]", want: true},
		{sqlType: "citext", want: false},
		{sqlType: "public.text", want: false},
		{sqlType: `"MyType"`, want: false},
	} {
		t.Run(tc.sqlType, func(t *testing.T) {
			if got := IsBuiltInSQLType(tc.sqlType); got != tc.want {
				t.Errorf("IsBuiltInSQLType(%q) = %v, want %v", tc.sqlType, got, tc.want)
			}
		})
	}
}

func TestMapSQLTypeToFieldTypeCanonicalizesAliasesAndDecorations(t *testing.T) {
	for _, tc := range []struct {
		sqlType string
		want    string
	}{
		{"INT8", "Int64"},
		{"INT4", "Int64"},
		{"INT2", "Int32"},
		{"BOOL", "Bool"},
		{"FLOAT8", "Float64"},
		{"FLOAT4", "Float64"},
		{"timestamptz(3)", "DateTime"},
		{"timetz(6)", "Time"},
		{"integer[3][]", "Int64"},
		{"varchar(20)[]", "String"},
		{"public.int8", "String"},
	} {
		t.Run(tc.sqlType, func(t *testing.T) {
			if got := mapSQLTypeToFieldType(tc.sqlType); got != tc.want {
				t.Errorf("mapSQLTypeToFieldType(%q) = %q, want %q", tc.sqlType, got, tc.want)
			}
		})
	}
}
