package generator

import (
	"go/format"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseTypedFieldsResolvesGoTypesAndImports(t *testing.T) {
	src := `package models

import (
	s "github.com/gosaz-dev/gosaz/schema"
	"example.com/types/citext"
	pgv "example.com/vector"
)

type Money string
type Ledger struct { s.BaseSchema }

func (Ledger) Fields() []s.Field {
	return []s.Field{
		s.TypedField[Money]("balance", "numeric(20,4)", s.Required()),
		s.TypedField[citext.Text]("label", "citext", s.Optional(), s.SQLiteType("TEXT")),
		s.TypedField[pgv.Vector]("embedding", "vector(3)", s.Required()),
		s.TypedField[Money]("chained", "money").Build(),
	}
}
`
	def := parseSingleModelDefinition(t, src)
	require.Len(t, def.Fields, 4)

	assert.Equal(t, FieldDefinition{
		Name:          "balance",
		Type:          "TypedField",
		GoType:        "Money",
		ValidationTag: "",
		Required:      true,
		Options: map[string]interface{}{
			"custom":   true,
			"db_type":  "numeric(20,4)",
			"go_type":  "Money",
			"required": true,
		},
	}, def.Fields[0])

	assert.Equal(t, "*citext.Text", def.Fields[1].GoType)
	assert.Equal(t, "citext.Text", def.Fields[1].Options["go_type"])
	assert.Equal(t, []string{`"example.com/types/citext"`}, def.Fields[1].Options["go_imports"])
	assert.Equal(t, "TEXT", def.Fields[1].Options["sqlite_type"])
	assert.Empty(t, def.Fields[1].ValidationTag)

	assert.Equal(t, "pgv.Vector", def.Fields[2].GoType)
	assert.Equal(t, []string{`pgv "example.com/vector"`}, def.Fields[2].Options["go_imports"])
	assert.Equal(t, "Money", def.Fields[3].GoType)
	assert.Equal(t, "money", def.Fields[3].Options["db_type"])
}

func TestTypedFieldDiagnostics(t *testing.T) {
	src := `package models

import "github.com/gosaz-dev/gosaz/schema"

const sqlType = "money"
type Money string
type Box[T any] struct{}
type Ledger struct { schema.BaseSchema }

func (Ledger) Fields() []schema.Field {
	return []schema.Field{
		schema.TypedField[Money]("computed", sqlType),
		schema.TypedField[citext.Text]("unimported", "citext"),
		schema.TypedField[*Money]("pointer", "money"),
		schema.TypedField[Box[Money]]("generic", "box"),
		schema.TypedField[Money]("missing"),
	}
}
`
	dir := t.TempDir()
	filename := filepath.Join(dir, "models.go")
	require.NoError(t, os.WriteFile(filename, []byte(src), 0o600))
	p := NewASTParser()
	_, err := p.ParseFile(filename)
	require.NoError(t, err)

	diagnostics := p.Diagnostics()
	require.Len(t, diagnostics, 5)
	want := []string{
		"TypedField SQL type must be a string literal",
		"TypedField type argument citext.Text cannot be resolved; use a named type from an imported package",
		"TypedField type argument *Money cannot be resolved; use a named type from an imported package",
		"TypedField type argument Box[Money] cannot be resolved; use a named type from an imported package",
		"TypedField SQL type argument is required",
	}
	for i, diagnostic := range diagnostics {
		assert.Equal(t, "Ledger", diagnostic.Model)
		assert.Equal(t, "Fields", diagnostic.Method)
		assert.Equal(t, want[i], diagnostic.Message)
		assert.NotZero(t, diagnostic.Line)
		assert.NotZero(t, diagnostic.Column)
	}
}

func TestRenderCombinedTypedFieldsGolden(t *testing.T) {
	definitions := []*ModelDefinition{{
		Package: "models",
		Name:    "Document",
		Meta:    MetaDefinition{TableName: "documents"},
		Fields: []FieldDefinition{
			{
				Name:     "label",
				Type:     "TypedField",
				GoType:   "citext.Text",
				Required: true,
				Options: map[string]interface{}{
					"custom":     true,
					"db_type":    "citext",
					"go_type":    "citext.Text",
					"go_imports": []string{`"example.com/types/citext"`},
				},
			},
			{
				Name:   "embedding",
				Type:   "TypedField",
				GoType: "*pgv.Vector",
				Options: map[string]interface{}{
					"custom":      true,
					"db_type":     "vector(3)",
					"sqlite_type": "TEXT",
					"go_type":     "pgv.Vector",
					"go_imports":  []string{`pgv "example.com/vector"`},
				},
			},
			{Name: "created_at", Type: "TimeField", GoType: "time.Time", Required: true},
		},
	}}

	got, err := NewWriter().renderCombined(definitions)
	require.NoError(t, err)
	want, err := os.ReadFile(filepath.Join("testdata", "typed_fields_combined.golden"))
	require.NoError(t, err)
	assert.Equal(t, string(want), string(got))

	_, err = parser.ParseFile(token.NewFileSet(), "gen.go", got, parser.AllErrors)
	require.NoError(t, err)
	formatted, err := format.Source(got)
	require.NoError(t, err)
	assert.Equal(t, string(got), string(formatted), "generated output must already be gofmt-clean")
}

func TestRenderCombinedRejectsTypedFieldImportAliasCollision(t *testing.T) {
	definitions := []*ModelDefinition{{
		Package: "models",
		Name:    "Document",
		Fields: []FieldDefinition{
			{Name: "one", Type: "TypedField", GoType: "value.One", Options: map[string]interface{}{"go_type": "value.One", "db_type": "one", "go_imports": []string{`value "example.com/one"`}}},
			{Name: "two", Type: "TypedField", GoType: "value.Two", Options: map[string]interface{}{"go_type": "value.Two", "db_type": "two", "go_imports": []string{`value "example.com/two"`}}},
		},
	}}

	_, err := NewWriter().renderCombined(definitions)
	require.ErrorContains(t, err, `import alias "value" refers to both "example.com/one" and "example.com/two"`)
}

func TestRenderCombinedDeduplicatesTypedFieldImportsByAliasAndPath(t *testing.T) {
	definitions := []*ModelDefinition{{
		Package: "models",
		Name:    "Document",
		Fields: []FieldDefinition{
			{Name: "one", Type: "TypedField", GoType: "value.One", Options: map[string]interface{}{"go_type": "value.One", "db_type": "one", "go_imports": []string{`"example.com/value"`}}},
			{Name: "two", Type: "TypedField", GoType: "value.Two", Options: map[string]interface{}{"go_type": "value.Two", "db_type": "two", "go_imports": []string{`value "example.com/value"`}}},
		},
	}}

	source, err := NewWriter().renderCombined(definitions)
	require.NoError(t, err)
	assert.Equal(t, 1, strings.Count(string(source), `"example.com/value"`))
}

func TestRenderCombinedDoesNotConfuseTypedImportAliasWithStandardTime(t *testing.T) {
	definitions := []*ModelDefinition{{
		Package: "models",
		Name:    "Event",
		Fields: []FieldDefinition{{
			Name: "clock", Type: "TypedField", GoType: "time.Clock",
			Options: map[string]interface{}{
				"go_type": "time.Clock", "db_type": "clock",
				"go_imports": []string{`time "example.com/time"`},
			},
		}},
	}}

	source, err := NewWriter().renderCombined(definitions)
	require.NoError(t, err)
	assert.Contains(t, string(source), `time "example.com/time"`)
	assert.NotContains(t, string(source), `
	"time"
`)
}
