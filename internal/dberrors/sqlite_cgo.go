//go:build cgo

package dberrors

import (
	"errors"
	"strings"

	"github.com/mattn/go-sqlite3"
)

func classifySQLite(err error) (Violation, bool) {
	var liteErr sqlite3.Error
	if errors.As(err, &liteErr) && liteErr.Code == sqlite3.ErrConstraint {
		// SQLite reports e.g. "UNIQUE constraint failed: categories.slug".
		field := ""
		if _, cols, ok := strings.Cut(liteErr.Error(), "constraint failed: "); ok && !strings.Contains(cols, ",") {
			if _, col, ok := strings.Cut(cols, "."); ok {
				field = col
			}
		}
		switch liteErr.ExtendedCode {
		case sqlite3.ErrConstraintUnique, sqlite3.ErrConstraintPrimaryKey:
			return Violation{Kind: Unique, Field: field}, true
		case sqlite3.ErrConstraintForeignKey:
			return Violation{Kind: ForeignKey, Field: field}, true
		case sqlite3.ErrConstraintTrigger:
			// SQLite reports ON DELETE RESTRICT as SQLITE_CONSTRAINT_TRIGGER
			// instead of SQLITE_CONSTRAINT_FOREIGNKEY. Distinguish it from
			// application-defined trigger failures by its native message.
			if liteErr.Error() == "FOREIGN KEY constraint failed" {
				return Violation{Kind: ForeignKey, Field: field}, true
			}
			return Violation{Kind: Check, Field: field}, true
		case sqlite3.ErrConstraintNotNull:
			return Violation{Kind: NotNull, Field: field}, true
		default:
			return Violation{Kind: Check, Field: field}, true
		}
	}
	return Violation{}, false
}

func isSQLiteError(err error) bool {
	var liteErr sqlite3.Error
	return errors.As(err, &liteErr)
}
