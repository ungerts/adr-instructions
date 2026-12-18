package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/ungerts/adr-instructions/internal/instructions"
)

const acceptedADR = `---
status: accepted
---

# Use PostgreSQL

## Context and Problem Statement

We need a database.

## Decision Outcome

Chosen option: PostgreSQL.

### Consequences

- Migrations are versioned.

### Confirmation

Integration tests use PostgreSQL.
`

const proposedADR = `---
status: proposed
---

# Use Kafka

## Decision Outcome

Kafka for events.
`

type result struct {
	stdout, stderr string
	code           int
}

func run(t *testing.T, stdin io.Reader, args ...string) result {
	t.Helper()
	if stdin == nil {
		stdin = failingReader{t}
	}
	var out, errOut bytes.Buffer
	code := Execute(args, stdin, &out, &errOut)
	return result{out.String(), errOut.String(), code}
}

// failingReader fails the test when read: commands must never read standard
// input implicitly.
type failingReader struct{ t *testing.T }

func (r failingReader) Read([]byte) (int, error) {
	r.t.Error("standard input was read unexpectedly")
	return 0, io.EOF
}

type errReader struct{}

func (errReader) Read([]byte) (int, error) { return 0, errors.New("read failure") }

type errWriter struct{}

func (errWriter) Write([]byte) (int, error) { return 0, errors.New("broken pipe") }

// partialWriter accepts the first limit bytes and then fails, like a pipe
// that is closed by the reader mid-stream.
type partialWriter struct {
	buf   bytes.Buffer
	limit int
}

func (w *partialWriter) Write(p []byte) (int, error) {
	room := w.limit - w.buf.Len()
	if room >= len(p) {
		return w.buf.Write(p)
	}
	if room > 0 {
		w.buf.Write(p[:room])
	}
	return max(room, 0), errors.New("short write: downstream closed")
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

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// newRepo creates a repository with one accepted and one proposed ADR.
func newRepo(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "docs", "decisions", "0001-use-postgresql.md"), acceptedADR)
	writeFile(t, filepath.Join(root, "docs", "decisions", "events", "0002-use-kafka.md"), proposedADR)
	return root
}

// snapshot returns the entries below root: file content and modification
// time, and directory existence. (Directory modification times are not
// compared; Windows updates them lazily after files were created.)
func snapshot(t *testing.T, root string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			files[path] = "dir"
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		files[path] = readFile(t, path) + "|" + info.ModTime().String()
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func assertCode(t *testing.T, r result, want int) {
	t.Helper()
	if r.code != want {
		t.Fatalf("exit code %d, want %d\nstdout:\n%s\nstderr:\n%s", r.code, want, r.stdout, r.stderr)
	}
}

func TestHelpAndVersion(t *testing.T) {
	r := run(t, nil, "--help")
	assertCode(t, r, 0)
	for _, cmd := range []string{"extract", "generate", "check", "validate", "completion"} {
		if !strings.Contains(r.stdout, cmd) {
			t.Errorf("help does not mention %s", cmd)
		}
	}
	r = run(t, nil, "--version")
	assertCode(t, r, 0)
	if r.stdout != "adr-instructions dev\n" {
		t.Errorf("version output %q", r.stdout)
	}
	for _, cmd := range []string{"extract", "generate", "check", "validate"} {
		r = run(t, nil, cmd, "--help")
		assertCode(t, r, 0)
		if !strings.Contains(r.stdout, "Examples:") {
			t.Errorf("%s help has no examples", cmd)
		}
	}
}

func TestInvalidArguments(t *testing.T) {
	tests := [][]string{
		{"extract"},
		{"extract", "a.md", "b.md"},
		{"extract", "-", "--format", "yaml"},
		{"extract", "-", "--output", "out.md"},
		{"generate", "extra"},
		{"generate", "--unknown-flag"},
		{"nope"},
	}
	for _, args := range tests {
		r := run(t, nil, args...)
		if r.code != ExitError || r.stdout != "" || !strings.Contains(r.stderr, "--help' for usage") {
			t.Errorf("%v: code=%d stdout=%q stderr=%q", args, r.code, r.stdout, r.stderr)
		}
		if strings.Count(r.stderr, "Error:") != 1 {
			t.Errorf("%v: error reported %d times: %q", args, strings.Count(r.stderr, "Error:"), r.stderr)
		}
	}
}

func TestExtractMarkdownFromFile(t *testing.T) {
	root := newRepo(t)
	path := filepath.Join(root, "docs", "decisions", "0001-use-postgresql.md")
	r := run(t, nil, "extract", path, "--root", root)
	assertCode(t, r, 0)
	want := "### Use PostgreSQL\n\nSource: `docs/decisions/0001-use-postgresql.md`\n\n#### Decision\n\nChosen option: PostgreSQL.\n\n#### Consequences\n\n- Migrations are versioned.\n\n#### Confirmation\n\nIntegration tests use PostgreSQL.\n"
	if r.stdout != want {
		t.Errorf("stdout:\n%s\nwant:\n%s", r.stdout, want)
	}
	if r.stderr != "" {
		t.Errorf("unexpected stderr %q", r.stderr)
	}
}

func TestExtractFileAndStdinAreEquivalent(t *testing.T) {
	root := newRepo(t)
	path := filepath.Join(root, "docs", "decisions", "0001-use-postgresql.md")
	fromFile := run(t, nil, "extract", path, "--root", root, "--format", "json")
	fromStdin := run(t, strings.NewReader(acceptedADR), "extract", "-", "--root", root,
		"--source-name", "docs/decisions/0001-use-postgresql.md", "--format", "json")
	assertCode(t, fromFile, 0)
	assertCode(t, fromStdin, 0)
	if fromFile.stdout != fromStdin.stdout {
		t.Errorf("file and stdin JSON differ:\n%s\n%s", fromFile.stdout, fromStdin.stdout)
	}
	var decoded instructions.DecisionJSON
	if err := json.Unmarshal([]byte(fromStdin.stdout), &decoded); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if decoded.Decision != "Chosen option: PostgreSQL." || decoded.Status != "accepted" {
		t.Errorf("decoded %+v", decoded)
	}

	// Without --source-name the source is "stdin"; CRLF input projects identically.
	plain := run(t, strings.NewReader(strings.ReplaceAll(acceptedADR, "\n", "\r\n")), "extract", "-", "--root", root, "--format", "json")
	assertCode(t, plain, 0)
	var p instructions.DecisionJSON
	if err := json.Unmarshal([]byte(plain.stdout), &p); err != nil {
		t.Fatal(err)
	}
	if p.Source != "stdin" {
		t.Errorf("default source = %q", p.Source)
	}
	p.Source = decoded.Source
	if !reflect.DeepEqual(p, decoded) {
		t.Errorf("CRLF projection differs: %+v", p)
	}
}

func TestExtractExcludedADR(t *testing.T) {
	r := run(t, strings.NewReader(proposedADR), "extract", "-", "--root", t.TempDir())
	assertCode(t, r, 0)
	if r.stdout != "" || !strings.Contains(r.stderr, "status-excluded") {
		t.Errorf("stdout=%q stderr=%q", r.stdout, r.stderr)
	}
	r = run(t, strings.NewReader(proposedADR), "extract", "-", "--root", t.TempDir(), "--format", "json")
	assertCode(t, r, 0)
	if r.stdout != "null\n" {
		t.Errorf("stdout=%q", r.stdout)
	}
	r = run(t, strings.NewReader(proposedADR), "extract", "-", "--root", t.TempDir(), "--include-non-accepted")
	assertCode(t, r, 0)
	if !strings.Contains(r.stdout, "Status: `proposed`") {
		t.Errorf("status not visible: %q", r.stdout)
	}
	r = run(t, strings.NewReader(proposedADR), "extract", "-", "--root", t.TempDir(), "--accepted-status", "proposed")
	assertCode(t, r, 0)
	if !strings.Contains(r.stdout, "### Use Kafka") || !strings.Contains(r.stdout, "Status: `proposed`") {
		t.Errorf("custom accepted status: %q", r.stdout)
	}
}

func TestExtractInvalidInput(t *testing.T) {
	for _, in := range []string{"", "no title\n", "# T\n\n## Context\n", "# T\xff\n"} {
		r := run(t, strings.NewReader(in), "extract", "-", "--root", t.TempDir(), "--format", "json")
		assertCode(t, r, ExitError)
		if r.stdout != "" || !strings.Contains(r.stderr, "error: stdin") {
			t.Errorf("input %q: stdout=%q stderr=%q", in, r.stdout, r.stderr)
		}
	}
}

func TestExtractStreamFailures(t *testing.T) {
	r := run(t, errReader{}, "extract", "-", "--root", t.TempDir())
	assertCode(t, r, ExitError)
	if !strings.Contains(r.stderr, "read failure") {
		t.Errorf("stderr=%q", r.stderr)
	}

	var errOut bytes.Buffer
	code := Execute([]string{"extract", "-", "--root", t.TempDir()}, strings.NewReader(acceptedADR), errWriter{}, &errOut)
	if code != ExitError || !strings.Contains(errOut.String(), "broken pipe") {
		t.Errorf("code=%d stderr=%q", code, errOut.String())
	}
}

func TestExtractSourceNameValidation(t *testing.T) {
	root := newRepo(t)
	path := filepath.Join(root, "docs", "decisions", "0001-use-postgresql.md")
	for _, args := range [][]string{
		{"extract", path, "--source-name", "x.md"},
		{"extract", "-", "--source-name", ""},
		{"extract", "-", "--source-name", "a\nb"},
	} {
		r := run(t, strings.NewReader(acceptedADR), args...)
		if r.code != ExitError || r.stdout != "" {
			t.Errorf("%v: code=%d stdout=%q", args, r.code, r.stdout)
		}
	}
}

func TestGenerateToStdout(t *testing.T) {
	root := newRepo(t)
	writeFile(t, filepath.Join(root, ".github", "copilot-instructions.md"), "garbage "+instructions.StartMarker)
	before := snapshot(t, root)

	r := run(t, nil, "generate", "--root", root, "--output", "-")
	assertCode(t, r, 0)
	if !strings.HasPrefix(r.stdout, "## Architecture Decisions\n") || strings.Contains(r.stdout, "adr-instructions:") {
		t.Errorf("unexpected stdout:\n%s", r.stdout)
	}
	if strings.Contains(r.stdout, "Use Kafka") {
		t.Error("proposed ADR included")
	}
	again := run(t, nil, "generate", "--root", root, "--output", "-")
	if again.stdout != r.stdout {
		t.Error("stdout generation is not deterministic")
	}

	j := run(t, nil, "generate", "--root", root, "--output", "-", "--format", "json", "--include-non-accepted")
	assertCode(t, j, 0)
	var coll instructions.CollectionJSON
	if err := json.Unmarshal([]byte(j.stdout), &coll); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, j.stdout)
	}
	if len(coll.Decisions) != 2 || coll.Decisions[1].Status != "proposed" {
		t.Errorf("decisions %+v", coll.Decisions)
	}

	if after := snapshot(t, root); !reflect.DeepEqual(before, after) {
		t.Error("stdout generation modified the filesystem")
	}
}

func TestGenerateFromStdin(t *testing.T) {
	root := t.TempDir()
	r := run(t, strings.NewReader(acceptedADR), "generate", "--root", root, "--source", "-", "--output", "-",
		"--source-name", "docs/decisions/0001.md")
	assertCode(t, r, 0)
	if !strings.Contains(r.stdout, "Source: `docs/decisions/0001.md`") {
		t.Errorf("stdout:\n%s", r.stdout)
	}
	entries, _ := os.ReadDir(root)
	if len(entries) != 0 {
		t.Errorf("files created: %v", entries)
	}

	r = run(t, strings.NewReader("# broken\n"), "generate", "--root", root, "--source", "-", "--output", "-")
	assertCode(t, r, ExitError)
	if r.stdout != "" {
		t.Errorf("partial output on failure: %q", r.stdout)
	}
}

func TestGenerateStdoutConflicts(t *testing.T) {
	root := newRepo(t)
	for _, extra := range [][]string{
		{"--target", "agents-md"},
		{"--dry-run"},
		{"--write-mode", "replace-file"},
		{"--initialize-managed-section"},
		{"--overwrite-existing-file"},
	} {
		args := append([]string{"generate", "--root", root, "--output", "-"}, extra...)
		r := run(t, nil, args...)
		if r.code != ExitError || r.stdout != "" {
			t.Errorf("%v accepted: %+v", extra, r)
		}
	}
	r := run(t, nil, "generate", "--root", root, "--format", "json")
	assertCode(t, r, ExitError)
	r = run(t, nil, "generate", "--root", root, "--target", "agents-md", "--target", "claude-code", "--output", "x.md")
	assertCode(t, r, ExitError)
	r = run(t, nil, "generate", "--root", root, "--source-name", "x.md")
	assertCode(t, r, ExitError)
}

func TestGenerateTargets(t *testing.T) {
	root := newRepo(t)
	r := run(t, nil, "generate", "--root", root, "--target", "agents-md", "--target", "claude-code", "--target", "agents-md")
	assertCode(t, r, 0)
	agents := readFile(t, filepath.Join(root, "AGENTS.md"))
	claude := readFile(t, filepath.Join(root, "CLAUDE.md"))
	if agents != claude {
		t.Error("targets have different content")
	}
	stdout := run(t, nil, "generate", "--root", root, "--output", "-").stdout
	if agents != instructions.ManagedBlock(stdout, instructions.StyleDefault) {
		t.Errorf("file content is not the managed block of the canonical body:\n%s", agents)
	}
	if _, err := os.Stat(filepath.Join(root, ".github")); err == nil {
		t.Error("default target written although targets were given")
	}

	// Second run: nothing is rewritten.
	before := snapshot(t, root)
	time.Sleep(10 * time.Millisecond)
	r = run(t, nil, "generate", "--root", root, "--target", "agents-md", "--target", "claude-code")
	assertCode(t, r, 0)
	if !strings.Contains(r.stderr, "AGENTS.md: unchanged") {
		t.Errorf("stderr=%q", r.stderr)
	}
	if after := snapshot(t, root); !reflect.DeepEqual(before, after) {
		t.Error("unchanged files were rewritten")
	}
}

func TestGenerateDefaultTarget(t *testing.T) {
	root := newRepo(t)
	assertCode(t, run(t, nil, "generate", "--root", root), 0)
	if !strings.Contains(readFile(t, filepath.Join(root, ".github", "copilot-instructions.md")), "### Use PostgreSQL") {
		t.Error("default target not generated")
	}
}

func TestGeneratePreservesManualContent(t *testing.T) {
	root := newRepo(t)
	manual := "# Project\r\n\r\nManual rules.\r\n\r\n" + instructions.StartMarker + "\r\nold\r\n" + instructions.EndMarker + "\r\n\r\n## Footer\r\nno newline at end"
	path := filepath.Join(root, "CLAUDE.md")
	writeFile(t, path, manual)
	assertCode(t, run(t, nil, "generate", "--root", root, "--target", "claude-code"), 0)
	got := readFile(t, path)
	if !strings.HasPrefix(got, "# Project\r\n\r\nManual rules.\r\n\r\n"+instructions.StartMarker+"\r\n") ||
		!strings.HasSuffix(got, instructions.EndMarker+"\r\n\r\n## Footer\r\nno newline at end") {
		t.Errorf("manual content not preserved:\n%q", got)
	}
	if strings.Contains(strings.ReplaceAll(got, "\r\n", ""), "\n") {
		t.Error("mixed line endings introduced")
	}
}

func TestGenerateProtectsManualFilesAndValidatesAllTargetsFirst(t *testing.T) {
	root := newRepo(t)
	writeFile(t, filepath.Join(root, "CLAUDE.md"), "# Manual\n")
	before := snapshot(t, root)
	r := run(t, nil, "generate", "--root", root, "--target", "agents-md", "--target", "claude-code")
	assertCode(t, r, ExitError)
	if !strings.Contains(r.stderr, "CLAUDE.md") || !strings.Contains(r.stderr, "no files were modified") {
		t.Errorf("stderr=%q", r.stderr)
	}
	if after := snapshot(t, root); !reflect.DeepEqual(before, after) {
		t.Error("files modified although preflight failed")
	}

	r = run(t, nil, "generate", "--root", root, "--target", "claude-code", "--initialize-managed-section")
	assertCode(t, r, 0)
	got := readFile(t, filepath.Join(root, "CLAUDE.md"))
	if !strings.HasPrefix(got, "# Manual\n\n"+instructions.StartMarker+"\n") {
		t.Errorf("initialization result:\n%s", got)
	}
}

func TestGenerateMalformedManagedSection(t *testing.T) {
	root := newRepo(t)
	writeFile(t, filepath.Join(root, "AGENTS.md"), instructions.EndMarker+"\n"+instructions.StartMarker+"\n")
	r := run(t, nil, "generate", "--root", root, "--target", "agents-md", "--overwrite-existing-file")
	assertCode(t, r, ExitError)
	if !strings.Contains(r.stderr, "end marker appears before start marker") {
		t.Errorf("stderr=%q", r.stderr)
	}
}

func TestGenerateReplaceFileMode(t *testing.T) {
	root := newRepo(t)
	writeFile(t, filepath.Join(root, "AGENTS.md"), "# Manual\n")
	r := run(t, nil, "generate", "--root", root, "--target", "agents-md", "--write-mode", "replace-file")
	assertCode(t, r, ExitError)
	r = run(t, nil, "generate", "--root", root, "--target", "agents-md", "--write-mode", "replace-file", "--overwrite-existing-file")
	assertCode(t, r, 0)
	if got := readFile(t, filepath.Join(root, "AGENTS.md")); !strings.HasPrefix(got, instructions.GeneratedMarker+"\n\n## Architecture Decisions") {
		t.Errorf("content:\n%s", got)
	}
	assertCode(t, run(t, nil, "check", "--root", root, "--target", "agents-md", "--write-mode", "replace-file"), 0)
}

func TestGenerateDryRun(t *testing.T) {
	root := newRepo(t)
	writeFile(t, filepath.Join(root, "CLAUDE.md"), "# Manual\n\n"+instructions.StartMarker+"\nold\n"+instructions.EndMarker+"\n")
	before := snapshot(t, root)
	r := run(t, nil, "generate", "--root", root, "--target", "agents-md", "--target", "claude-code", "--dry-run")
	assertCode(t, r, 0)
	want := "AGENTS.md: would create\nCLAUDE.md: would update\nDry run: no files were modified.\n"
	if r.stdout != want {
		t.Errorf("stdout=%q, want %q", r.stdout, want)
	}
	if after := snapshot(t, root); !reflect.DeepEqual(before, after) {
		t.Error("dry run modified files")
	}

	// Dry run validates existing targets.
	writeFile(t, filepath.Join(root, "AGENTS.md"), "# Manual\n")
	r = run(t, nil, "generate", "--root", root, "--target", "agents-md", "--dry-run")
	assertCode(t, r, ExitError)
}

func TestGenerateCustomOutput(t *testing.T) {
	root := newRepo(t)
	r := run(t, nil, "generate", "--root", root, "--target", "agents-md", "--output", "custom/instructions.md")
	assertCode(t, r, 0)
	if !strings.Contains(readFile(t, filepath.Join(root, "custom", "instructions.md")), instructions.StartMarker) {
		t.Error("custom output not written")
	}
	for _, out := range []string{"../outside.md", "docs/decisions/0001-use-postgresql.md", "docs/decisions/AGENTS.md", "docs"} {
		r = run(t, nil, "generate", "--root", root, "--target", "agents-md", "--output", out)
		if r.code != ExitError {
			t.Errorf("output %q accepted", out)
		}
	}
}

func TestGenerateValidationFailureWritesNothing(t *testing.T) {
	root := newRepo(t)
	writeFile(t, filepath.Join(root, "docs", "decisions", "0003-broken.md"), "# Broken\n")
	before := snapshot(t, root)
	r := run(t, nil, "generate", "--root", root, "--target", "agents-md")
	assertCode(t, r, ExitError)
	if !strings.Contains(r.stderr, "missing-decision-outcome") {
		t.Errorf("stderr=%q", r.stderr)
	}
	if after := snapshot(t, root); !reflect.DeepEqual(before, after) {
		t.Error("files modified despite validation errors")
	}
	r = run(t, nil, "generate", "--root", root, "--output", "-")
	if r.code != ExitError || r.stdout != "" {
		t.Errorf("stdout generation with invalid ADR: %+v", r)
	}
}

func TestGenerateMarkerInjectionRejected(t *testing.T) {
	root := newRepo(t)
	writeFile(t, filepath.Join(root, "docs", "decisions", "0003-evil.md"),
		"# Evil\n\n## Decision Outcome\n\n```\n"+instructions.EndMarker+"\n```\n")
	r := run(t, nil, "generate", "--root", root, "--output", "-")
	assertCode(t, r, ExitError)
	if !strings.Contains(r.stderr, "managed-marker-in-content") {
		t.Errorf("stderr=%q", r.stderr)
	}
}

func TestWarningsAndFailOnWarnings(t *testing.T) {
	root := newRepo(t)
	writeFile(t, filepath.Join(root, "docs", "decisions", "0003-draft.md"), "---\nstatus: draft\n---\n# Draft\n\n## Decision Outcome\n\nx\n")
	r := run(t, nil, "generate", "--root", root, "--output", "-", "--format", "json")
	assertCode(t, r, 0)
	if !strings.Contains(r.stderr, "warning: docs/decisions/0003-draft.md: ") || !json.Valid([]byte(r.stdout)) {
		t.Errorf("stdout=%q stderr=%q", r.stdout, r.stderr)
	}
	r = run(t, nil, "generate", "--root", root, "--output", "-", "--fail-on-warnings")
	assertCode(t, r, ExitError)
	if r.stdout != "" {
		t.Error("output written despite failing warnings")
	}
	r = run(t, nil, "validate", "--root", root, "--fail-on-warnings")
	assertCode(t, r, ExitError)
}

func TestLineThresholdWarning(t *testing.T) {
	root := t.TempDir()
	long := "# Long\n\n## Decision Outcome\n\n" + strings.Repeat("- item\n", 250)
	writeFile(t, filepath.Join(root, "docs", "decisions", "0001-long.md"), long)
	r := run(t, nil, "generate", "--root", root, "--target", "claude-code", "--target", "agents-md", "--dry-run")
	assertCode(t, r, 0)
	if strings.Count(r.stderr, "line-threshold-exceeded") != 1 || !strings.Contains(r.stderr, "claude-code") {
		t.Errorf("stderr=%q", r.stderr)
	}
	r = run(t, nil, "generate", "--root", root, "--output", "-")
	if strings.Contains(r.stderr, "line-threshold") {
		t.Error("stdout mode applies target thresholds")
	}
	r = run(t, nil, "generate", "--root", root, "--target", "github-copilot", "--target", "agents-md", "--dry-run")
	if !strings.Contains(r.stderr, "overlapping-copilot-instructions") {
		t.Errorf("stderr=%q", r.stderr)
	}
}

func TestEmptyCollection(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "docs", "decisions"), 0o755); err != nil {
		t.Fatal(err)
	}
	r := run(t, nil, "generate", "--root", root, "--output", "-")
	assertCode(t, r, ExitError)
	r = run(t, nil, "generate", "--root", root, "--output", "-", "--allow-empty", "--format", "json")
	assertCode(t, r, 0)
	if r.stdout != "{\n  \"decisions\": []\n}\n" || !strings.Contains(r.stderr, "no-adrs-found") {
		t.Errorf("stdout=%q stderr=%q", r.stdout, r.stderr)
	}
	r = run(t, nil, "generate", "--root", filepath.Join(root, "missing"), "--output", "-")
	assertCode(t, r, ExitError)
}

func TestCheck(t *testing.T) {
	root := newRepo(t)
	r := run(t, nil, "check", "--root", root, "--target", "agents-md")
	assertCode(t, r, ExitDrift)
	if !strings.Contains(r.stderr, "AGENTS.md: missing") {
		t.Errorf("stderr=%q", r.stderr)
	}

	assertCode(t, run(t, nil, "generate", "--root", root, "--target", "agents-md", "--target", "claude-code"), 0)
	before := snapshot(t, root)
	r = run(t, nil, "check", "--root", root, "--target", "agents-md", "--target", "claude-code")
	assertCode(t, r, 0)
	if r.stdout != "" {
		t.Errorf("check wrote stdout %q", r.stdout)
	}

	// Manual edits outside the managed section are not drift.
	agents := filepath.Join(root, "AGENTS.md")
	writeFile(t, agents, "# Added manually\n\n"+readFile(t, agents)+"\nMore.\n")
	assertCode(t, run(t, nil, "check", "--root", root, "--target", "agents-md"), 0)

	// Changing an ADR decision causes drift in every target.
	adr := filepath.Join(root, "docs", "decisions", "0001-use-postgresql.md")
	writeFile(t, adr, strings.Replace(acceptedADR, "Chosen option: PostgreSQL.", "Chosen option: SQLite.", 1))
	r = run(t, nil, "check", "--root", root, "--target", "agents-md", "--target", "claude-code", "--show-diff")
	assertCode(t, r, ExitDrift)
	if !strings.Contains(r.stderr, "AGENTS.md: stale") || !strings.Contains(r.stderr, "CLAUDE.md: stale") ||
		!strings.Contains(r.stderr, "-Chosen option: PostgreSQL.\n+Chosen option: SQLite.") {
		t.Errorf("stderr=%q", r.stderr)
	}
	delete(before, agents)
	delete(before, adr)
	after := snapshot(t, root)
	delete(after, agents)
	delete(after, adr)
	if !reflect.DeepEqual(before, after) {
		t.Error("check modified files")
	}
}

func TestCheckFailures(t *testing.T) {
	root := newRepo(t)
	writeFile(t, filepath.Join(root, "AGENTS.md"), instructions.StartMarker+"\n")
	writeFile(t, filepath.Join(root, "CLAUDE.md"), "# Manual\n")
	r := run(t, nil, "check", "--root", root, "--target", "agents-md", "--target", "claude-code")
	assertCode(t, r, ExitError)
	if !strings.Contains(r.stderr, "AGENTS.md: error") || !strings.Contains(r.stderr, "CLAUDE.md: error") {
		t.Errorf("not all targets reported: %q", r.stderr)
	}
	r = run(t, nil, "check", "--root", root, "--output", "-")
	assertCode(t, r, ExitError)
	writeFile(t, filepath.Join(root, "docs", "decisions", "0003-broken.md"), "no title")
	r = run(t, nil, "check", "--root", root, "--target", "agents-md")
	assertCode(t, r, ExitError)
}

func TestValidate(t *testing.T) {
	root := newRepo(t)
	r := run(t, nil, "validate", "--root", root)
	assertCode(t, r, 0)
	if r.stdout != "" || !strings.Contains(r.stderr, "Validated 2 ADR file(s): 0 error(s), 0 warning(s).") {
		t.Errorf("stdout=%q stderr=%q", r.stdout, r.stderr)
	}

	r = run(t, strings.NewReader("# T\n"), "validate", "-", "--root", root, "--source-name", "docs/x.md")
	assertCode(t, r, ExitError)
	if !strings.Contains(r.stderr, "error: docs/x.md: document has no '## Decision Outcome' section [missing-decision-outcome]") {
		t.Errorf("stderr=%q", r.stderr)
	}

	path := filepath.Join(root, "docs", "decisions", "0001-use-postgresql.md")
	assertCode(t, run(t, nil, "validate", path, "--root", root), 0)
	assertCode(t, run(t, strings.NewReader(acceptedADR), "validate", "--root", root, "--source", "-"), 0)

	r = run(t, nil, "validate", path, "--root", root, "--source", "docs")
	assertCode(t, r, ExitError)

	// Errors in all files are reported, not only the first.
	writeFile(t, filepath.Join(root, "docs", "decisions", "0003-a.md"), "# A\n")
	writeFile(t, filepath.Join(root, "docs", "decisions", "0004-b.md"), "")
	r = run(t, nil, "validate", "--root", root)
	assertCode(t, r, ExitError)
	if !strings.Contains(r.stderr, "0003-a.md") || !strings.Contains(r.stderr, "0004-b.md") {
		t.Errorf("stderr=%q", r.stderr)
	}
}

func TestDuplicateDiagnostics(t *testing.T) {
	root := newRepo(t)
	writeFile(t, filepath.Join(root, "docs", "decisions", "0001-other.md"), acceptedADR)
	r := run(t, nil, "validate", "--root", root)
	assertCode(t, r, 0)
	if !strings.Contains(r.stderr, "duplicate-identifier") || !strings.Contains(r.stderr, "duplicate-title") {
		t.Errorf("stderr=%q", r.stderr)
	}
}

func TestConfigurationPrecedence(t *testing.T) {
	root := newRepo(t)
	writeFile(t, filepath.Join(root, ".adr-instructions.yaml"), "targets: [agents-md]\nincludeNonAccepted: true\nexclude: ['events/**']\n")

	assertCode(t, run(t, nil, "generate", "--root", root), 0)
	agents := readFile(t, filepath.Join(root, "AGENTS.md"))
	if !strings.Contains(agents, "Status: `accepted`") || strings.Contains(agents, "Use Kafka") {
		t.Errorf("configuration not applied:\n%s", agents)
	}
	if _, err := os.Stat(filepath.Join(root, ".github")); err == nil {
		t.Error("default target used despite configuration")
	}

	// Flags override configuration, including explicit false and list replacement.
	r := run(t, nil, "generate", "--root", root, "--output", "-", "--include-non-accepted=false", "--exclude", "nothing/**")
	assertCode(t, r, 0)
	if strings.Contains(r.stdout, "Status:") || strings.Contains(r.stdout, "Use Kafka") {
		t.Errorf("flags did not override configuration:\n%s", r.stdout)
	}
	assertCode(t, run(t, nil, "generate", "--root", root, "--target", "claude-code"), 0)
	if _, err := os.Stat(filepath.Join(root, "CLAUDE.md")); err != nil {
		t.Error("--target did not override configured targets")
	}

	writeFile(t, filepath.Join(root, "other.yaml"), "source: elsewhere\n")
	r = run(t, nil, "validate", "--root", root, "--config", "other.yaml")
	assertCode(t, r, ExitError)
	if !strings.Contains(r.stderr, "elsewhere") {
		t.Errorf("explicit config not used: %q", r.stderr)
	}
	r = run(t, nil, "validate", "--root", root, "--config", "missing.yaml")
	assertCode(t, r, ExitError)

	writeFile(t, filepath.Join(root, ".adr-instructions.yaml"), "target: agents-md\n")
	r = run(t, nil, "validate", "--root", root)
	assertCode(t, r, ExitError)
	if !strings.Contains(r.stderr, "field target not found") {
		t.Errorf("unknown key not reported: %q", r.stderr)
	}
}

func TestFailOnWarningsFromConfigCanBeDisabledByFlag(t *testing.T) {
	root := newRepo(t)
	writeFile(t, filepath.Join(root, "docs", "decisions", "0003-draft.md"), "---\nstatus: draft\n---\n# Draft\n\n## Decision Outcome\n\nx\n")
	writeFile(t, filepath.Join(root, ".adr-instructions.yaml"), "failOnWarnings: true\n")
	assertCode(t, run(t, nil, "validate", "--root", root), ExitError)
	assertCode(t, run(t, nil, "validate", "--root", root, "--fail-on-warnings=false"), 0)
}

func TestPartialStdoutWriteIsReportedAsFailure(t *testing.T) {
	root := newRepo(t)
	for _, args := range [][]string{
		{"extract", "-", "--root", root},
		{"generate", "--root", root, "--output", "-"},
		{"generate", "--root", root, "--output", "-", "--format", "json"},
	} {
		w := &partialWriter{limit: 10}
		var errOut bytes.Buffer
		code := Execute(args, strings.NewReader(acceptedADR), w, &errOut)
		if code != ExitError {
			t.Errorf("%v: exit code %d after partial write, want %d", args, code, ExitError)
		}
		if w.buf.Len() != 10 {
			t.Errorf("%v: writer received %d bytes", args, w.buf.Len())
		}
		if !strings.Contains(errOut.String(), "short write") {
			t.Errorf("%v: write error not reported: %q", args, errOut.String())
		}
	}
}

func TestGenerateTreatsExistingEmptyFileAsNew(t *testing.T) {
	root := newRepo(t)
	path := filepath.Join(root, "AGENTS.md")
	writeFile(t, path, "")
	r := run(t, nil, "check", "--root", root, "--target", "agents-md")
	assertCode(t, r, ExitDrift)
	if !strings.Contains(r.stderr, "AGENTS.md: stale") {
		t.Errorf("stderr=%q", r.stderr)
	}
	r = run(t, nil, "generate", "--root", root, "--target", "agents-md")
	assertCode(t, r, 0)
	if got := readFile(t, path); !strings.HasPrefix(got, instructions.StartMarker+"\n") {
		t.Errorf("content:\n%s", got)
	}
	assertCode(t, run(t, nil, "check", "--root", root, "--target", "agents-md"), 0)
}
