//go:build unix

package exporters

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap/zapcore"
)

func TestFileExporter_CreatesPrivateLogFile(t *testing.T) {
	logPath := filepath.Join(t.TempDir(), "new.log")
	exp := NewFileExporter(FileConfig{Path: logPath}, zapcore.InfoLevel)
	defer func() { _ = exp.Close() }()

	info, err := os.Stat(logPath)
	require.NoError(t, err)
	require.Zero(t, info.Mode().Perm()&0o077)
}
