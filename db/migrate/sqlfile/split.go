// Package sqlfile handles single-file SQL migrations without a database driver.
package sqlfile

import (
	"fmt"
	"strings"
	"unicode"
)

// SplitStatements splits SQL into executable statements, trimming whitespace,
// leading comments, and the terminating semicolon from each statement.
func SplitStatements(sql string) ([]string, error) {
	scanned, err := ScanStatements(sql, defaultScanOptions)
	if err != nil {
		return nil, err
	}
	if len(scanned) == 0 {
		return nil, nil
	}
	statements := make([]string, len(scanned))
	for i, stmt := range scanned {
		statements[i] = stmt.Text
	}
	return statements, nil
}

// ScanOptions controls the SQL syntax recognized by ScanStatements.
type ScanOptions struct {
	MatchDollarQuote bool // PostgreSQL dollar-quoted strings
	MatchBegin       bool // PostgreSQL atomic blocks and SQLite trigger bodies
	HashComments     bool // MySQL hash comments
}

var defaultScanOptions = ScanOptions{MatchDollarQuote: true, MatchBegin: true}

// ScannedStatement holds a statement, its starting byte offset, and its leading comments.
type ScannedStatement struct {
	Pos      int
	Text     string
	Comments []string
}

// ScanStatements splits SQL using opts and retains source positions and comments.
func ScanStatements(sql string, opts ScanOptions) ([]ScannedStatement, error) {
	scan := newScanner(sql, opts)
	var statements []ScannedStatement
	var comments []string
	start := -1
	for {
		t, err := scan.next()
		if err != nil {
			return nil, err
		}
		switch {
		case t.kind == delimiter || t.kind == eof:
			if start >= 0 {
				statements = append(statements, ScannedStatement{
					Pos: start, Text: strings.TrimSpace(sql[start:t.start]), Comments: comments,
				})
			}
			if t.kind == eof {
				return statements, nil
			}
			start, comments = -1, nil
		case start >= 0:
			// Interior comments remain part of the statement text.
		case t.isComment():
			comments = append(comments, sql[t.start:t.end])
			rest := sql[t.end:]
			if t.kind == blockComment {
				width := lineBreakWidth(rest)
				if width == 0 {
					continue
				}
				rest = rest[width:]
			}
			if lineBreakWidth(rest) > 0 {
				comments = nil
			}
		default:
			start = t.start
		}
	}
}

// ContainsTxControl returns the first statement that explicitly controls a transaction.
func ContainsTxControl(stmts []string) (string, bool) {
	for _, stmt := range stmts {
		l := lexer{sql: stmt, opts: defaultScanOptions}
		switch l.nextKeyword() {
		case "COMMIT", "END", "ROLLBACK", "ABORT":
			return stmt, true
		case "BEGIN":
			if l.nextKeyword() != "ATOMIC" {
				return stmt, true
			}
		case "START", "PREPARE":
			if l.nextKeyword() == "TRANSACTION" {
				return stmt, true
			}
		}
	}
	return "", false
}

// ContainsNonTxDDL returns the first statement matching a nontransactional PostgreSQL command.
func ContainsNonTxDDL(stmts []string) (string, bool) {
	for _, stmt := range stmts {
		if isNonTxDDL(stmt) {
			return stmt, true
		}
	}
	return "", false
}

func isNonTxDDL(stmt string) bool {
	l := lexer{sql: stmt, opts: defaultScanOptions}
	switch l.nextKeyword() {
	case "VACUUM":
		return true
	case "CREATE":
		switch l.nextKeyword() {
		case "DATABASE":
			return true
		case "INDEX":
			return l.nextKeyword() == "CONCURRENTLY"
		case "UNIQUE":
			return l.nextKeyword() == "INDEX" && l.nextKeyword() == "CONCURRENTLY"
		}
	case "DROP":
		command := l.nextKeyword()
		return command == "DATABASE" || command == "INDEX" && l.nextKeyword() == "CONCURRENTLY"
	case "ALTER":
		return l.nextKeyword() == "SYSTEM"
	case "REINDEX":
		return isConcurrentReindex(&l)
	}
	return false
}

func isConcurrentReindex(l *lexer) bool {
	command := l.nextCode()
	if command.kind == '(' {
		// In the option list, only the first token of each option is its name.
		for {
			option := l.nextKeyword()
			value := l.nextCode()
			if option == "CONCURRENTLY" && reindexOptionEnabled(value, l.sql) {
				return true
			}
			for value.kind != ',' && value.kind != ')' && value.kind != eof {
				value = l.nextCode()
			}
			if value.kind != ',' {
				break
			}
		}
		command = l.nextCode()
	}
	switch command.keyword(l.sql) {
	case "INDEX", "TABLE", "SCHEMA", "DATABASE", "SYSTEM":
		return l.nextKeyword() == "CONCURRENTLY"
	}
	return false
}

func reindexOptionEnabled(value token, sql string) bool {
	if value.kind == ',' || value.kind == ')' {
		return true // A bare CONCURRENTLY option defaults to true.
	}
	kw := value.keyword(sql)
	if value.kind == quoted && len(sql[value.start:value.end]) >= 2 {
		raw := sql[value.start:value.end]
		if raw[0] == '\'' && raw[len(raw)-1] == '\'' {
			kw = strings.ToUpper(strings.TrimSpace(raw[1 : len(raw)-1]))
		}
	}
	switch kw {
	case "ON", "TRUE", "1":
		return true
	}
	return false
}

type tokenKind byte

const (
	eof tokenKind = iota
	word
	quoted
	lineComment
	blockComment
	delimiter
	other
)

type token struct {
	kind       tokenKind
	start, end int
}

func (t token) isComment() bool {
	return t.kind == lineComment || t.kind == blockComment
}

func (t token) keyword(sql string) string {
	if t.kind != word {
		return ""
	}
	return strings.ToUpper(sql[t.start:t.end])
}

type lexer struct {
	sql  string
	pos  int
	opts ScanOptions
}

func (l *lexer) nextCode() token {
	for {
		t, err := l.nextToken()
		if err != nil {
			return token{kind: eof}
		}
		if !t.isComment() {
			return t
		}
	}
}

func (l *lexer) nextKeyword() string {
	return l.nextCode().keyword(l.sql)
}

func (l *lexer) nextToken() (token, error) {
	rest := strings.TrimLeftFunc(l.sql[l.pos:], unicode.IsSpace)
	start := len(l.sql) - len(rest)
	if rest == "" {
		return token{kind: eof, start: start, end: start}, nil
	}
	c := rest[0]
	width, kind := 1, other
	switch {
	case strings.HasPrefix(rest, "--") || c == '#' && l.opts.HashComments:
		kind = lineComment
		width = len(rest)
		if end := strings.IndexAny(rest, "\r\n"); end >= 0 {
			width = end + lineBreakWidth(rest[end:])
		}
	case strings.HasPrefix(rest, "/*"):
		kind = blockComment
		width = blockCommentWidth(rest)
	case c == '\'' || c == '"' || c == '`':
		kind = quoted
		width = quoteWidth(rest, false)
	case l.opts.MatchDollarQuote && c == '$':
		if tag := dollarTag(rest); tag != "" {
			end := strings.Index(rest[len(tag):], tag)
			if end < 0 {
				return token{}, sqlError(l.sql, start, "unclosed dollar-quoted string")
			}
			width, kind = end+2*len(tag), quoted
		}
	case identifierByte(c):
		kind = word
		for width < len(rest) && (identifierByte(rest[width]) || rest[width] == '$') {
			width++
		}
		if width == 1 && (c == 'e' || c == 'E') && width < len(rest) && rest[width] == '\'' {
			kind = quoted
			width = quoteWidth(rest[1:], true)
			if width > 0 {
				width++
			}
		}
	case c == '(' || c == ')' || c == ';' || c == ',':
		kind = tokenKind(c)
	}
	if width == 0 {
		message := "unclosed quote"
		if kind == blockComment {
			message = "unclosed block comment"
		}
		return token{}, sqlError(l.sql, start, message)
	}
	l.pos = start + width
	return token{kind: kind, start: start, end: l.pos}, nil
}

func lineBreakWidth(s string) int {
	switch {
	case strings.HasPrefix(s, "\r\n"):
		return 2
	case s != "" && (s[0] == '\r' || s[0] == '\n'):
		return 1
	default:
		return 0
	}
}

func blockCommentWidth(s string) int {
	depth := 1
	for i := 2; i+1 < len(s); {
		switch s[i : i+2] {
		case "/*":
			depth++
			i += 2
		case "*/":
			depth--
			i += 2
			if depth == 0 {
				return i
			}
		default:
			i++
		}
	}
	return 0
}

func quoteWidth(s string, backslashEscape bool) int {
	for i := 1; i < len(s); i++ {
		switch {
		case backslashEscape && s[i] == '\\':
			i++
		case s[i] == s[0]:
			if i+1 == len(s) || s[i+1] != s[0] {
				return i + 1
			}
			i++
		}
	}
	return 0
}

func asciiDigit(c byte) bool {
	return c >= '0' && c <= '9'
}

func identifierByte(c byte) bool {
	return c == '_' || c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= 0x80 || asciiDigit(c)
}

func dollarTag(s string) string {
	if strings.HasPrefix(s, "$$") {
		return "$$"
	}
	if len(s) > 1 && !asciiDigit(s[1]) {
		for i := 1; i < len(s) && identifierByte(s[i]); i++ {
			if i+1 < len(s) && s[i+1] == '$' {
				return s[:i+2]
			}
		}
	}
	return ""
}

type statementState struct {
	started      bool
	command      string
	parenDepth   int
	openingParen int
	caseDepth    int
	bodyDepth    int
	bodyStart    bool
	atomicHeader bool
}

type scanner struct {
	lexer
	state statementState
}

func newScanner(sql string, opts ScanOptions) scanner {
	return scanner{lexer: lexer{sql: sql, opts: opts}}
}

func (s *scanner) topLevel() bool {
	return s.state.parenDepth == 0 && s.state.bodyDepth == 0 && s.state.caseDepth == 0
}

func (s *scanner) next() (token, error) {
	t, err := s.nextToken()
	if err != nil || t.isComment() {
		return t, err
	}
	state := &s.state
	switch t.kind {
	case eof:
		if state.parenDepth > 0 {
			return token{}, sqlError(s.sql, state.openingParen, "unclosed '('")
		}
		if state.caseDepth > 0 {
			return token{}, sqlError(s.sql, t.start, "unclosed CASE")
		}
		if state.bodyDepth > 0 {
			return token{}, sqlError(s.sql, t.start, "unclosed BEGIN")
		}
		return t, nil
	case ';':
		if s.topLevel() {
			t.kind = delimiter
			*state = statementState{}
		} else if state.parenDepth == 0 && state.caseDepth == 0 {
			state.bodyStart = true
		}
		return t, nil
	case '(':
		if state.parenDepth == 0 {
			state.openingParen = t.start
		}
		state.parenDepth++
	case ')':
		if state.parenDepth == 0 {
			return token{}, sqlError(s.sql, t.start, "unexpected ')'")
		}
		state.parenDepth--
	}
	if s.opts.MatchBegin {
		s.trackBlocks(t)
	}
	state.started = true
	return t, nil
}

func (s *scanner) trackBlocks(t token) {
	state := &s.state
	if state.parenDepth > 0 {
		state.bodyStart = false
		return
	}
	if state.atomicHeader {
		// BEGIN looked ahead to ATOMIC. Keep the start of the body after ATOMIC.
		state.atomicHeader = false
		return
	}
	keyword := t.keyword(s.sql)
	if !state.started || state.bodyStart {
		state.command = keyword
		if keyword == "CREATE" {
			state.command = createKind(s.lexer)
		}
	}
	wasBodyStart := state.bodyStart
	state.bodyStart = false
	switch {
	case keyword == "CASE":
		state.caseDepth++
	case keyword == "END" && state.caseDepth > 0:
		state.caseDepth--
	case keyword == "END" && wasBodyStart:
		state.bodyDepth--
	case keyword == "BEGIN" && state.caseDepth == 0:
		s.openBody()
	}
}

func createKind(l lexer) string {
	command := l.nextKeyword()
	switch command {
	case "TEMP", "TEMPORARY":
		if l.nextKeyword() == "TRIGGER" {
			return "TRIGGER"
		}
	case "OR":
		if l.nextKeyword() == "REPLACE" {
			switch kind := l.nextKeyword(); kind {
			case "FUNCTION", "PROCEDURE":
				return kind
			}
		}
	case "TRIGGER", "FUNCTION", "PROCEDURE":
		return command
	}
	return ""
}

func (s *scanner) openBody() {
	state := &s.state
	l := s.lexer
	switch state.command {
	case "TRIGGER":
		// SQLite allows BEGIN as an identifier. A trigger body starts with a
		// data-changing statement or SELECT after its opening BEGIN.
		switch l.nextKeyword() {
		case "INSERT", "UPDATE", "DELETE", "REPLACE", "SELECT", "WITH":
			state.bodyDepth++
			state.bodyStart = true
		}
	case "BEGIN", "FUNCTION", "PROCEDURE":
		if l.nextKeyword() == "ATOMIC" {
			state.bodyDepth++
			state.bodyStart = true
			state.atomicHeader = true
		}
	}
}

func sqlError(sql string, at int, message string) error {
	before := sql[:at]
	return fmt.Errorf("%d:%d: %s", strings.Count(before, "\n")+1, at-strings.LastIndexByte(before, '\n')-1, message)
}
