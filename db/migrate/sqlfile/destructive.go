package sqlfile

import "fmt"

// DestructiveOperations returns data-deleting operations found in SQL statements.
func DestructiveOperations(sql string) ([]string, error) {
	stmts, err := SplitStatements(sql)
	if err != nil {
		return nil, err
	}
	var ops []string
	for _, stmt := range stmts {
		if op := classifyDestructiveStatement(stmt); op != "" {
			ops = append(ops, op)
		}
	}
	return ops, nil
}

func classifyDestructiveStatement(stmt string) string {
	l := lexer{sql: stmt, opts: defaultScanOptions}
	switch l.nextKeyword() {
	case "DROP":
		switch l.nextKeyword() {
		case "DATABASE":
			return "DROP DATABASE"
		case "SCHEMA":
			return "DROP SCHEMA"
		case "TABLE":
			table := nextObjectName(&l)
			if table != "" {
				return fmt.Sprintf("DropTable %s", table)
			}
			return "DROP TABLE"
		}
	case "TRUNCATE":
		if l.nextKeyword() == "TABLE" {
			return "TRUNCATE TABLE"
		}
		return "TRUNCATE"
	case "DELETE":
		if l.nextKeyword() == "FROM" {
			return "DELETE FROM"
		}
	case "ALTER":
		if l.nextKeyword() != "TABLE" {
			return ""
		}
		table := nextTableTarget(&l)
		for {
			t := l.nextCode()
			if t.kind == eof {
				return ""
			}
			if t.keyword(stmt) != "DROP" {
				continue
			}
			if l.nextKeyword() == "COLUMN" {
				col := l.nextCode()
				if col.keyword(stmt) == "IF" && l.nextKeyword() == "EXISTS" {
					col = l.nextCode()
				}
				if col.kind != eof && table != "" {
					return fmt.Sprintf("DropColumn %s.%s", table, unquoteIdent(stmt[col.start:col.end]))
				}
				return "DROP COLUMN"
			}
		}
	}
	return ""
}

func nextObjectName(l *lexer) string {
	t := l.nextCode()
	if t.keyword(l.sql) == "IF" {
		if l.nextKeyword() == "EXISTS" {
			t = l.nextCode()
		}
	}
	if t.kind == eof {
		return ""
	}
	return unquoteIdent(l.sql[t.start:t.end])
}

func nextTableTarget(l *lexer) string {
	t := l.nextCode()
	if t.keyword(l.sql) == "IF" {
		if l.nextKeyword() == "EXISTS" {
			t = l.nextCode()
		}
	}
	if t.keyword(l.sql) == "ONLY" {
		t = l.nextCode()
	}
	if t.kind == eof {
		return ""
	}
	return unquoteIdent(l.sql[t.start:t.end])
}

func unquoteIdent(raw string) string {
	if len(raw) >= 2 && ((raw[0] == '"' && raw[len(raw)-1] == '"') || (raw[0] == '`' && raw[len(raw)-1] == '`')) {
		return raw[1 : len(raw)-1]
	}
	return raw
}
