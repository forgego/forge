package parse

import "strings"

// sqlTypeAliases maps PostgreSQL aliases to the spellings emitted by the SQL
// builder. Modifiers and array suffixes are preserved by CanonicalSQLType.
var sqlTypeAliases = map[string]string{
	"INT8":              "BIGINT",
	"INT4":              "INTEGER",
	"INT":               "INTEGER",
	"INT2":              "SMALLINT",
	"BOOL":              "BOOLEAN",
	"FLOAT8":            "DOUBLE PRECISION",
	"FLOAT4":            "REAL",
	"TIMESTAMPTZ":       "TIMESTAMP WITH TIME ZONE",
	"TIMETZ":            "TIME WITH TIME ZONE",
	"CHARACTER VARYING": "VARCHAR",
	"DECIMAL":           "NUMERIC",
}

// matchSQLTypeExpression returns the type expression at the beginning of sql
// and the number of consumed bytes. It deliberately recognizes only type
// syntax, leaving column constraints for the caller to parse.
func matchSQLTypeExpression(sql string) (string, int, bool) {
	pos := skipSQLTypeSpace(sql, 0)
	start := pos
	_, end, quoted, ok := readSQLTypeIdentifier(sql, pos)
	if !ok {
		return "", 0, false
	}
	pos = end
	qualified := false
	for {
		dot := pos
		if dot >= len(sql) || sql[dot] != '.' {
			break
		}
		_, next, _, ok := readSQLTypeIdentifier(sql, dot+1)
		if !ok {
			return "", 0, false
		}
		qualified = true
		pos = next
	}

	// PostgreSQL's built-in multi-word type names. A schema-qualified name is
	// intentionally opaque: its following word starts a constraint, not a type.
	if !qualified && !quoted {
		word := strings.ToUpper(sql[start:end])
		if second, next, ok := sqlTypeWordAfterSpace(sql, pos); ok &&
			((word == "DOUBLE" && second == "PRECISION") ||
				((word == "CHARACTER" || word == "BIT") && second == "VARYING")) {
			pos = next
		}
	}

	modifierStart := skipSQLTypeSpace(sql, pos)
	if modifierStart < len(sql) && sql[modifierStart] == '(' {
		next, ok := consumeSQLTypeModifier(sql, modifierStart)
		if !ok {
			return "", 0, false
		}
		pos = next
	}

	// Precision precedes this suffix, as in TIMESTAMP(3) WITH TIME ZONE.
	if !qualified && !quoted {
		if suffixEnd, ok := consumeTimeZoneSuffix(sql, pos); ok {
			pos = suffixEnd
		}
	}

	for {
		arrayStart := skipSQLTypeSpace(sql, pos)
		if arrayStart >= len(sql) || sql[arrayStart] != '[' {
			break
		}
		next, ok := consumeSQLTypeArray(sql, arrayStart)
		if !ok {
			return "", 0, false
		}
		pos = next
	}

	return strings.TrimSpace(sql[start:pos]), pos, true
}

func skipSQLTypeSpace(s string, pos int) int {
	for pos < len(s) && (s[pos] == ' ' || s[pos] == '\t' || s[pos] == '\n' || s[pos] == '\r') {
		pos++
	}
	return pos
}

func readSQLTypeIdentifier(s string, pos int) (string, int, bool, bool) {
	if pos >= len(s) {
		return "", pos, false, false
	}
	if s[pos] == '"' {
		start := pos
		pos++
		for pos < len(s) {
			if s[pos] != '"' {
				pos++
				continue
			}
			if pos+1 < len(s) && s[pos+1] == '"' {
				pos += 2
				continue
			}
			return s[start : pos+1], pos + 1, true, true
		}
		return "", pos, true, false
	}
	if !isSQLTypeIdentStart(s[pos]) {
		return "", pos, false, false
	}
	start := pos
	pos++
	for pos < len(s) && isSQLTypeIdentPart(s[pos]) {
		pos++
	}
	return s[start:pos], pos, false, true
}

func isSQLTypeIdentStart(c byte) bool {
	return c == '_' || c == '$' || c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z'
}

func isSQLTypeIdentPart(c byte) bool {
	return isSQLTypeIdentStart(c) || c >= '0' && c <= '9'
}

func sqlTypeWordAfterSpace(s string, pos int) (string, int, bool) {
	start := skipSQLTypeSpace(s, pos)
	if start == pos {
		return "", pos, false
	}
	word, end, quoted, ok := readSQLTypeIdentifier(s, start)
	if !ok || quoted {
		return "", pos, false
	}
	return strings.ToUpper(word), end, true
}

func consumeSQLTypeModifier(s string, pos int) (int, bool) {
	depth := 0
	for i := pos; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return i + 1, true
			}
		}
	}
	return pos, false
}

func consumeTimeZoneSuffix(s string, pos int) (int, bool) {
	first, afterFirst, ok := sqlTypeWordAfterSpace(s, pos)
	if !ok || (first != "WITH" && first != "WITHOUT") {
		return pos, false
	}
	second, afterSecond, ok := sqlTypeWordAfterSpace(s, afterFirst)
	if !ok || second != "TIME" {
		return pos, false
	}
	third, afterThird, ok := sqlTypeWordAfterSpace(s, afterSecond)
	if !ok || third != "ZONE" {
		return pos, false
	}
	return afterThird, true
}

func consumeSQLTypeArray(s string, pos int) (int, bool) {
	pos++
	for pos < len(s) && s[pos] != ']' {
		if !(s[pos] == ' ' || s[pos] == '\t' || s[pos] >= '0' && s[pos] <= '9') {
			return pos, false
		}
		pos++
	}
	if pos >= len(s) {
		return pos, false
	}
	return pos + 1, true
}

// NormalizeSQLType upper-cases SQL keywords and collapses whitespace outside
// quoted identifiers. Quoted identifiers retain their original case.
func NormalizeSQLType(sqlType string) string {
	var b strings.Builder
	pendingSpace := false
	inQuote := false
	for i := 0; i < len(sqlType); i++ {
		c := sqlType[i]
		if inQuote {
			b.WriteByte(c)
			if c == '"' {
				if i+1 < len(sqlType) && sqlType[i+1] == '"' {
					b.WriteByte(sqlType[i+1])
					i++
				} else {
					inQuote = false
				}
			}
			continue
		}
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' {
			pendingSpace = b.Len() > 0
			continue
		}
		if pendingSpace && c != '(' && c != '[' && c != ']' && c != ',' {
			last := byte(0)
			if b.Len() > 0 {
				last = b.String()[b.Len()-1]
			}
			if last != '(' && last != '[' && last != ',' && last != '.' && c != '.' {
				b.WriteByte(' ')
			}
		}
		pendingSpace = false
		if c == '"' {
			inQuote = true
			b.WriteByte(c)
			continue
		}
		if c >= 'a' && c <= 'z' {
			c -= 'a' - 'A'
		}
		b.WriteByte(c)
	}
	return strings.TrimSpace(b.String())
}

// CanonicalSQLType maps PostgreSQL aliases to one comparison spelling while
// preserving modifiers, dimensions and non-system schema qualification.
func CanonicalSQLType(sqlType string) string {
	normalized := NormalizeSQLType(sqlType)
	base, arrays := splitSQLTypeArrays(normalized)
	name, rest, qualified, ok := canonicalSQLTypeName(base)
	if !ok {
		return normalized
	}
	modifier, suffix := splitSQLTypeModifier(rest)
	if !qualified {
		if alias, ok := sqlTypeAliases[name]; ok {
			name = alias
		}
	}
	baseName, canonicalSuffix := splitCanonicalTimeZoneSuffix(name)
	if canonicalSuffix != "" {
		name = baseName
		if suffix == "" {
			suffix = canonicalSuffix
		}
	}
	if suffix != "" && !strings.HasPrefix(suffix, " ") {
		suffix = " " + suffix
	}
	return name + modifier + suffix + arrays
}

// IsBuiltInSQLType reports whether sqlType is one of the SQL types emitted by
// Gosaz's column builders. PostgreSQL aliases, modifiers, array dimensions and
// pg_catalog qualification are accepted through CanonicalSQLType.
func IsBuiltInSQLType(sqlType string) bool {
	switch sqlTypeWithoutModifiers(sqlType) {
	case "BIGINT", "INTEGER", "SMALLINT",
		"TEXT", "VARCHAR", "CHAR",
		"BOOLEAN",
		"REAL", "DOUBLE PRECISION", "FLOAT",
		"NUMERIC",
		"DATE",
		"TIMESTAMP", "TIMESTAMP WITH TIME ZONE", "TIMESTAMP WITHOUT TIME ZONE",
		"TIME", "TIME WITH TIME ZONE", "TIME WITHOUT TIME ZONE",
		"UUID",
		"JSON", "JSONB",
		"BYTEA", "BLOB":
		return true
	default:
		return false
	}
}

func splitSQLTypeArrays(s string) (string, string) {
	var arrays string
	for strings.HasSuffix(s, "]") {
		open := strings.LastIndex(s, "[")
		if open < 0 {
			break
		}
		inner := s[open+1 : len(s)-1]
		if strings.Trim(inner, " 0123456789\t") != "" {
			break
		}
		arrays = s[open:] + arrays
		s = strings.TrimSpace(s[:open])
	}
	return s, arrays
}

func canonicalSQLTypeName(s string) (string, string, bool, bool) {
	parts := make([]string, 0, 2)
	pos := 0
	for {
		part, end, _, ok := readSQLTypeIdentifier(s, pos)
		if !ok {
			return "", s, false, false
		}
		parts = append(parts, canonicalSQLTypeIdentifier(part))
		pos = end
		if pos >= len(s) || s[pos] != '.' {
			break
		}
		pos++
	}

	qualified := len(parts) > 1
	if len(parts) == 1 {
		if second, end, ok := sqlTypeWordAfterSpace(s, pos); ok &&
			((parts[0] == "DOUBLE" && second == "PRECISION") ||
				((parts[0] == "CHARACTER" || parts[0] == "BIT") && second == "VARYING")) {
			parts[0] += " " + second
			pos = end
		}
	}
	if len(parts) > 1 && parts[0] == "PG_CATALOG" {
		parts = parts[1:]
		qualified = len(parts) > 1
	}
	return strings.Join(parts, "."), strings.TrimSpace(s[pos:]), qualified, true
}

func canonicalSQLTypeIdentifier(identifier string) string {
	if len(identifier) >= 2 && identifier[0] == '"' && identifier[len(identifier)-1] == '"' {
		inner := strings.ReplaceAll(identifier[1:len(identifier)-1], `""`, `"`)
		if isPlainLowerSQLIdentifier(inner) {
			return strings.ToUpper(inner)
		}
		return identifier
	}
	return strings.ToUpper(identifier)
}

func isPlainLowerSQLIdentifier(s string) bool {
	if s == "" || !isSQLTypeIdentStart(s[0]) || s[0] == '$' {
		return false
	}
	for i := 1; i < len(s); i++ {
		if !isSQLTypeIdentPart(s[i]) || s[i] >= 'A' && s[i] <= 'Z' {
			return false
		}
	}
	return true
}

func splitSQLTypeModifier(rest string) (string, string) {
	if !strings.HasPrefix(rest, "(") {
		return "", rest
	}
	end, ok := consumeSQLTypeModifier(rest, 0)
	if !ok {
		return "", rest
	}
	return rest[:end], strings.TrimSpace(rest[end:])
}

func splitCanonicalTimeZoneSuffix(name string) (string, string) {
	for _, suffix := range []string{" WITH TIME ZONE", " WITHOUT TIME ZONE"} {
		if strings.HasSuffix(name, suffix) {
			return strings.TrimSuffix(name, suffix), suffix
		}
	}
	return name, ""
}

func sqlTypeWithoutModifiers(sqlType string) string {
	base, _ := splitSQLTypeArrays(CanonicalSQLType(sqlType))
	for {
		open := strings.IndexByte(base, '(')
		if open < 0 {
			return strings.TrimSpace(base)
		}
		end, ok := consumeSQLTypeModifier(base, open)
		if !ok {
			return strings.TrimSpace(base)
		}
		base = base[:open] + base[end:]
	}
}
