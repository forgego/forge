package sqlfile

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

// TxMode controls how a migration is applied.
type TxMode string

const (
	TxModeFile TxMode = "file" // Apply the migration in one transaction (default).
	TxModeNone TxMode = "none" // Apply the migration without a file transaction.
)

// ParsedFile is a migration with its effective transaction mode and up checksum.
type ParsedFile struct {
	Version    uint64
	Name       string
	Filename   string
	TxMode     TxMode
	UpSQL      string
	DownSQL    string
	UpChecksum string
	HasDown    bool // True if a down directive is present, even with no down SQL.
}

// ParseFile reads a <version>_<name>.sql migration. The SQL sections retain
// their internal whitespace and comments, with directive lines removed.
func ParseFile(filename, content string) (ParsedFile, error) {
	if isLegacyFile(filename) {
		return ParsedFile{}, fmt.Errorf("legacy migration %q uses .up.sql or .down.sql", filename)
	}
	stem, hasSQLSuffix := strings.CutSuffix(filename, ".sql")
	version, name, ok := parseVersionedStem(stem)
	if !hasSQLSuffix || !ok || path.Base(filename) != filename {
		return ParsedFile{}, fmt.Errorf("invalid migration filename %q: expected <positive version>_<name>.sql", filename)
	}

	file := ParsedFile{Version: version, Name: name, Filename: filename, TxMode: TxModeFile}
	parser := sectionParser{file: &file}
	if err := parser.parse(content); err != nil {
		return ParsedFile{}, fmt.Errorf("%s:%w", filename, err)
	}
	file.UpChecksum = UpChecksum(file.TxMode, file.UpSQL)
	return file, nil
}

type sectionParser struct {
	file                     *ParsedFile
	sawUp, sawTxMode, sawSQL bool
}

func (p *sectionParser) parse(content string) error {
	scan := newScanner(content, defaultScanOptions)
	var section strings.Builder
	start := 0
	for {
		t, err := scan.next()
		if err != nil {
			return err
		}
		switch {
		case t.kind == eof:
			section.WriteString(content[start:])
			sql := strings.TrimSpace(section.String())
			if p.file.HasDown {
				p.file.DownSQL = sql
			} else {
				p.file.UpSQL = sql
			}
			return nil
		case t.kind == lineComment && scan.topLevel():
			trimmed := strings.TrimSpace(content[t.start+2 : t.end])
			if !isForgeDirectiveComment(trimmed) {
				continue
			}
			lineStart := strings.LastIndexAny(content[:t.start], "\r\n") + 1
			if strings.TrimSpace(content[lineStart:t.start]) != "" {
				continue
			}
			directive, ok := strings.CutPrefix(trimmed, "forge:")
			if !ok {
				return sqlError(content, t.start, "malformed forge directive (expected -- forge:<name>)")
			}
			hadDown := p.file.HasDown
			if err := p.applyDirective(directive); err != nil {
				return sqlError(content, t.start, err.Error())
			}
			section.WriteString(content[start:lineStart])
			start = t.end
			if !hadDown && p.file.HasDown {
				p.file.UpSQL = strings.TrimSpace(section.String())
				section.Reset()
				scan.state = statementState{}
			}
		case !t.isComment() && t.kind != delimiter:
			p.sawSQL = true
		}
	}
}

func isForgeDirectiveComment(trimmed string) bool {
	if len(trimmed) < len("forge") || !strings.EqualFold(trimmed[:len("forge")], "forge") {
		return false
	}
	if len(trimmed) == len("forge") {
		return true
	}
	next := trimmed[len("forge")]
	return next == ':' || unicode.IsSpace(rune(next))
}

func (p *sectionParser) applyDirective(directive string) error {
	fields := strings.Fields(directive)
	if len(fields) == 0 {
		return errors.New("missing forge directive name")
	}
	switch fields[0] {
	case "txmode":
		if p.sawTxMode {
			return errors.New("duplicate forge:txmode directive")
		}
		if p.sawSQL || p.file.HasDown {
			return errors.New("forge:txmode must be in the header")
		}
		if len(fields) != 2 || (TxMode(fields[1]) != TxModeFile && TxMode(fields[1]) != TxModeNone) {
			return errors.New("forge:txmode requires file or none")
		}
		p.sawTxMode = true
		p.file.TxMode = TxMode(fields[1])
	case "up":
		if len(fields) != 1 {
			return errors.New("forge:up does not accept arguments")
		}
		if p.sawUp {
			return errors.New("duplicate forge:up directive")
		}
		if p.file.HasDown {
			return errors.New("forge:up cannot appear after forge:down")
		}
		p.sawUp = true
	case "down":
		if len(fields) != 1 {
			return errors.New("forge:down does not accept arguments")
		}
		if p.file.HasDown {
			return errors.New("duplicate forge:down directive")
		}
		p.file.HasDown = true
	default:
		return fmt.Errorf("unknown forge directive %q", fields[0])
	}
	return nil
}

func parseVersionedStem(stem string) (uint64, string, bool) {
	prefix, name, hasName := strings.Cut(stem, "_")
	version, err := strconv.ParseUint(prefix, 10, 64)
	if !hasName || name == "" || err != nil || version == 0 {
		return 0, "", false
	}
	return version, name, true
}

// NextVersion returns max(version)+1 across <version>_<name>.sql and non-test
// <version>_<name>.go files in dir. Non-versioned helper .go files are ignored.
func NextVersion(fsys fs.FS, dir string) (uint64, error) {
	if dir == "" {
		dir = "."
	}
	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return 0, fmt.Errorf("read migrations directory %q: %w", dir, err)
	}
	var maxVer uint64
	seen := make(map[uint64]string)
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if isLegacyFile(name) {
			return 0, fmt.Errorf("legacy migration %q is incompatible with a single-file catalog", path.Join(dir, name))
		}
		var stem string
		switch {
		case strings.HasSuffix(name, ".sql"):
			stem = strings.TrimSuffix(name, ".sql")
		case strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_test.go"):
			stem = strings.TrimSuffix(name, ".go")
		default:
			continue
		}
		ver, _, ok := parseVersionedStem(stem)
		if !ok {
			if strings.HasSuffix(name, ".sql") {
				return 0, fmt.Errorf("invalid migration filename %q: expected <positive version>_<name>.sql", name)
			}
			continue
		}
		if prev, dup := seen[ver]; dup {
			return 0, fmt.Errorf("duplicate migration version %d in %q and %q", ver, prev, name)
		}
		seen[ver] = name
		if ver > maxVer {
			maxVer = ver
		}
	}
	return maxVer + 1, nil
}

func isLegacyFile(filename string) bool {
	return strings.HasSuffix(filename, ".up.sql") || strings.HasSuffix(filename, ".down.sql")
}

// ParseCatalog reads single-file migrations from dir, ordered by numeric version.
// An empty dir means the FS root. Subdirectories and non-SQL files are skipped.
func ParseCatalog(fsys fs.FS, dir string) ([]ParsedFile, error) {
	if dir == "" {
		dir = "."
	}
	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return nil, fmt.Errorf("read migrations directory %q: %w", dir, err)
	}
	for _, entry := range entries {
		if !entry.IsDir() && isLegacyFile(entry.Name()) {
			return nil, fmt.Errorf("legacy migration %q is incompatible with a single-file catalog", path.Join(dir, entry.Name()))
		}
	}
	var files []ParsedFile
	versions := make(map[uint64]string)
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".sql") {
			continue
		}
		filename := path.Join(dir, name)
		content, err := fs.ReadFile(fsys, filename)
		if err != nil {
			return nil, fmt.Errorf("read migration %q: %w", filename, err)
		}
		file, err := ParseFile(name, string(content))
		if err != nil {
			return nil, err
		}
		if previous, ok := versions[file.Version]; ok {
			return nil, fmt.Errorf("duplicate migration version %d in %q and %q", file.Version, previous, name)
		}
		versions[file.Version] = name
		files = append(files, file)
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Version < files[j].Version })
	return files, nil
}

// UpChecksum hashes the effective transaction mode and up SQL, normalizing
// CRLF line endings and trimming outer whitespace.
func UpChecksum(txMode TxMode, upSQL string) string {
	if txMode == "" {
		txMode = TxModeFile
	}
	normalized := strings.TrimSpace(strings.ReplaceAll(upSQL, "\r\n", "\n"))
	return fmt.Sprintf("%x", sha256.Sum256([]byte("txmode:"+string(txMode)+"\n"+normalized)))
}

// RenderFile formats a migration with a header for TxModeNone and a down
// directive when downSQL contains non-whitespace text.
func RenderFile(upSQL, downSQL string, txMode TxMode) string {
	var out strings.Builder
	if txMode == TxModeNone {
		out.WriteString("-- forge:txmode none\n\n")
	}
	out.WriteString(upSQL)
	if strings.TrimSpace(downSQL) != "" {
		out.WriteString("\n\n-- forge:down\n")
		out.WriteString(downSQL)
		out.WriteByte('\n')
	}
	return out.String()
}
