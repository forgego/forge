//go:build !cgo

package errors

import (
	"go.uber.org/zap"
)

// Without cgo the SQLite driver cannot open a database, so no SQLite error
// can ever reach this code.
func sqliteLogFields(error, string) ([]zap.Field, bool) { return nil, false }
