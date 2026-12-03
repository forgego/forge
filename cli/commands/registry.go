package commands

import (
	"github.com/gosaz-dev/gosaz/cli/commands/admin"
	corecmd "github.com/gosaz-dev/gosaz/cli/commands/core"
	"github.com/gosaz-dev/gosaz/cli/commands/development"
	"github.com/gosaz-dev/gosaz/cli/commands/generation"
	"github.com/gosaz-dev/gosaz/cli/commands/migrations"
	"github.com/gosaz-dev/gosaz/cli/commands/project"
	"github.com/gosaz-dev/gosaz/cli/commands/server"
	"github.com/gosaz-dev/gosaz/cli/core"
)

// RegisterAllCommands registers all CLI commands with the global registry
func RegisterAllCommands() {
	registry := core.GetRegistry()

	// Register standalone commands
	registry.RegisterCommand("version", corecmd.NewVersionCommand())
	registry.RegisterCommand("new", project.NewNewCommand())
	registry.RegisterCommand("generate", generation.NewGenerateCommand())
	registry.RegisterCommand("makemigrations", migrations.NewMakeMigrationsCommand())
	registry.RegisterCommand("createsuperuser", admin.NewCreateSuperUserCommand())
	registry.RegisterCommand("runserver", server.NewRunServerCommand())
	registry.RegisterCommand("shell", development.NewShellCommand())
	registry.RegisterCommand("test", development.NewTestCommand())
	registry.RegisterCommand("check", development.NewCheckCommand())
	registry.RegisterCommand("auth", project.NewAuthCommand())

	// Register command groups
	registry.RegisterGroup("migrate", migrations.NewMigrateGroup())
	registry.RegisterGroup("add", project.NewAddGroup())
}
