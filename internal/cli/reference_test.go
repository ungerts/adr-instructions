package cli

// Compatibility tests against fixtures of the reference Maven plugin
// (testdata/reference, Apache-2.0; see testdata/reference/NOTICE.md).

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ungerts/adr-instructions/internal/instructions"
)

// copyFixture copies testdata/reference/<name> into a temporary root.
func copyFixture(t *testing.T, name string) string {
	t.Helper()
	src := filepath.Join("..", "..", "testdata", "reference", name)
	root := t.TempDir()
	err := filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(src, path)
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		writeFile(t, filepath.Join(root, rel), string(data))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return root
}

// decisionBlocks returns the rendered ADR blocks: everything from the first
// "### " heading on, with LF line endings and without a trailing newline.
func decisionBlocks(t *testing.T, s string) string {
	t.Helper()
	s = strings.ReplaceAll(s, "\r\n", "\n")
	i := strings.Index(s, "\n### ")
	if i < 0 {
		t.Fatalf("no decision block in:\n%s", s)
	}
	return strings.TrimRight(s[i+1:], "\n")
}

// TestReferenceRenderedDecisionsMatch verifies that, for the reference
// fixtures, the rendered decision blocks are byte-identical to the plugin's
// expected output. The header differs deliberately (generated-marker text and
// one reworded sentence); see the README section on compatibility.
func TestReferenceRenderedDecisionsMatch(t *testing.T) {
	for _, name := range []string{"github-copilot-default", "claude-default", "agents-md-default"} {
		t.Run(name, func(t *testing.T) {
			root := copyFixture(t, name)
			r := run(t, nil, "generate", "--root", root, "--output", "-")
			assertCode(t, r, 0)
			expected := readFile(t, filepath.Join(root, "expected-managed.md"))
			if got, want := decisionBlocks(t, r.stdout), decisionBlocks(t, expected); got != want {
				t.Errorf("decision blocks differ:\n--- got ---\n%s\n--- want ---\n%s", got, want)
			}
		})
	}
}

// TestReferenceLegacyOutputIsMigrated uses the plugin's expected whole-file
// output as an existing instruction file without managed-section markers.
func TestReferenceLegacyOutputIsMigrated(t *testing.T) {
	root := copyFixture(t, "claude-default")
	legacy := readFile(t, filepath.Join(root, "expected-managed.md"))
	writeFile(t, filepath.Join(root, "CLAUDE.md"), legacy)

	r := run(t, nil, "check", "--root", root, "--target", "claude-code")
	assertCode(t, r, ExitDrift)

	assertCode(t, run(t, nil, "generate", "--root", root, "--target", "claude-code"), 0)
	got := readFile(t, filepath.Join(root, "CLAUDE.md"))
	if !strings.HasPrefix(got, instructions.StartMarker+"\n"+instructions.GeneratedMarker+"\n") {
		t.Errorf("legacy file not migrated:\n%s", got)
	}
	if decisionBlocks(t, strings.TrimSuffix(got, instructions.EndMarker+"\n")) != decisionBlocks(t, legacy) {
		t.Error("migrated decisions differ from legacy output")
	}
	assertCode(t, run(t, nil, "check", "--root", root, "--target", "claude-code"), 0)
}

func TestReferenceManagedSectionExisting(t *testing.T) {
	root := copyFixture(t, "managed-section-existing")
	assertCode(t, run(t, nil, "generate", "--root", root, "--target", "claude-code"), 0)
	content := readFile(t, filepath.Join(root, "CLAUDE.md"))
	for _, want := range []string{"## Build\n\nRun `./mvnw verify`.", "## Coding conventions\n\nUse constructor injection.", "### Use Java"} {
		if !strings.Contains(content, want) {
			t.Errorf("missing %q", want)
		}
	}
	if !strings.HasPrefix(content, "# Project Instructions\n") || strings.Contains(content, "PLACEHOLDER") {
		t.Errorf("unexpected content:\n%s", content)
	}
	if strings.Count(content, instructions.StartMarker) != 1 || strings.Count(content, instructions.EndMarker) != 1 {
		t.Error("expected exactly one managed section")
	}
}

func TestReferenceUnknownStatus(t *testing.T) {
	root := copyFixture(t, "unknown-status")
	r := run(t, nil, "generate", "--root", root, "--output", "-")
	assertCode(t, r, 0)
	if !strings.Contains(r.stderr, `unknown status "approved"`) || !strings.Contains(r.stderr, "[unknown-status]") {
		t.Errorf("stderr=%q", r.stderr)
	}
	if !strings.Contains(r.stdout, "### Use Java") || strings.Contains(r.stdout, "### Use PostgreSQL") {
		t.Errorf("stdout=%q", r.stdout)
	}
}

func TestReferenceFailOnWarnings(t *testing.T) {
	root := copyFixture(t, "fail-on-warnings")
	r := run(t, nil, "generate", "--root", root, "--target", "claude-code", "--fail-on-warnings")
	assertCode(t, r, ExitError)
	if !strings.Contains(r.stderr, "[duplicate-identifier]") || !strings.Contains(r.stderr, "[duplicate-title]") {
		t.Errorf("stderr=%q", r.stderr)
	}
	if _, err := os.Stat(filepath.Join(root, "CLAUDE.md")); err == nil {
		t.Error("file written although the warning gate failed")
	}
}

func TestReferenceInvalidADR(t *testing.T) {
	root := copyFixture(t, "invalid-adr")
	r := run(t, nil, "generate", "--root", root, "--target", "claude-code")
	assertCode(t, r, ExitError)
	if !strings.Contains(r.stderr, "[missing-decision-outcome]") {
		t.Errorf("stderr=%q", r.stderr)
	}
}

func TestReferenceExcludes(t *testing.T) {
	root := copyFixture(t, "excludes")
	r := run(t, nil, "generate", "--root", root, "--output", "-",
		"--exclude", "**/adr-template*.md", "--exclude", "**/README.md")
	assertCode(t, r, 0)
	if !strings.Contains(r.stdout, "### Use Kafka for Integration Events") ||
		strings.Contains(r.stdout, "short title of solved problem") ||
		strings.Contains(r.stdout, "Architectural Decision Records") {
		t.Errorf("stdout=%q", r.stdout)
	}
}
