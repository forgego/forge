package core

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/forgego/forge/schema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type testSchema struct {
	schema.BaseSchema
	fields    []schema.Field
	relations []schema.Relation
}

func (s testSchema) Fields() []schema.Field {
	return s.fields
}

func (s testSchema) Relations() []schema.Relation {
	return s.relations
}

func TestBuildFiltersMetadata_RelatedModelForRelationFilters(t *testing.T) {
	s := testSchema{
		fields: []schema.Field{
			{Name: "category_id", Type: schema.TypeForeignKey, Editable: true},
			{Name: "tags", Type: schema.TypeManyToMany, Editable: true},
			{Name: "is_active", Type: schema.TypeBool, Editable: true},
		},
		relations: []schema.Relation{
			{Name: "category", To: "Category", Type: schema.RelationForeignKey},
			{Name: "tags", To: "Tag", Type: schema.RelationManyToMany},
		},
	}

	config := &Config[struct{}]{
		ListFilter: []Field{
			Computed("category_id"),
			Computed("tags"),
			Computed("is_active"),
		},
	}

	filters := buildFiltersMetadata(s, config)
	require.Len(t, filters, 3)

	assert.Equal(t, "Category", filters[0].RelatedModel)
	assert.False(t, filters[0].Multiple)

	assert.Equal(t, "Tag", filters[1].RelatedModel)
	assert.True(t, filters[1].Multiple)

	assert.Empty(t, filters[2].RelatedModel)
	assert.False(t, filters[2].Multiple)
}

type testCustomField struct {
	name string
}

func (f testCustomField) GetName() string                  { return f.name }
func (f testCustomField) GetType() schema.FieldType        { return schema.TypeBytes }
func (f testCustomField) Validate(value interface{}) error { return nil }

func TestBuildFieldsMetadata_UploadSupported(t *testing.T) {
	s := testSchema{
		fields: []schema.Field{
			{Name: "document", CustomField: testCustomField{name: "file"}},
			{Name: "avatar", DBType: "file"},
			{Name: "photo", DBType: "image"},
			{Name: "title", Type: schema.TypeString},
		},
	}

	fieldsMeta, err := buildFieldsMetadata(s)
	require.NoError(t, err)
	require.Len(t, fieldsMeta, 4)

	// File and image fields have upload_supported = false
	for _, idx := range []int{0, 1, 2} {
		require.NotNil(t, fieldsMeta[idx].UploadSupported, "field %s should have UploadSupported", fieldsMeta[idx].Name)
		assert.False(t, *fieldsMeta[idx].UploadSupported, "field %s should have upload_supported = false", fieldsMeta[idx].Name)

		data, err := json.Marshal(fieldsMeta[idx])
		require.NoError(t, err)
		assert.Contains(t, string(data), `"upload_supported":false`)
	}

	// Char field has none (nil in struct, omitted in JSON)
	charField := fieldsMeta[3]
	assert.Nil(t, charField.UploadSupported, "char field should not have UploadSupported")

	charData, err := json.Marshal(charField)
	require.NoError(t, err)
	assert.NotContains(t, string(charData), "upload_supported")
}

type fieldsetTestModel struct {
	schema.BaseSchema
	ID       int64  `db:"id" json:"id"`
	Name     string `db:"name" json:"name"`
	Email    string `db:"email" json:"email"`
	Secret   string `db:"secret" json:"secret"`
	Internal string `db:"internal" json:"internal"`
	AuditTag string `db:"audit_tag" json:"audit_tag"`
	OpField  string `db:"op_field" json:"op_field"`
}

func (fieldsetTestModel) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.StringField("name", schema.Required()),
		schema.StringField("email"),
		schema.StringField("secret", schema.WriteOnly()),
		schema.StringField("internal"),
		schema.StringField("audit_tag"),
		schema.StringField("op_field", schema.OperationOnly()),
	}
}

func TestBuildMetadata_Fieldsets(t *testing.T) {
	modelSchema := fieldsetTestModel{}

	tests := []struct {
		name     string
		config   *Config[fieldsetTestModel]
		expected []FieldsetMetadata
	}{
		{
			name:   "no fieldsets configured",
			config: &Config[fieldsetTestModel]{},
		},
		{
			name: "fieldsets serialized in configured order with attributes",
			config: &Config[fieldsetTestModel]{
				Fieldsets: []Fieldset[fieldsetTestModel]{
					NewFieldset[fieldsetTestModel]("Primary", "name", "email").WithDescription("Main details"),
					NewFieldset[fieldsetTestModel]("Identity", "id").WithCollapsed(true),
				},
			},
			expected: []FieldsetMetadata{
				{Name: "Primary", Fields: []string{"name", "email"}, Description: "Main details"},
				{Name: "Identity", Fields: []string{"id"}, Collapsed: true},
			},
		},
		{
			name: "hidden excluded operation-only and unknown fields removed and empty fieldset dropped",
			config: &Config[fieldsetTestModel]{
				Exclude:             []string{"internal"},
				OperationOnlyFields: []string{"audit_tag"},
				Fieldsets: []Fieldset[fieldsetTestModel]{
					NewFieldset[fieldsetTestModel]("Visible", "name", "secret", "internal", "audit_tag", "op_field", "missing", "email"),
					NewFieldset[fieldsetTestModel]("AllRestricted", "secret", "internal", "audit_tag", "op_field"),
					NewFieldset[fieldsetTestModel]("SecondVisible", "id"),
				},
			},
			expected: []FieldsetMetadata{
				{Name: "Visible", Fields: []string{"name", "email"}},
				{Name: "SecondVisible", Fields: []string{"id"}},
			},
		},
		{
			name: "GetFieldsets hook is not invoked and static Fieldsets are used",
			config: &Config[fieldsetTestModel]{
				Fieldsets: []Fieldset[fieldsetTestModel]{
					NewFieldset[fieldsetTestModel]("Static", "name", "email"),
				},
				GetFieldsets: func(ctx context.Context, instance *fieldsetTestModel, isNew bool) []Fieldset[fieldsetTestModel] {
					// Dereference instance; would panic if called with nil.
					return []Fieldset[fieldsetTestModel]{
						NewFieldset[fieldsetTestModel](instance.Name, "id"),
					}
				},
			},
			expected: []FieldsetMetadata{
				{Name: "Static", Fields: []string{"name", "email"}},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			meta, err := buildMetadata(modelSchema, tc.config, "fieldset_test_model")
			require.NoError(t, err)
			assert.Equal(t, tc.expected, meta.Fieldsets)

			raw, err := json.Marshal(meta)
			require.NoError(t, err)
			var decoded Metadata
			require.NoError(t, json.Unmarshal(raw, &decoded))
			assert.Equal(t, tc.expected, decoded.Fieldsets)
		})
	}
}
