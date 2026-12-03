package parse

import "github.com/gosaz-dev/gosaz/db/migrate/sqlfile"

// DestructiveOperations returns data-deleting operations in migration SQL.
func DestructiveOperations(sql string) ([]string, error) {
	return sqlfile.DestructiveOperations(sql)
}
