package parse

import (
	"reflect"
	"strings"
	"testing"
)

func TestLexerTransactionAndStatementMetadata(t *testing.T) {
	input := "\n-- transaction\nBEGIN ISOLATION LEVEL SERIALIZABLE;\n" +
		"/* outer /* nested */ */\nSELECT 'C:\\'; COMMIT;"
	got, err := NewLexer().Scan(input)
	if err != nil {
		t.Fatal(err)
	}
	want := []*Statement{
		{Pos: strings.Index(input, "BEGIN"), Text: "BEGIN ISOLATION LEVEL SERIALIZABLE", Comments: []string{"-- transaction\n"}},
		{Pos: strings.Index(input, "SELECT"), Text: "SELECT 'C:\\'", Comments: []string{"/* outer /* nested */ */"}},
		{Pos: strings.Index(input, "COMMIT"), Text: "COMMIT"},
	}
	if !reflect.DeepEqual(got, want) {
		for _, stmt := range got {
			t.Logf("%+v", stmt)
		}
		t.Fatalf("expected %d statements with the requested text, positions and comments", len(want))
	}
}

func TestLexerOptions(t *testing.T) {
	input := "# setup\nSELECT $$a;b$$; BEGIN ATOMIC SELECT 1; END;"
	got, err := NewLexerWithOptions(LexerOptions{
		MatchDollarQuote: true,
		HashComments:     true,
	}).Scan(input)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || got[0].Text != "SELECT $$a;b$$" ||
		!reflect.DeepEqual(got[0].Comments, []string{"# setup\n"}) ||
		got[1].Text != "BEGIN ATOMIC SELECT 1" || got[2].Text != "END" {
		t.Fatalf("unexpected statements with custom options: %v", got)
	}
	got, err = NewLexerWithOptions(LexerOptions{}).Scan("SELECT $$a;b$$;")
	if err != nil || len(got) != 2 {
		t.Fatalf("dollar quote matching disabled: got %d statements, error %v", len(got), err)
	}
}
