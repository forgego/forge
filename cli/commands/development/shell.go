package development

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"

	"github.com/gosaz-dev/gosaz/cli/core"
	generator "github.com/gosaz-dev/gosaz/codegen"
	"github.com/spf13/cobra"
)

// ShellCommand creates the shell command
type ShellCommand struct{}

// NewShellCommand creates a new instance of ShellCommand
func NewShellCommand() *ShellCommand {
	return &ShellCommand{}
}

// Definition returns the cobra command definition
func (c *ShellCommand) Definition() *cobra.Command {
	return &cobra.Command{
		Use:   "shell",
		Short: "Interactive shell",
		Long:  "Start an interactive shell with framework context",
	}
}

// Execute runs the command logic
func (c *ShellCommand) Execute(ctx *core.Context, args []string) error {
	shell := NewInteractiveShell(ctx)
	fmt.Fprintln(shell.out, "Gosaz Interactive Shell")
	fmt.Fprintln(shell.out, "Type 'help' for available commands, 'exit' or 'quit' to exit")
	fmt.Fprintln(shell.out)
	runCtx := context.Background()
	if ctx.Cmd != nil {
		if commandCtx := ctx.Cmd.Context(); commandCtx != nil {
			runCtx = commandCtx
		}
	}
	return shell.Run(runCtx)
}

// InteractiveShell represents an interactive shell session
type InteractiveShell struct {
	ctx      *core.Context
	commands map[string]ShellCommandFunc
	history  []string
	in       io.Reader
	out      io.Writer
}

// ShellCommandFunc is a function that handles a shell command
type ShellCommandFunc func(args []string) error

// NewInteractiveShell creates a new interactive shell
func NewInteractiveShell(ctx *core.Context) *InteractiveShell {
	shell := &InteractiveShell{
		ctx:      ctx,
		commands: make(map[string]ShellCommandFunc),
		in:       os.Stdin,
		out:      os.Stdout,
	}

	if ctx.Cmd != nil {
		shell.in = ctx.Cmd.InOrStdin()
		shell.out = ctx.Cmd.OutOrStdout()
	}

	// Register built-in commands
	shell.RegisterCommand("help", shell.cmdHelp)
	shell.RegisterCommand("history", shell.cmdHistory)
	shell.RegisterCommand("clear", shell.cmdClear)
	shell.RegisterCommand("models", shell.cmdModels)
	shell.RegisterCommand("dbinfo", shell.cmdDBInfo)

	return shell
}

// RegisterCommand registers a shell command
func (s *InteractiveShell) RegisterCommand(name string, fn ShellCommandFunc) {
	s.commands[name] = fn
}

// Run runs the interactive shell
func (s *InteractiveShell) Run(ctx context.Context) error {
	scanner := bufio.NewScanner(s.in)

	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		fmt.Fprint(s.out, "saz> ")

		if !scanner.Scan() {
			break
		}

		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}

		// Add to history
		s.history = append(s.history, line)

		// Check for exit commands
		if line == "exit" || line == "quit" {
			fmt.Fprintln(s.out, "Goodbye!")
			break
		}

		// Parse command
		parts := strings.Fields(line)
		if len(parts) == 0 {
			continue
		}

		cmdName := parts[0]
		args := parts[1:]

		// Execute command
		if cmd, exists := s.commands[cmdName]; exists {
			if err := cmd(args); err != nil {
				fmt.Fprintf(s.out, "Error: %v\n", err)
			}
		} else {
			fmt.Fprintf(s.out, "Unknown command: %s. Type 'help' for available commands.\n", cmdName)
		}
	}

	if err := scanner.Err(); err != nil {
		return fmt.Errorf("error reading input: %w", err)
	}

	return nil
}

// cmdHelp shows help for available commands
func (s *InteractiveShell) cmdHelp(args []string) error {
	fmt.Fprintln(s.out, "Available commands:")
	fmt.Fprintln(s.out, "  help      - Show this help message")
	fmt.Fprintln(s.out, "  history   - Show command history")
	fmt.Fprintln(s.out, "  clear     - Clear the screen")
	fmt.Fprintln(s.out, "  models    - List project model definitions")
	fmt.Fprintln(s.out, "  dbinfo    - Show database information")
	fmt.Fprintln(s.out, "  exit/quit - Exit the shell")
	return nil
}

// cmdHistory shows command history
func (s *InteractiveShell) cmdHistory(args []string) error {
	if len(s.history) == 0 {
		fmt.Fprintln(s.out, "No command history")
		return nil
	}

	fmt.Fprintln(s.out, "Command history:")
	for i, cmd := range s.history {
		fmt.Fprintf(s.out, "%4d  %s\n", i+1, cmd)
	}
	return nil
}

// cmdClear clears the screen
func (s *InteractiveShell) cmdClear(args []string) error {
	fmt.Fprint(s.out, "\033[H\033[2J")
	return nil
}

// cmdModels lists project schemas using the same parser as code generation.
func (s *InteractiveShell) cmdModels(args []string) error {
	modelsDir := "app"
	if _, err := os.Stat(modelsDir); os.IsNotExist(err) {
		modelsDir = "models"
	}

	models, err := generator.NewASTParser().ParseDirectory(modelsDir)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("discover models in %s: %w", modelsDir, err)
	}
	if len(models) == 0 {
		fmt.Fprintln(s.out, "No model definitions found")
		return nil
	}

	rows := make([]string, 0, len(models))
	for _, model := range models {
		rows = append(rows, fmt.Sprintf("%s.%s (%s)", model.Package, model.Name, model.Meta.TableName))
	}
	sort.Strings(rows)
	fmt.Fprintln(s.out, "Project models:")
	for _, row := range rows {
		fmt.Fprintln(s.out, "  "+row)
	}
	return nil
}

// cmdDBInfo shows the configured database without opening a connection.
func (s *InteractiveShell) cmdDBInfo(args []string) error {
	cfg := s.ctx.Config
	if cfg == nil {
		return fmt.Errorf("database configuration is unavailable")
	}

	driver := cfg.GetDriver()
	name := cfg.GetString("database.name", "gosaz")
	fmt.Fprintln(s.out, "Database configuration:")
	fmt.Fprintf(s.out, "  Driver: %s\n", driver)
	switch driver {
	case "postgres", "postgresql":
		fmt.Fprintf(s.out, "  Database: %s\n", name)
		fmt.Fprintf(s.out, "  Host: %s\n", cfg.GetString("database.host", "localhost"))
		fmt.Fprintf(s.out, "  Port: %d\n", cfg.GetInt("database.port", 5432))
		fmt.Fprintf(s.out, "  SSL mode: %s\n", cfg.GetString("database.sslmode", "disable"))
	case "sqlite", "sqlite3":
		// URI parameters can include credentials, so show only the database path.
		if end := strings.IndexAny(name, "?#"); end >= 0 {
			name = name[:end]
		}
		fmt.Fprintf(s.out, "  Database: %s\n", name)
	}
	return nil
}
