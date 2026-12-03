//go:build cgo

package errors

import (
	"errors"
	"strings"

	"github.com/mattn/go-sqlite3"
	"go.uber.org/zap"
)

func sqliteLogFields(err error, errType string) ([]zap.Field, bool) {
	var sqliteErr sqlite3.Error
	if errors.As(err, &sqliteErr) {
		fields := []zap.Field{
			zap.String("error_class", errType),
			zap.String("db_driver", "sqlite3"),
			zap.Int("sqlite_code", int(sqliteErr.Code)),
			zap.Int("sqlite_extended_code", int(sqliteErr.ExtendedCode)),
			zap.String("sqlite_code_name", sqliteErr.Code.Error()),
		}
		if target := sqliteConstraintTarget(sqliteErr); target != "" {
			fields = append(fields, zap.String("db_constraint", sanitizeLogString(target)))
		}
		return fields, true
	}
	return nil, false
}

// sqliteConstraintTarget returns what a SQLite constraint error names, such
// as "users.email" in "UNIQUE constraint failed: users.email". SQLite puts
// column or constraint names there, not values.
func sqliteConstraintTarget(err sqlite3.Error) string {
	if err.Code != sqlite3.ErrConstraint {
		return ""
	}
	_, target, ok := strings.Cut(err.Error(), "constraint failed: ")
	if !ok {
		return ""
	}
	return strings.TrimSpace(target)
}
