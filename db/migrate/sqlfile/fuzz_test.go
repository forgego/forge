package sqlfile

import "testing"

func FuzzSplitSQL(f *testing.F) {
	for _, sql := range []string{
		"", "\xff\x00'\\", "BEGIN ISOLATION LEVEL SERIALIZABLE; SELECT 1; COMMIT;",
		`SELECT 'C:\', E'a\\\'b', $tag$a;b$tag$;`, "SELECT /* outer /* nested */ */ 1;",
		"CREATE TRIGGER t AFTER UPDATE ON a BEGIN SELECT CASE WHEN 1 THEN 2 END; END;",
		"BEGIN ATOMIC SELECT 1; END;", "SELECT $unclosed$",
	} {
		f.Add(sql)
	}
	f.Fuzz(func(t *testing.T, sql string) {
		SplitStatements(sql)
	})
}
