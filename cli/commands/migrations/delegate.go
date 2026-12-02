package migrations

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/forgego/forge/cli/core"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

const (
	// ProtocolBanner is printed by `appcli.Handle` for `migrate __protocol`.
	ProtocolBanner   = "forge-migrate-protocol=1"
	handshakeTimeout = 30 * time.Second
)

const mainGoSnippet = `  // At the top of main(), after loading config and before DB/server setup:
  handled, err := appcli.Handle(cfg, migrations.Source(), os.Args[1:])
  if err != nil {
      stdlog.Fatal(err)
  }
  if handled {
      return
  }`

func dirHasGoMigrations(dir string) (bool, error) {
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_test.go") && name != "registry.go" {
			return true, nil
		}
	}
	return false, nil
}

func findProjectRoot(dir string) string {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "."
	}
	cur := abs
	for {
		if _, err := os.Stat(filepath.Join(cur, "go.mod")); err == nil {
			return cur
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			break
		}
		cur = parent
	}
	if cwd, err := os.Getwd(); err == nil {
		return cwd
	}
	return "."
}

func resolveAppCmd(ctx *core.Context, cmd *cobra.Command) string {
	if appCmd, _ := cmd.Flags().GetString("app-cmd"); appCmd != "" {
		return appCmd
	}
	if ctx != nil && ctx.Config != nil {
		if configured := ctx.Config.GetString("migrate.app_cmd", ""); configured != "" {
			return configured
		}
	}
	return "./cmd/server"
}

func forwardedMigrateArgs(cmd *cobra.Command, posArgs []string) []string {
	out := []string{"migrate", cmd.Name()}
	cmd.Flags().Visit(func(f *pflag.Flag) {
		if f.Name == "app-cmd" {
			return
		}
		out = append(out, fmt.Sprintf("--%s=%s", f.Name, f.Value.String()))
	})
	out = append(out, posArgs...)
	return out
}

func maybeDelegateToApp(ctx *core.Context, cmd *cobra.Command, opts SourceOptions, posArgs []string) (bool, error) {
	if opts.Embedded {
		return false, nil
	}
	dir := migrationPath(cmd)
	hasGo, err := dirHasGoMigrations(dir)
	if err != nil || !hasGo {
		return false, err
	}
	if cmd.Flags().Changed("path") && dir != "./migrations" && dir != "migrations" {
		return false, fmt.Errorf("Go migrations in %s cannot be delegated with a custom --path; run your application binary or place Go migrations in ./migrations", dir)
	}

	root := findProjectRoot(dir)
	appCmd := resolveAppCmd(ctx, cmd)

	handshakeCtx, cancel := context.WithTimeout(commandContext(cmd), handshakeTimeout)
	defer cancel()
	// #nosec G204 -- appCmd is an explicit project package path for local `go run` delegation.
	probe := exec.CommandContext(handshakeCtx, "go", "run", appCmd, "migrate", "__protocol")
	probe.Dir = root
	var probeOut, probeErr bytes.Buffer
	probe.Stdout = &probeOut
	probe.Stderr = &probeErr
	if err := probe.Run(); err != nil || !strings.Contains(probeOut.String(), ProtocolBanner) {
		return true, fmt.Errorf(
			"Go migrations detected in %s, but %s did not respond to the migrate protocol handshake (%v).\n"+
				"Wire appcli.Handle at the top of %s/main.go (after config load, before DB/server setup):\n\n%s\n",
			dir, appCmd, handshakeFailureDetail(err, probeErr.String()), appCmd, mainGoSnippet,
		)
	}

	args := append([]string{"run", appCmd}, forwardedMigrateArgs(cmd, posArgs)...)
	// #nosec G204 -- appCmd and Cobra-parsed flags are delegated to the project's local entrypoint.
	run := exec.CommandContext(commandContext(cmd), "go", args...)
	run.Dir = root
	run.Stdout = cmd.OutOrStdout()
	run.Stderr = cmd.ErrOrStderr()
	run.Stdin = os.Stdin
	return true, run.Run()
}

func handshakeFailureDetail(err error, stderr string) string {
	trimmed := strings.TrimSpace(stderr)
	if err != nil && trimmed != "" {
		return fmt.Sprintf("%v: %s", err, trimmed)
	}
	if err != nil {
		return err.Error()
	}
	return "missing " + ProtocolBanner
}
