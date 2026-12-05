package generate

import (
	"testing"

	"github.com/gosaz-dev/gosaz/codegen"
	"github.com/gosaz-dev/gosaz/db/migrate/core"
	"github.com/gosaz-dev/gosaz/db/migrate/parse"
	"github.com/gosaz-dev/gosaz/db/migrate/state"
)

func TestDetectorCanonicalizesParsedSQLTypeAliases(t *testing.T) {
	previous := parsedSQLTypeModel(t, `CREATE TABLE typed_values (
		id INT8,
		flag bool,
		at timestamptz(3),
		name public.citext,
		tags text[],
		emb vector(1536)
	);`)
	current := canonicalSQLTypeModel("VECTOR(1536)")

	changes, err := NewDetectorForDriver(core.DriverPostgreSQL).DetectChanges(current, previous)
	if err != nil {
		t.Fatal(err)
	}
	for _, change := range changes {
		if _, ok := change.(*core.ModifyColumn); ok {
			t.Fatalf("canonical type spellings generated a ModifyColumn: %#v", change)
		}
	}

	changes, err = NewDetectorForDriver(core.DriverPostgreSQL).DetectChanges(canonicalSQLTypeModel("VECTOR(1024)"), previous)
	if err != nil {
		t.Fatal(err)
	}
	if len(changes) != 1 {
		t.Fatalf("real type change produced %d changes, want 1: %#v", len(changes), changes)
	}
	if _, ok := changes[0].(*core.ModifyColumn); !ok {
		t.Fatalf("real type change = %T, want *core.ModifyColumn", changes[0])
	}
}

func parsedSQLTypeModel(t *testing.T, sql string) []*generator.ModelDefinition {
	t.Helper()
	changes, err := parse.NewSQLParser().ParseUpSQL(sql)
	if err != nil {
		t.Fatal(err)
	}
	mem := state.NewInMemoryState()
	if err := mem.Apply(changes); err != nil {
		t.Fatal(err)
	}
	return mem.GetState().ToModelDefinitions()
}

func canonicalSQLTypeModel(vectorType string) []*generator.ModelDefinition {
	return []*generator.ModelDefinition{{
		Name: "TypedValue",
		Meta: generator.MetaDefinition{TableName: "typed_values"},
		Fields: []generator.FieldDefinition{
			{Name: "id", Type: "Int64", GoType: "int64", Options: map[string]interface{}{"db_type": "BIGINT"}},
			{Name: "flag", Type: "Bool", GoType: "bool", Options: map[string]interface{}{"db_type": "BOOLEAN"}},
			{Name: "at", Type: "DateTime", GoType: "time.Time", Options: map[string]interface{}{"db_type": "TIMESTAMP(3) WITH TIME ZONE"}},
			{Name: "name", Type: "String", GoType: "string", Options: map[string]interface{}{"db_type": "PUBLIC.CITEXT"}},
			{Name: "tags", Type: "String", GoType: "string", Options: map[string]interface{}{"db_type": "TEXT[]"}},
			{Name: "emb", Type: "String", GoType: "string", Options: map[string]interface{}{"db_type": vectorType}},
		},
	}}
}
