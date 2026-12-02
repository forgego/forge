package verify

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/forgego/forge/db/migrate/sqlfile"
)

var (
	dropTableSQL            = regexp.MustCompile(`(?i)^DROP\s+TABLE\b`)
	conditionalDropTableSQL = regexp.MustCompile(`(?i)^DROP\s+TABLE\s+IF\s+EXISTS\b`)
	truncateSQL             = regexp.MustCompile(`(?i)^TRUNCATE\b`)
	unfilteredDeleteSQL     = regexp.MustCompile(`(?i)^DELETE\s+FROM\s+\w+\s*$`)
)

type destructiveFinding struct{ level, message string }

func destructiveFindings(sql string) []destructiveFinding {
	statements, err := sqlfile.SplitStatements(sql)
	if err != nil {
		return []destructiveFinding{{"error", err.Error()}}
	}
	var findings []destructiveFinding
	for _, stmt := range statements {
		switch {
		case dropTableSQL.MatchString(stmt):
			if !conditionalDropTableSQL.MatchString(stmt) {
				findings = append(findings, destructiveFinding{"error", "DROP TABLE without IF EXISTS"})
			}
			findings = append(findings, destructiveFinding{"warning", "DROP TABLE will permanently delete data"})
		case truncateSQL.MatchString(stmt):
			findings = append(findings, destructiveFinding{"warning", "TRUNCATE will delete all data in the table"})
		case unfilteredDeleteSQL.MatchString(stmt):
			findings = append(findings, destructiveFinding{"error", "DELETE without WHERE will delete all rows in the table"})
		}
	}
	return findings
}

// CheckDangerousOperations checks for operations that should be reviewed
func CheckDangerousOperations(sql string) error {
	upperSQL := strings.ToUpper(sql)

	// List of dangerous operations that require explicit confirmation
	dangerousOps := []struct {
		op      string
		message string
	}{
		{"DROP DATABASE", "DROP DATABASE operations are extremely destructive"},
		{"DROP SCHEMA", "DROP SCHEMA operations are destructive"},
		{"TRUNCATE", "TRUNCATE operations delete all data"},
		{"DELETE FROM", "DELETE FROM operations modify data"},
		{"DROP TABLE", "DROP TABLE operations are destructive"},
		{"DROP COLUMN", "DROP COLUMN operations are destructive"},
	}

	for _, op := range dangerousOps {
		if strings.Contains(upperSQL, op.op) {
			// In production, you might want to require a flag or confirmation
			return fmt.Errorf("%s: %s", op.message, op.op)
		}
	}

	return nil
}

// CheckDataLossOperations checks for operations that could cause data loss
func CheckDataLossOperations(sql string) []string {
	warnings := columnDataLossWarnings(sql)
	upperSQL := strings.ToUpper(sql)

	// Check for DROP TABLE
	if strings.Contains(upperSQL, "DROP TABLE") {
		warnings = append(warnings, "DROP TABLE detected - this will permanently delete data")
	}

	// Check for TRUNCATE
	if strings.Contains(upperSQL, "TRUNCATE") {
		warnings = append(warnings, "TRUNCATE detected - this will delete all data in the table")
	}

	return warnings
}

func columnDataLossWarnings(sql string) []string {
	var warnings []string
	upperSQL := strings.ToUpper(sql)

	// Check for DROP COLUMN
	if strings.Contains(upperSQL, "DROP COLUMN") {
		warnings = append(warnings, "DROP COLUMN detected - ensure data is backed up or migrated first")
	}

	// Check for ALTER COLUMN with type change (could cause data loss)
	if strings.Contains(upperSQL, "ALTER COLUMN") && strings.Contains(upperSQL, "TYPE") {
		warnings = append(warnings, "Column type change detected - verify data compatibility to prevent data loss")
	}

	return warnings
}

// CheckPerformanceImpact checks for operations that could impact performance
func CheckPerformanceImpact(sql string) []string {
	var warnings []string
	upperSQL := strings.ToUpper(sql)

	// Check for CREATE INDEX (could lock table)
	if strings.Contains(upperSQL, "CREATE INDEX") && !strings.Contains(upperSQL, "CONCURRENTLY") {
		warnings = append(warnings, "CREATE INDEX without CONCURRENTLY - will lock table during creation (PostgreSQL)")
	}

	// Check for ALTER TABLE ADD COLUMN with default (could rewrite table in PostgreSQL)
	if strings.Contains(upperSQL, "ALTER TABLE") && strings.Contains(upperSQL, "ADD COLUMN") && strings.Contains(upperSQL, "DEFAULT") {
		warnings = append(warnings, "Adding column with default value may rewrite table (PostgreSQL) - consider adding as NULL first")
	}

	return warnings
}
