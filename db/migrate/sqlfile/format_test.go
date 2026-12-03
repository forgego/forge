package sqlfile

import (
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"
)

func TestParseFile(t *testing.T) {
	for _, tt := range []struct {
		name, content, up, down string
		mode                    TxMode
		hasDown                 bool
	}{
		{"implicit up", " \nSELECT 1;\n", "SELECT 1;", "", TxModeFile, false},
		{"explicit sections", "  -- gosaz:up\nSELECT 1;\n\t-- gosaz:down\nSELECT 2;\n", "SELECT 1;", "SELECT 2;", TxModeFile, true},
		{"empty down", "-- gosaz:txmode file\nSELECT 1;\n-- gosaz:down", "SELECT 1;", "", TxModeFile, true},
		{"nontransactional", "-- header\n -- gosaz:txmode none\r\nVACUUM;\r\n", "-- header\nVACUUM;", "", TxModeNone, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseFile("000042_create_users.sql", tt.content)
			if err != nil {
				t.Fatal(err)
			}
			want := ParsedFile{
				Version: 42, Name: "create_users", Filename: "000042_create_users.sql",
				TxMode: tt.mode, UpSQL: tt.up, DownSQL: tt.down, HasDown: tt.hasDown,
				UpChecksum: UpChecksum(tt.mode, tt.up),
			}
			if got != want {
				t.Fatalf("ParseFile() = %+v; want %+v", got, want)
			}
		})
	}
}

func TestParseFileOnlyRecognizesStandaloneTopLevelDirectives(t *testing.T) {
	up := "SELECT '-- gosaz:down'; -- gosaz:not-a-directive\n" +
		"SELECT 'a\n-- gosaz:down\nb', \"c\n-- gosaz:down\nd\";\n" +
		"DO $body$\n-- gosaz:down\n$body$;\n" +
		"/* outer /* nested */\n-- gosaz:unknown\n*/\n" +
		"SELECT (\n-- gosaz:down\n1);\n" +
		"CREATE FUNCTION f() RETURNS integer BEGIN ATOMIC\n-- gosaz:down\nSELECT 1;\nEND;\n" +
		"CREATE TRIGGER t AFTER INSERT ON a BEGIN\n-- gosaz:down\nSELECT 1;\nEND;\n" +
		"SELECT 2"
	got, err := ParseFile("1_test.sql", up+"\n  -- gosaz:down\nDROP TABLE t;\n")
	if err != nil || got.UpSQL != up || got.DownSQL != "DROP TABLE t;" || !got.HasDown {
		t.Fatalf("ParseFile() = %+v, %v", got, err)
	}
}

func TestParseFileRejectsInvalidDirectivesOrSQL(t *testing.T) {
	for _, tt := range []struct{ content, want string }{
		{"-- gosaz:unknown\nSELECT 1;", "unknown"},
		{"-- gosaz:txmod none\nSELECT 1;", "unknown"},
		{"-- gosaz txmode none\nSELECT 1;", "malformed gosaz directive"},
		{"-- gosaz down\nSELECT 1;", "malformed gosaz directive"},
		{"-- gosaz:txmode session\nSELECT 1;", "txmode"},
		{"-- gosaz:txmode file\n-- gosaz:txmode none\nSELECT 1;", "duplicate"},
		{"SELECT 1\n-- gosaz:txmode none", "header"},
		{"-- gosaz:down\n-- gosaz:txmode none", "header"},
		{"-- gosaz:up\n-- gosaz:up", "duplicate"},
		{"-- gosaz:down\n-- gosaz:down", "duplicate"},
		{"-- gosaz:down\n-- gosaz:up", "after"},
		{"-- gosaz:down extra", "gosaz:down"},
		{"SELECT 'unclosed\n-- gosaz:down", "unclosed quote"},
		{"SELECT 1;\n-- gosaz:down\n/* unclosed", "unclosed block comment"},
	} {
		t.Run(tt.content, func(t *testing.T) {
			if _, err := ParseFile("1_test.sql", tt.content); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("got error %v; want %q", err, tt.want)
			}
		})
	}
}

func TestParseFileRejectsInvalidNames(t *testing.T) {
	for _, name := range []string{"000000_name.sql", "abc_a.sql", "_a.sql", "1_.sql", "1_a.txt", "1_a.up.sql", "18446744073709551616_a.sql"} {
		if _, err := ParseFile(name, "SELECT 1;"); err == nil {
			t.Errorf("accepted invalid filename %q", name)
		}
	}
}

func TestUpChecksum(t *testing.T) {
	up := "SELECT 1;\nSELECT 2;"
	if file, empty, none := UpChecksum(TxModeFile, up), UpChecksum("", up), UpChecksum(TxModeNone, up); file != empty || file == none || len(file) != 64 {
		t.Fatalf("unexpected hashes for file, default, and none modes: %q, %q, %q", file, empty, none)
	}
	if got, want := UpChecksum(TxModeFile, " \r\nSELECT 1;\r\nSELECT 2;  \r\n"), UpChecksum(TxModeFile, up); got != want {
		t.Fatalf("normalized checksum %q; want %q", got, want)
	}
	for _, end := range []string{"", "\n", "\r\n"} {
		original, err := ParseFile("1_test.sql", up+end)
		if err != nil {
			t.Fatal(err)
		}
		withDown, err := ParseFile("1_test.sql", up+end+"\n-- gosaz:down\nSELECT 3;")
		if err != nil {
			t.Fatal(err)
		}
		withMode, err := ParseFile("1_test.sql", "-- gosaz:txmode none\n"+up+end)
		if err != nil {
			t.Fatal(err)
		}
		if original.UpChecksum != withDown.UpChecksum || original.UpChecksum == withMode.UpChecksum {
			t.Fatalf("unexpected checksums with line ending %q: original %s, down %s, none %s",
				end, original.UpChecksum, withDown.UpChecksum, withMode.UpChecksum)
		}
	}
}

func TestRenderFile(t *testing.T) {
	for _, tt := range []struct {
		mode       TxMode
		down, want string
	}{
		{TxModeFile, " \n\t", "CREATE TABLE t (id int);"},
		{TxModeNone, "", "-- gosaz:txmode none\n\nCREATE TABLE t (id int);"},
		{TxModeNone, "DROP TABLE t;", "-- gosaz:txmode none\n\nCREATE TABLE t (id int);\n\n-- gosaz:down\nDROP TABLE t;\n"},
	} {
		if got := RenderFile("CREATE TABLE t (id int);", tt.down, tt.mode); got != tt.want {
			t.Errorf("RenderFile() = %q; want %q", got, tt.want)
		}
	}
}

type readCountingFS struct {
	fs.ReadDirFS
	reads map[string]int
}

func (f readCountingFS) ReadFile(name string) ([]byte, error) {
	f.reads[name]++
	return fs.ReadFile(f.ReadDirFS, name)
}

func TestParseCatalog(t *testing.T) {
	files := fstest.MapFS{
		"migrations/10_ten.sql":       {Data: []byte("SELECT 10;")},
		"migrations/2_two.sql":        {Data: []byte("SELECT 2;")},
		"migrations/README.md":        {},
		"migrations/sub/3_ignore.sql": {},
	}
	source := readCountingFS{ReadDirFS: files, reads: make(map[string]int)}
	got, err := ParseCatalog(source, "migrations")
	if err != nil || len(got) != 2 || got[0].Version != 2 || got[1].Version != 10 {
		t.Fatalf("ParseCatalog() = %+v, %v", got, err)
	}
	if source.reads["migrations/2_two.sql"] != 1 || source.reads["migrations/10_ten.sql"] != 1 || len(source.reads) != 2 {
		t.Fatalf("unexpected file reads %v", source.reads)
	}
	got, err = ParseCatalog(fstest.MapFS{"1_a.sql": {Data: []byte("SELECT 1;")}}, "")
	if err != nil || len(got) != 1 || got[0].Filename != "1_a.sql" {
		t.Fatalf("ParseCatalog() with default directory = %+v, %v", got, err)
	}
}

func TestParseCatalogRejectsInvalidEntries(t *testing.T) {
	for _, tt := range []struct{ other, want string }{
		{"000001_b.sql", "duplicate"},
		{"000002_b.up.sql", "legacy"},
		{"000002_b.down.sql", "legacy"},
		{"invalid.sql", "filename"},
	} {
		files := fstest.MapFS{"0001_a.sql": {Data: []byte("SELECT 1;")}, tt.other: {}}
		if _, err := ParseCatalog(files, "."); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("ParseCatalog() with %q returned %v; want %q", tt.other, err, tt.want)
		}
	}
}
