package parse

import "github.com/forgego/forge/db/migrate/sqlfile"

// DestructiveOperations returns data-deleting operations in migration SQL.
func DestructiveOperations(sql string) ([]string, error) {
	return sqlfile.DestructiveOperations(sql)
}
