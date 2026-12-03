//go:build !cgo

package dberrors

// Without cgo the SQLite driver cannot open a database, so no SQLite error
// can ever reach this code.

func classifySQLite(error) (Violation, bool) { return Violation{}, false }

func isSQLiteError(error) bool { return false }
