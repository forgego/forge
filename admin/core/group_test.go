package core

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/gosaz-dev/gosaz/orm"
	"github.com/gosaz-dev/gosaz/schema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type groupTestModel struct {
	schema.BaseSchema
	ID   int64  `db:"id" json:"id"`
	Name string `db:"name" json:"name"`
}

func (groupTestModel) Meta() schema.Meta {
	return schema.Meta{
		TableName: "group_test_models",
	}
}

func (groupTestModel) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.StringField("name", schema.Required()),
	}
}

func TestDefaultGroupForType(t *testing.T) {
	tests := []struct {
		name     string
		typ      reflect.Type
		expected string
	}{
		{
			name:     "type from current package",
			typ:      reflect.TypeOf(groupTestModel{}),
			expected: "core",
		},
		{
			name:     "pointer to type from current package",
			typ:      reflect.TypeOf(&groupTestModel{}),
			expected: "core",
		},
		{
			name:     "type from external package",
			typ:      reflect.TypeOf(schema.BaseSchema{}),
			expected: "schema",
		},
		{
			name:     "builtin int type",
			typ:      reflect.TypeOf(0),
			expected: "",
		},
		{
			name:     "builtin string type",
			typ:      reflect.TypeOf(""),
			expected: "",
		},
		{
			name:     "unnamed struct type",
			typ:      reflect.TypeOf(struct{}{}),
			expected: "",
		},
		{
			name:     "nil type",
			typ:      nil,
			expected: "",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, defaultGroupForType(tc.typ))
		})
	}
}

func TestAdminMetadata_Group(t *testing.T) {
	ctx := context.Background()
	manager := orm.MustNewManager[groupTestModel]("group_test_models")

	tests := []struct {
		name     string
		config   *Config[groupTestModel]
		expected string
	}{
		{
			name:     "derives group from package when Group is empty",
			config:   &Config[groupTestModel]{},
			expected: "core",
		},
		{
			name:     "nil config derives group from package",
			config:   nil,
			expected: "core",
		},
		{
			name: "carries explicit Config.Group override",
			config: &Config[groupTestModel]{
				Group: "Sales",
			},
			expected: "Sales",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			adm, err := NewAdmin[groupTestModel](groupTestModel{}, manager, tc.config)
			require.NoError(t, err)

			meta, err := adm.GetMetadata(ctx, nil)
			require.NoError(t, err)
			assert.Equal(t, tc.expected, meta.Group)

			raw, err := json.Marshal(meta)
			require.NoError(t, err)
			var decoded Metadata
			require.NoError(t, json.Unmarshal(raw, &decoded))
			assert.Equal(t, tc.expected, decoded.Group)
		})
	}
}

func TestBuildMetadata_GroupUnnamedType(t *testing.T) {
	s := testSchema{
		fields: []schema.Field{
			schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		},
	}

	tests := []struct {
		name     string
		config   *Config[struct{}]
		expected string
	}{
		{
			name:     "unnamed type with empty Group produces empty group",
			config:   &Config[struct{}]{},
			expected: "",
		},
		{
			name: "unnamed type with explicit Group override carries override",
			config: &Config[struct{}]{
				Group: "Catalog",
			},
			expected: "Catalog",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			meta, err := buildMetadata(s, tc.config, "unnamed")
			require.NoError(t, err)
			assert.Equal(t, tc.expected, meta.Group)
		})
	}
}
