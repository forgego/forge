package verify

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLintFlagsDropTableAndTruncate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "000001_destructive.sql")
	if err := os.WriteFile(path, []byte("DROP TABLE products;\nTRUNCATE orders;\n"), 0600); err != nil {
		t.Fatal(err)
	}
	results, err := NewLinter().LintMigration(path)
	if err != nil {
		t.Fatal(err)
	}
	var drop, truncate bool
	for _, r := range results {
		drop = drop || strings.Contains(r.Message, "DROP TABLE")
		truncate = truncate || strings.Contains(r.Message, "TRUNCATE")
	}
	if !drop || !truncate {
		t.Fatalf("lint results = %+v", results)
	}
}

func TestLintNativeTransactionAndDirectionRules(t *testing.T) {
	for _, tc := range []struct {
		name, sql, want string
	}{
		{"forward_only", "CREATE TABLE products (id INT);", ""},
		{"destructive_down", "CREATE TABLE products (id INT);\n-- gosaz:down\nDROP TABLE products;", ""},
		{"txmode_none", "-- gosaz:txmode none\nCREATE INDEX CONCURRENTLY idx ON products(id);", ""},
		{"non_tx_ddl", "CREATE INDEX CONCURRENTLY idx ON products(id);", "up SQL requires -- gosaz:txmode none"},
		{"explicit_tx", "BEGIN; SELECT 1; COMMIT;", "up SQL contains explicit transaction control"},
		{"explicit_down_tx", "SELECT 1;\n-- gosaz:down\nBEGIN; SELECT 1; COMMIT;", "down SQL contains explicit transaction control"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "000001_"+tc.name+".sql")
			if err := os.WriteFile(path, []byte(tc.sql), 0600); err != nil {
				t.Fatal(err)
			}
			results, err := NewLinter().LintMigration(path)
			if err != nil {
				t.Fatal(err)
			}
			var errors []string
			for _, result := range results {
				if result.Level == "error" {
					errors = append(errors, result.Message)
				}
				if strings.Contains(result.Message, "DROP TABLE") || strings.Contains(result.Message, "corresponding down") {
					t.Fatalf("unexpected result %+v", result)
				}
			}
			if got := strings.Join(errors, "\n"); (tc.want == "" && got != "") || !strings.Contains(got, tc.want) {
				t.Fatalf("lint errors %q, want %q", got, tc.want)
			}
		})
	}
}
