package generator_test

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	codegen "github.com/gosaz-dev/gosaz/codegen"
	validate "github.com/gosaz-dev/gosaz/validate"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOptionalFormatFieldsRuntimeValidation(t *testing.T) {
	const src = `package models

import "github.com/gosaz-dev/gosaz/schema"

type Contact struct {
	schema.BaseSchema
}

func (Contact) Fields() []schema.Field {
	return []schema.Field{
		schema.EmailField("email", schema.Required(), schema.MaxLength(254)),
		schema.EmailField("secondary_email", schema.Optional(), schema.MaxLength(254)),
		schema.EmailField("blank_email", schema.Blank()),
		schema.URLField("website", schema.Optional(), schema.MaxLength(500)),
		schema.UUIDField("external_id", schema.Optional()),
	}
}
`
	modelFile := filepath.Join(t.TempDir(), "models.go")
	require.NoError(t, os.WriteFile(modelFile, []byte(src), 0o600))

	defs, err := codegen.NewASTParser().ParseFile(modelFile)
	require.NoError(t, err)
	require.Len(t, defs, 1)
	require.Len(t, defs[0].Fields, 5)

	// Keep struct tags verified against codegen's emitted ValidationTag values.
	type contactModel struct {
		Email          string `json:"email" validate:"required,email,max=254"`
		SecondaryEmail string `json:"secondary_email" validate:"omitempty,email,max=254"`
		BlankEmail     string `json:"blank_email" validate:"omitempty,email"`
		Website        string `json:"website" validate:"omitempty,url,max=500"`
		ExternalID     string `json:"external_id" validate:"omitempty,uuid"`
	}

	modelType := reflect.TypeOf(contactModel{})
	for i, fieldDef := range defs[0].Fields {
		structField := modelType.Field(i)
		require.Equal(t, fieldDef.ValidationTag, structField.Tag.Get("validate"), "generated validation tag mismatch for %s", fieldDef.Name)
	}

	validator := validate.NewValidator()
	valid := contactModel{Email: "user@example.com"}
	assert.NoError(t, validate.ValidateModel(validator, &valid))

	withOptionals := contactModel{
		Email:          "user@example.com",
		SecondaryEmail: "alt@example.com",
		BlankEmail:     "blank@example.com",
		Website:        "https://example.com",
		ExternalID:     "550e8400-e29b-41d4-a716-446655440000",
	}
	assert.NoError(t, validate.ValidateModel(validator, &withOptionals))

	invalidCases := []struct {
		name string
		edit func(*contactModel)
	}{
		{"invalid optional email", func(m *contactModel) { m.SecondaryEmail = "not-an-email" }},
		{"invalid blank email", func(m *contactModel) { m.BlankEmail = "not-an-email" }},
		{"invalid optional url", func(m *contactModel) { m.Website = "not-a-url" }},
		{"invalid optional uuid", func(m *contactModel) { m.ExternalID = "not-a-uuid" }},
		{"empty required email", func(m *contactModel) { m.Email = "" }},
	}
	for _, tc := range invalidCases {
		t.Run(tc.name, func(t *testing.T) {
			m := valid
			tc.edit(&m)
			assert.Error(t, validate.ValidateModel(validator, &m))
		})
	}
}
