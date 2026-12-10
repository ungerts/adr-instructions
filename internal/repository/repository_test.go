package repository

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func TestMatch(t *testing.T) {
	tests := []struct {
		pattern, name string
		want          bool
	}{
		{"**/*.md", "a.md", true},
		{"**/*.md", "x/y/a.md", true},
		{"**/*.md", "a.txt", false},
		{"*.md", "a.md", true},
		{"*.md", "x/a.md", false},
		{"**/template.md", "template.md", true},
		{"**/template.md", "a/b/template.md", true},
		{"api/**", "api/x/y.md", true},
		{"api/**", "other/x.md", false},
		{"**/adr-template*.md", "x/adr-template-v2.md", true},
		{"a/**/b.md", "a/b.md", true},
		{"a/**/b.md", "a/x/y/b.md", true},
		{"?.md", "a.md", true},
		{"[0-9]*.md", "0001.md", true},
		{"**/*.MD", "a.md", false},
	}
	for _, tt := range tests {
		if err := ValidatePattern(tt.pattern); err != nil {
			t.Fatal(err)
		}
		if got := Match(tt.pattern, tt.name); got != tt.want {
			t.Errorf("Match(%q, %q) = %v, want %v", tt.pattern, tt.name, got, tt.want)
		}
	}
	for _, bad := range []string{"", "[", `a\b`} {
		if ValidatePattern(bad) == nil {
			t.Errorf("ValidatePattern(%q) accepted invalid pattern", bad)
		}
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func newScope(t *testing.T) Scope {
	root := t.TempDir()
	src := filepath.Join(root, "docs", "decisions")
	for _, f := range []string{"0002-b.md", "0001-a.md", "api/0003-c.md", "README.md", "templates/template.md", "notes.txt"} {
		writeFile(t, filepath.Join(src, filepath.FromSlash(f)), "x")
	}
	return Scope{Root: root, SourceDir: src, Include: []string{"**/*.md"}, Exclude: []string{"**/README.md", "templates/**"}}
}

func sources(docs []Document) []string {
	var s []string
	for _, d := range docs {
		s = append(s, d.Source)
	}
	return s
}

func TestDiscoverIsRecursiveFilteredAndSorted(t *testing.T) {
	scope := newScope(t)
	docs, diags, err := scope.Discover()
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"docs/decisions/0001-a.md", "docs/decisions/0002-b.md", "docs/decisions/api/0003-c.md"}
	if got := sources(docs); !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if len(diags) != 0 {
		t.Errorf("unexpected diagnostics %v", diags)
	}
	if docs[2].SourceRel != "api/0003-c.md" || !filepath.IsAbs(docs[2].Path) {
		t.Errorf("unexpected document %+v", docs[2])
	}
}

func TestDiscoverErrors(t *testing.T) {
	scope := newScope(t)

	missing := scope
	missing.SourceDir = filepath.Join(scope.Root, "nope")
	if _, _, err := missing.Discover(); err == nil || !strings.Contains(err.Error(), "does not exist") {
		t.Errorf("missing dir: %v", err)
	}

	file := scope
	file.SourceDir = filepath.Join(scope.SourceDir, "0001-a.md")
	if _, _, err := file.Discover(); err == nil || !strings.Contains(err.Error(), "not a directory") {
		t.Errorf("file as dir: %v", err)
	}

	outside := scope
	outside.SourceDir = filepath.Dir(scope.Root)
	if _, _, err := outside.Discover(); err == nil || !strings.Contains(err.Error(), "outside") {
		t.Errorf("outside root: %v", err)
	}
}

func TestDiscoverEmptyDirectory(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "docs")
	if err := os.Mkdir(src, 0o755); err != nil {
		t.Fatal(err)
	}
	docs, _, err := Scope{Root: root, SourceDir: src, Include: []string{"**/*.md"}}.Discover()
	if err != nil || len(docs) != 0 {
		t.Errorf("got %v, %v", docs, err)
	}
}

func TestDiscoverSkipsSymlinks(t *testing.T) {
	scope := newScope(t)
	outside := filepath.Join(t.TempDir(), "outside.md")
	writeFile(t, outside, "secret")
	if err := os.Symlink(outside, filepath.Join(scope.SourceDir, "0009-link.md")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if err := os.Symlink(filepath.Dir(outside), filepath.Join(scope.SourceDir, "linkdir")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	docs, diags, err := scope.Discover()
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range docs {
		if strings.Contains(d.Source, "link") {
			t.Errorf("symlink followed: %v", d)
		}
	}
	if len(diags) != 1 || diags[0].Code != "symlink-skipped" || diags[0].Source != "docs/decisions/0009-link.md" {
		t.Errorf("diagnostics = %v", diags)
	}

	linked := scope
	linked.SourceDir = filepath.Join(scope.SourceDir, "linkdir")
	if _, _, err := linked.Discover(); err == nil || !strings.Contains(err.Error(), "symbolic link") {
		t.Errorf("symlinked source dir: %v", err)
	}
}

func TestSelects(t *testing.T) {
	scope := newScope(t)
	for path, want := range map[string]bool{
		filepath.Join(scope.SourceDir, "AGENTS.md"):          true,
		filepath.Join(scope.SourceDir, "README.md"):          false,
		filepath.Join(scope.Root, "AGENTS.md"):               false,
		filepath.Join(scope.SourceDir, "x", "notes.txt"):     false,
		filepath.Join(scope.SourceDir, "api", "CLAUDE.md"):   true,
		filepath.Join(scope.Root, "docs", "decisions-other"): false,
	} {
		if got := scope.Selects(path); got != want {
			t.Errorf("Selects(%s) = %v, want %v", path, got, want)
		}
	}
}

func TestReadAllRejectsOversizedInput(t *testing.T) {
	if _, err := ReadAll(bytes.NewReader(make([]byte, MaxDocumentSize+1))); err == nil {
		t.Error("oversized input accepted")
	}
	data, err := ReadAll(bytes.NewReader(make([]byte, MaxDocumentSize)))
	if err != nil || len(data) != MaxDocumentSize {
		t.Errorf("maximum-size input: %d, %v", len(data), err)
	}
}

func TestReadExisting(t *testing.T) {
	dir := t.TempDir()
	if data, err := ReadExisting(filepath.Join(dir, "missing.md")); data != nil || err != nil {
		t.Errorf("missing file: %v, %v", data, err)
	}
	empty := filepath.Join(dir, "empty.md")
	writeFile(t, empty, "")
	if data, err := ReadExisting(empty); data == nil || len(data) != 0 || err != nil {
		t.Errorf("empty file must be non-nil and empty: %v, %v", data, err)
	}
	if _, err := ReadExisting(dir); err == nil {
		t.Error("directory accepted")
	}
	if _, err := ReadRegularFile(dir); err == nil {
		t.Error("directory accepted by ReadRegularFile")
	}
}

func TestWriteFileAtomic(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nested", "dir", "AGENTS.md")
	if err := WriteFileAtomic(path, []byte("one")); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(path, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := WriteFileAtomic(path, []byte("two")); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "two" {
		t.Fatalf("content = %q, %v", data, err)
	}
	if runtime.GOOS != "windows" {
		info, _ := os.Stat(path)
		if info.Mode().Perm() != 0o600 {
			t.Errorf("permissions not preserved: %v", info.Mode().Perm())
		}
	}
	entries, _ := os.ReadDir(filepath.Dir(path))
	if len(entries) != 1 {
		t.Errorf("temporary files left behind: %v", entries)
	}
}

func TestWriteFileAtomicFailure(t *testing.T) {
	dir := t.TempDir()
	blocker := filepath.Join(dir, "file")
	writeFile(t, blocker, "x")
	if err := WriteFileAtomic(filepath.Join(blocker, "AGENTS.md"), []byte("x")); err == nil {
		t.Error("expected error when parent is a file")
	}
}

func TestResolvePathAndCheckOutputPath(t *testing.T) {
	root := t.TempDir()
	if _, err := ResolvePath(root, "../escape.md"); err == nil {
		t.Error("path traversal accepted")
	}
	p, err := ResolvePath(root, "a/../AGENTS.md")
	if err != nil || p != filepath.Join(root, "AGENTS.md") {
		t.Errorf("got %q, %v", p, err)
	}
	if err := CheckOutputPath(root, filepath.Join(root, "new", "AGENTS.md")); err != nil {
		t.Errorf("new path rejected: %v", err)
	}
	if err := os.Mkdir(filepath.Join(root, "dir.md"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := CheckOutputPath(root, filepath.Join(root, "dir.md")); err == nil {
		t.Error("directory accepted as output")
	}
	if err := CheckOutputPath(root, root); err == nil {
		t.Error("root accepted as output")
	}
	target := filepath.Join(t.TempDir(), "target")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(root, "link")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if err := CheckOutputPath(root, filepath.Join(root, "link", "AGENTS.md")); err == nil || !strings.Contains(err.Error(), "symbolic link") {
		t.Errorf("symlinked parent accepted: %v", err)
	}
}
