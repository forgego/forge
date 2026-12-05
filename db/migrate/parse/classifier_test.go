package parse

import "testing"

// TestClassifyDropColumnByStructure checks that only ALTER TABLE .. DROP
// COLUMN is a drop: a literal that contains "DROP COLUMN" must not turn an
// ADD COLUMN or ADD CONSTRAINT into one, or it would be missing from state.
func TestClassifyDropColumnByStructure(t *testing.T) {
	c := NewClassifier()
	cases := []struct {
		stmt string
		want StatementKind
	}{
		{`ALTER TABLE authors DROP COLUMN "note";`, StmtDropColumn},
		{`alter table "authors" drop column note;`, StmtDropColumn},
		{`ALTER TABLE IF EXISTS authors DROP COLUMN IF EXISTS note;`, StmtDropColumn},
		{`ALTER TABLE authors ADD COLUMN "note" TEXT DEFAULT 'drop column';`, StmtAlterTable},
		{`ALTER TABLE authors ADD CONSTRAINT c CHECK (note <> 'DROP COLUMN');`, StmtAlterTable},
	}
	for _, tc := range cases {
		if got := c.Classify(tc.stmt); got != tc.want {
			t.Errorf("Classify(%q) = %v, want %v", tc.stmt, got, tc.want)
		}
	}
}

func TestClassifyCustomTypeSetupAsStateNeutral(t *testing.T) {
	c := NewClassifier()
	for _, statement := range []string{
		`CREATE DOMAIN short_code AS varchar(16);`,
		`CREATE TYPE order_status AS ENUM ('open', 'closed');`,
		`CREATE EXTENSION IF NOT EXISTS citext;`,
	} {
		if got := c.Classify(statement); got != StmtNonDDL {
			t.Errorf("Classify(%q) = %v, want state-neutral %v", statement, got, StmtNonDDL)
		}
	}
}
