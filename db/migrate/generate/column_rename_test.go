package generate

import (
	"strings"
	"testing"

	generator "github.com/gosaz-dev/gosaz/codegen"
	"github.com/gosaz-dev/gosaz/db/migrate/core"
	"github.com/stretchr/testify/require"
)

func TestDetectorProbableRenamesRequireExplicitDecision(t *testing.T) {
	previous := renameModel("products", field("old_name", "String"))
	current := renameModel("products", field("new_name", "String"))

	_, err := (&Detector{}).DetectChangesWithOptions(current, previous, GenerateOptions{})
	require.ErrorContains(t, err, "probable rename products.old_name -> products.new_name")
	require.ErrorContains(t, err, "--rename products.old_name:new_name or --no-rename")
}

func TestDetectorProbableRenameIgnoresColumnNameInDriverDDL(t *testing.T) {
	previous := renameModel("products", field("old_name", "String"))
	current := renameModel("products", field("new_name", "String"))

	_, err := (&Detector{driver: core.DriverPostgreSQL}).DetectChangesWithOptions(current, previous, GenerateOptions{})
	require.ErrorContains(t, err, "probable rename products.old_name -> products.new_name")
}

func TestDetectorProbableRenamePairsSortedNamesOnce(t *testing.T) {
	previous := renameModel("products", field("beta", "String"), field("alpha", "String"))
	current := renameModel("products", field("zeta", "String"), field("omega", "String"))

	_, err := (&Detector{}).DetectChangesWithOptions(current, previous, GenerateOptions{})
	require.Error(t, err)
	message := err.Error()
	require.Contains(t, message, "products.alpha -> products.omega")
	require.Contains(t, message, "products.beta -> products.zeta")
	require.Less(t, strings.Index(message, "products.alpha"), strings.Index(message, "products.beta"))
}

func TestDetectorDoesNotTreatDifferentTypesAsRename(t *testing.T) {
	previous := renameModel("products", field("old_name", "String"))
	current := renameModel("products", field("new_name", "Int64"))

	changes, err := (&Detector{}).DetectChangesWithOptions(current, previous, GenerateOptions{})
	require.NoError(t, err)
	require.Len(t, changes, 2)
	require.IsType(t, &core.AddColumn{}, changes[0])
	require.IsType(t, &core.DropColumn{}, changes[1])
}

func TestDetectorAppliesExplicitRename(t *testing.T) {
	previous := renameModel("products", field("old_name", "String"))
	current := renameModel("products", field("new_name", "String"))

	changes, err := (&Detector{}).DetectChangesWithOptions(current, previous, GenerateOptions{
		Renames: []string{"products.old_name:new_name"},
	})
	require.NoError(t, err)
	require.Len(t, changes, 1)
	rename, ok := changes[0].(*core.RenameColumn)
	require.True(t, ok)
	require.Equal(t, "products", rename.Table)
	require.Equal(t, "old_name", rename.OldName)
	require.Equal(t, "new_name", rename.NewName)
}

func TestDetectorRejectsInvalidExplicitRename(t *testing.T) {
	previous := renameModel("products", field("old_name", "String"))
	current := renameModel("products", field("new_name", "String"))

	_, err := (&Detector{}).DetectChangesWithOptions(current, previous, GenerateOptions{
		Renames: []string{"products.missing:new_name"},
	})
	require.ErrorContains(t, err, "--rename products.missing:new_name")

	_, err = (&Detector{}).DetectChangesWithOptions(renameModel("products", field("new_name", "Int64")), previous, GenerateOptions{
		Renames: []string{"products.old_name:new_name"},
	})
	require.ErrorContains(t, err, "--rename products.old_name:new_name requires identical definitions")
}

func TestDetectorNoRenameKeepsAddAndDrop(t *testing.T) {
	previous := renameModel("products", field("old_name", "String"))
	current := renameModel("products", field("new_name", "String"))

	changes, err := (&Detector{}).DetectChangesWithOptions(current, previous, GenerateOptions{NoRename: true})
	require.NoError(t, err)
	require.Len(t, changes, 2)
	require.IsType(t, &core.AddColumn{}, changes[0])
	require.IsType(t, &core.DropColumn{}, changes[1])
}

func renameModel(table string, fields ...generator.FieldDefinition) []*generator.ModelDefinition {
	return []*generator.ModelDefinition{{
		Name:   "Product",
		Meta:   generator.MetaDefinition{TableName: table},
		Fields: fields,
	}}
}

func field(name, typ string) generator.FieldDefinition {
	return generator.FieldDefinition{Name: name, Type: typ}
}
