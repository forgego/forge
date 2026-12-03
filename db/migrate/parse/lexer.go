package parse

import "github.com/gosaz-dev/gosaz/db/migrate/sqlfile"

// Statement represents a scanned SQL statement with its position and comments.
type Statement struct {
	Pos      int      // statement position in file
	Text     string   // statement text (trimmed)
	Comments []string // associated comments
}

// Lexer scans SQL and splits it into individual statements.
type Lexer struct {
	options sqlfile.ScanOptions
}

// LexerOptions controls lexer behavior.
type LexerOptions struct {
	MatchDollarQuote bool // Enable PostgreSQL dollar-quoted strings
	MatchBegin       bool // Enable PostgreSQL atomic blocks and SQLite trigger bodies
	HashComments     bool // Enable MySQL hash comments
}

// NewLexer creates a new SQL statement lexer with default options.
func NewLexer() *Lexer {
	return NewLexerWithOptions(LexerOptions{
		MatchDollarQuote: true,
		MatchBegin:       true,
	})
}

// NewLexerWithOptions creates a new lexer with custom options.
func NewLexerWithOptions(opts LexerOptions) *Lexer {
	return &Lexer{options: sqlfile.ScanOptions(opts)}
}

// Scan scans the input SQL and returns all statements.
func (l *Lexer) Scan(input string) ([]*Statement, error) {
	scanned, err := sqlfile.ScanStatements(input, l.options)
	if err != nil {
		return nil, err
	}
	if len(scanned) == 0 {
		return nil, nil
	}
	statements := make([]*Statement, len(scanned))
	for i, stmt := range scanned {
		statement := Statement(stmt)
		statements[i] = &statement
	}
	return statements, nil
}

// SplitStatements returns trimmed executable SQL statements without their terminators.
func SplitStatements(sql string) ([]string, error) {
	return sqlfile.SplitStatements(sql)
}
