package cli

import (
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestForgeDeprecationMessage verifies that the deprecated `forge` binary
// prints a one-line stderr warning before executing the command.
func TestForgeDeprecationMessage(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping in short mode")
	}

	root, err := repoRoot()
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}
	tmpDir := t.TempDir()
	binName := "forge"
	if runtime.GOOS == "windows" {
		binName += ".exe"
	}
	binPath := filepath.Join(tmpDir, binName)
	buildCmd := exec.Command("go", "build", "-o", binPath, "./cmd/forge")
	buildCmd.Dir = root
	out, err := buildCmd.CombinedOutput()
	if err != nil {
		t.Fatalf("build forge binary: %v\n%s", err, out)
	}

	runCmd := exec.Command(binPath, "version")
	var stderr strings.Builder
	runCmd.Stderr = &stderr
	if err := runCmd.Run(); err != nil {
		t.Fatalf("run forge version: %v", err)
	}

	got := stderr.String()
	wantLine := "forge: this command is now called saz; forge stops working in v1"
	if !strings.Contains(got, wantLine) {
		t.Fatalf("expected stderr to contain %q, got %q", wantLine, got)
	}
}
