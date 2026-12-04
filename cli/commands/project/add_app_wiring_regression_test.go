package project

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/gosaz-dev/gosaz/cli/core"
	"github.com/gosaz-dev/gosaz/cli/templates"
	"github.com/stretchr/testify/require"
)

func addAppCommandContext(t *testing.T, example bool) *core.Context {
	t.Helper()
	cmd := NewAddAppCommand().Definition()
	require.NoError(t, cmd.Flags().Set("example", strconv.FormatBool(example)))
	return &core.Context{Cmd: cmd}
}

func TestAddAppBlankModelsHasNoUnusedSchemaImport(t *testing.T) {
	projectPath := filepath.Join(t.TempDir(), "project")
	require.NoError(t, createProjectStructure(projectPath, "example.com/project", templates.TemplateSimple, "sqlite", false))

	originalWD, err := os.Getwd()
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.Chdir(originalWD) })
	require.NoError(t, os.Chdir(projectPath))
	require.NoError(t, NewAddAppCommand().Execute(addAppCommandContext(t, false), []string{"blog"}))

	models, err := os.ReadFile(filepath.Join(projectPath, "app", "blog", "models.go"))
	require.NoError(t, err)
	require.NotContains(t, string(models), "gosaz-dev/gosaz/schema")
	require.Contains(t, string(models), "saz add model")
}

func TestAddAppExampleRegistersModelWithDefaultSite(t *testing.T) {
	projectPath := filepath.Join(t.TempDir(), "project")
	require.NoError(t, createProjectStructure(projectPath, "example.com/project", templates.TemplateSimple, "sqlite", false))

	originalWD, err := os.Getwd()
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.Chdir(originalWD) })
	require.NoError(t, os.Chdir(projectPath))
	require.NoError(t, NewAddAppCommand().Execute(addAppCommandContext(t, true), []string{"blog"}))

	adminSource, err := os.ReadFile(filepath.Join(projectPath, "app", "blog", "admin.go"))
	require.NoError(t, err)
	require.Contains(t, string(adminSource), "admin.Register(&admin.Config[Example]{})")
	require.Contains(t, string(adminSource), "panic(err)")
}

func TestWireAppAddsServerImportOnlyOnceAndSkipsMissingMain(t *testing.T) {
	projectPath := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(projectPath, "go.mod"), []byte("module example.com/project\n\ngo 1.26\n"), 0644))

	wired, err := wireApp(projectPath, "blog")
	require.NoError(t, err)
	require.False(t, wired)

	mainPath := serverMainPath(projectPath)
	require.NoError(t, os.MkdirAll(filepath.Dir(mainPath), 0755))
	require.NoError(t, os.WriteFile(mainPath, []byte(wirableMain), 0644))

	wired, err = wireApp(projectPath, "blog")
	require.NoError(t, err)
	require.True(t, wired)
	wired, err = wireApp(projectPath, "blog")
	require.NoError(t, err)
	require.True(t, wired)

	updated, err := os.ReadFile(mainPath)
	require.NoError(t, err)
	require.Equal(t, 1, strings.Count(string(updated), `"example.com/project/app/blog"`))
}
