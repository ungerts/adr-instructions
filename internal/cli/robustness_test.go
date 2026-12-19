package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/ungerts/adr-instructions/internal/instructions"
)

func TestGenerateNeverDropsManualText(t *testing.T) {
	root := newRepo(t)
	path := filepath.Join(root, "AGENTS.md")
	gen := func(extra ...string) result {
		return run(t, nil, append([]string{"generate", "--root", root, "--target", "agents-md"}, extra...)...)
	}
	writeFile(t, path, "# Mine\n")
	assertCode(t, gen("--initialize-managed-section"), 0)
	withSection := readFile(t, path)
	noMarkers := strings.NewReplacer(instructions.StartMarker+"\n", "", instructions.EndMarker+"\n", "").Replace(withSection)
	for name, tc := range map[string]struct {
		content string
		args    []string
	}{
		"section markers deleted": {noMarkers, nil},
		"switch to replace-file":  {withSection, []string{"--write-mode", "replace-file"}},
	} {
		writeFile(t, path, tc.content)
		check := run(t, nil, append([]string{"check", "--root", root, "--target", "agents-md"}, tc.args...)...)
		assertCode(t, check, ExitError)
		assertCode(t, gen(tc.args...), ExitError)
		if got := readFile(t, path); got != tc.content {
			t.Errorf("%s: file changed:\n%s", name, got)
		}
	}
}

func TestGenerateRejectsUnclosedBlockAndMetadataMarkers(t *testing.T) {
	for name, doc := range map[string]string{
		"unclosed-block":            acceptedADR + "\n```sh\nmake\n",
		"managed-marker-in-content": strings.Replace(acceptedADR, "status: accepted", "status: accepted\ndate: \""+instructions.EndMarker+"\"", 1),
	} {
		root := newRepo(t)
		writeFile(t, filepath.Join(root, "docs", "decisions", "0009-x.md"), doc)
		before := snapshot(t, root)
		r := run(t, nil, "generate", "--root", root, "--target", "agents-md", "--show-metadata")
		assertCode(t, r, ExitError)
		if !strings.Contains(r.stderr, "["+name+"]") || !reflect.DeepEqual(before, snapshot(t, root)) {
			t.Errorf("%s: %+v", name, r)
		}
	}
}

func TestEmptyPathFlagsAreRejected(t *testing.T) {
	root := newRepo(t)
	before := snapshot(t, root)
	for _, args := range [][]string{
		{"generate", "--output", ""}, {"check", "--output", ""}, {"generate", "--config", ""}, {"validate", "--config", ""},
	} {
		r := run(t, nil, append(args, "--root", root)...)
		if r.code != ExitError || !strings.Contains(r.stderr, "must not be empty") {
			t.Errorf("%v: %+v", args, r)
		}
	}
	if !reflect.DeepEqual(before, snapshot(t, root)) {
		t.Error("files were modified")
	}
}

func TestTextDiagnosticsEscapeControlCharacters(t *testing.T) {
	r := run(t, strings.NewReader("# T\n\n## Decision Outcome\n\nx\n\n### \x1b[31mRed\u009b\n\ny\n"), "validate", "-")
	if strings.ContainsAny(r.stderr, "\x1b\u009b") || !strings.Contains(r.stderr, `\x1b[31mRed\u009b`) {
		t.Errorf("stderr = %q", r.stderr)
	}
}

func TestWriteTargetDetectsConcurrentChange(t *testing.T) {
	path := filepath.Join(t.TempDir(), "AGENTS.md")
	f := targetFile{path: path, display: "AGENTS.md"}
	writeFile(t, path, "new")
	for name, p := range map[string]pendingWrite{
		"modified": {file: f, existing: []byte("old"), content: []byte("x")},
		"created":  {file: f, existing: nil, content: []byte("x")},
	} {
		if err := writeTarget(p); err == nil || !strings.Contains(err.Error(), "changed while generating") {
			t.Errorf("%s: %v", name, err)
		}
		if readFile(t, path) != "new" {
			t.Errorf("%s: file overwritten", name)
		}
	}
}

func TestSourceBelowLinkedParentIsRejected(t *testing.T) {
	outside := newRepo(t)
	root := t.TempDir()
	link, target := filepath.Join(root, "docs"), filepath.Join(outside, "docs")
	if runtime.GOOS == "windows" {
		// Junctions need no privilege, unlike symbolic links.
		if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err != nil {
			t.Skipf("junctions unavailable: %v: %s", err, out)
		}
	} else if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	r := run(t, nil, "generate", "--root", root, "--output", "-")
	if r.code != ExitError || r.stdout != "" || !strings.Contains(r.stderr, "link") {
		t.Errorf("source outside the root was read: %+v", r)
	}
}
