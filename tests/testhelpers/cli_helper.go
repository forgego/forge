package testhelpers

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"time"
)

// RunCLI runs the saz CLI with given arguments and returns stdout, stderr, and exit error
func RunCLI(ctx context.Context, workdir string, env map[string]string, args []string, timeout time.Duration) (string, string, error) {
	if timeout == 0 {
		timeout = 30 * time.Second
	}

	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	cmdPath, cmdArgs, err := resolveSazCommand(args)
	if err != nil {
		return "", "", err
	}
	cmd := exec.CommandContext(ctx, cmdPath, cmdArgs...)
	cmd.Dir = workdir

	// Set environment
	cmd.Env = os.Environ()
	for k, v := range env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}

	// Capture output
	output, err := cmd.CombinedOutput()
	return string(output), "", err
}

var (
	sazCmdOnce sync.Once
	sazCmdPath string
	sazCmdErr  error
)

func resolveSazCommand(args []string) (string, []string, error) {
	if path, err := exec.LookPath("saz"); err == nil {
		return path, args, nil
	}

	sazCmdOnce.Do(func() {
		repoDir := repoRoot()
		binName := "saz"
		if runtime.GOOS == "windows" {
			binName += ".exe"
		}
		tmpDir, err := os.MkdirTemp("", "saz-cli-")
		if err != nil {
			sazCmdErr = err
			return
		}
		sazCmdPath = filepath.Join(tmpDir, binName)

		buildCmd := exec.Command("go", "build", "-o", sazCmdPath, "./cmd/saz")
		buildCmd.Dir = repoDir
		buildCmd.Env = os.Environ()
		output, err := buildCmd.CombinedOutput()
		if err != nil {
			sazCmdErr = fmt.Errorf("failed to build saz CLI: %w: %s", err, string(output))
		}
	})
	if sazCmdErr != nil {
		return "", nil, sazCmdErr
	}

	return sazCmdPath, args, nil
}

func repoRoot() string {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return "."
	}
	return filepath.Dir(filepath.Dir(filepath.Dir(file)))
}
