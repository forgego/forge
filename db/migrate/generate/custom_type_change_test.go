package generate

import (
	"testing"

	generator "github.com/gosaz-dev/gosaz/codegen"
	"github.com/gosaz-dev/gosaz/db/migrate/core"
	"github.com/stretchr/testify/require"
)

func TestDetectorRequiresHandwrittenCastForCustomTypeChange(t *testing.T) {
	previous := renameModel("posts", generator.FieldDefinition{
		Name: "body",
		Type: "String",
		Options: map[string]interface{}{
			core.SQLTypeOption: "CITEXT",
		},
	})
	current := renameModel("posts", generator.FieldDefinition{Name: "body", Type: "TextField"})

	_, err := (&Detector{driver: core.DriverPostgreSQL}).DetectChangesWithOptions(current, previous, GenerateOptions{})
	require.EqualError(t, err, "custom column type change posts.body: CITEXT -> TEXT needs a handwritten USING cast; write it in a SQL migration (saz makemigrations <name> --empty) and re-run")
}

func TestDetectorAllowsBuiltInTypeChange(t *testing.T) {
	previous := renameModel("posts", generator.FieldDefinition{Name: "body", Type: "StringField"})
	current := renameModel("posts", generator.FieldDefinition{Name: "body", Type: "Int64Field"})

	changes, err := (&Detector{driver: core.DriverPostgreSQL}).DetectChangesWithOptions(current, previous, GenerateOptions{})
	require.NoError(t, err)
	require.Len(t, changes, 1)
	require.IsType(t, &core.ModifyColumn{}, changes[0])
}

func TestDetectorRequiresHandwrittenCastWhenModelSideIsTypedField(t *testing.T) {
	previous := renameModel("posts", generator.FieldDefinition{Name: "body", Type: "TextField"})
	current := renameModel("posts", generator.FieldDefinition{
		Name: "body",
		Type: "TypedField",
		Options: map[string]interface{}{
			"db_type": "citext",
		},
	})

	_, err := (&Detector{driver: core.DriverPostgreSQL}).DetectChangesWithOptions(current, previous, GenerateOptions{})
	require.ErrorContains(t, err, "custom column type change posts.body: TEXT -> CITEXT")
}
