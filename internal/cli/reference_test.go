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
// one reworded sentence); see docs/concepts/maven-compatibility.md.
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

// managedBody returns the content between the managed-section markers.
func managedBody(t *testing.T, content string) string {
	t.Helper()
	region, found, err := instructions.Locate([]byte(content))
	if err != nil || !found {
		t.Fatalf("no managed section (%v) in:\n%s", err, content)
	}
	return string(region.Body)
}

// TestReferenceMavenCompatibilityIsByteIdentical verifies that with
// --compat maven the managed section is byte-identical to the plugin's
// expected output.
func TestReferenceMavenCompatibilityIsByteIdentical(t *testing.T) {
	for _, tc := range []struct{ name, target, path string }{
		{"github-copilot-default", "github-copilot", ".github/copilot-instructions.md"},
		{"claude-default", "claude-code", "CLAUDE.md"},
		{"agents-md-default", "agents-md", "AGENTS.md"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := copyFixture(t, tc.name)
			assertCode(t, run(t, nil, "generate", "--root", root, "--target", tc.target, "--compat", "maven"), 0)
			got := managedBody(t, readFile(t, filepath.Join(root, tc.path)))
			want := strings.ReplaceAll(readFile(t, filepath.Join(root, "expected-managed.md")), "\r\n", "\n")
			if got != want {
				t.Errorf("managed section differs:\n--- got ---\n%s\n--- want ---\n%s", got, want)
			}
			assertCode(t, run(t, nil, "check", "--root", root, "--target", tc.target, "--compat", "maven"), 0)
		})
	}
}

func TestReferenceCustomPattern(t *testing.T) {
	root := copyFixture(t, "custom-pattern")
	r := run(t, nil, "generate", "--root", root, "--target", "claude-code", "--include", "**/ADR-*.md")
	assertCode(t, r, 0)
	content := readFile(t, filepath.Join(root, "CLAUDE.md"))
	if !strings.Contains(content, "### Use Java") ||
		!strings.Contains(content, "Source: `docs/decisions/ADR-0001-use-java.md`") ||
		strings.Contains(content, "Random Note") {
		t.Errorf("content:\n%s", content)
	}
}

func TestReferenceMultipleAndAllTargets(t *testing.T) {
	for _, tc := range []struct {
		name    string
		targets []string
		paths   []string
	}{
		{"multiple-targets", []string{"github-copilot", "claude-code"}, []string{".github/copilot-instructions.md", "CLAUDE.md"}},
		{"all-targets", []string{"github-copilot", "claude-code", "agents-md"}, []string{".github/copilot-instructions.md", "CLAUDE.md", "AGENTS.md"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := copyFixture(t, tc.name)
			args := []string{"generate", "--root", root}
			for _, target := range tc.targets {
				args = append(args, "--target", target)
			}
			r := run(t, nil, args...)
			assertCode(t, r, 0)
			first := managedBody(t, readFile(t, filepath.Join(root, tc.paths[0])))
			if !strings.Contains(first, "### Use Java") || !strings.Contains(first, "### Use PostgreSQL") {
				t.Errorf("content:\n%s", first)
			}
			for _, p := range tc.paths[1:] {
				content := readFile(t, filepath.Join(root, p))
				if managedBody(t, content) != first {
					t.Errorf("%s: managed body differs", p)
				}
				if strings.HasPrefix(content, "---") {
					t.Errorf("%s carries YAML frontmatter", p)
				}
			}
			for _, p := range tc.paths {
				if !strings.Contains(r.stderr, p+": created") {
					t.Errorf("%s not reported as created: %q", p, r.stderr)
				}
			}
			if overlap := strings.Contains(r.stderr, "overlapping-copilot-instructions"); overlap != (tc.name == "all-targets") {
				t.Errorf("overlap diagnostic = %v: %q", overlap, r.stderr)
			}
		})
	}
}

func TestReferenceReproducible(t *testing.T) {
	root := copyFixture(t, "reproducible")
	r := run(t, nil, "generate", "--root", root, "--target", "claude-code")
	assertCode(t, r, 0)
	if !strings.Contains(r.stderr, "CLAUDE.md: created") {
		t.Errorf("stderr=%q", r.stderr)
	}
	first := readFile(t, filepath.Join(root, "CLAUDE.md"))
	r = run(t, nil, "generate", "--root", root, "--target", "claude-code")
	assertCode(t, r, 0)
	if !strings.Contains(r.stderr, "CLAUDE.md: unchanged") || readFile(t, filepath.Join(root, "CLAUDE.md")) != first {
		t.Errorf("second run rewrote the file: %q", r.stderr)
	}
}

func TestReferenceProtectAndOverwriteExistingFile(t *testing.T) {
	root := copyFixture(t, "protect-existing-file")
	original := readFile(t, filepath.Join(root, "CLAUDE.md"))
	r := run(t, nil, "generate", "--root", root, "--target", "claude-code")
	assertCode(t, r, ExitError)
	if !strings.Contains(r.stderr, "--overwrite-existing-file") || readFile(t, filepath.Join(root, "CLAUDE.md")) != original {
		t.Errorf("hand-written file not protected: %q", r.stderr)
	}

	root = copyFixture(t, "overwrite-existing-file")
	assertCode(t, run(t, nil, "generate", "--root", root, "--target", "claude-code", "--overwrite-existing-file", "--compat", "maven"), 0)
	content := readFile(t, filepath.Join(root, "CLAUDE.md"))
	if !strings.HasPrefix(content, instructions.StartMarker+"\n") || !strings.HasSuffix(content, instructions.EndMarker+"\n") ||
		!strings.Contains(content, instructions.LegacyGeneratedMarker) || !strings.Contains(content, "### Use Java") ||
		strings.Contains(content, "Old hand-written instructions") {
		t.Errorf("content:\n%s", content)
	}
}

func TestReferenceCheckStaleAndCurrent(t *testing.T) {
	root := copyFixture(t, "check-stale")
	original := readFile(t, filepath.Join(root, "CLAUDE.md"))
	r := run(t, nil, "check", "--root", root, "--target", "claude-code", "--show-diff", "--compat", "maven")
	assertCode(t, r, ExitDrift)
	for _, want := range []string{"stale", "out of date", "adr-instructions generate",
		"--- CLAUDE.md (committed)", "+++ CLAUDE.md (expected)", "This managed section is deliberately stale.", "#### Decision"} {
		if !strings.Contains(r.stderr, want) {
			t.Errorf("missing %q in %q", want, r.stderr)
		}
	}
	if strings.Contains(r.stderr, "Hand written notes that check must not touch.") {
		t.Error("diff includes text outside the markers")
	}
	if readFile(t, filepath.Join(root, "CLAUDE.md")) != original {
		t.Error("check modified the file")
	}

	root = copyFixture(t, "check-current")
	assertCode(t, run(t, nil, "generate", "--root", root, "--target", "claude-code"), 0)
	r = run(t, nil, "check", "--root", root, "--target", "claude-code")
	assertCode(t, r, 0)
	if !strings.Contains(r.stderr, "up to date") {
		t.Errorf("stderr=%q", r.stderr)
	}
}

func TestReferenceManagedSectionInitializeAndMalformed(t *testing.T) {
	root := copyFixture(t, "managed-section-initialize")
	assertCode(t, run(t, nil, "generate", "--root", root, "--target", "claude-code", "--initialize-managed-section"), 0)
	content := readFile(t, filepath.Join(root, "CLAUDE.md"))
	if !strings.HasPrefix(content, "# Hand written project instructions\n") || !strings.Contains(content, "### Use Java") ||
		strings.Index(content, "Use constructor injection everywhere.") > strings.Index(content, instructions.StartMarker) ||
		!strings.Contains(content, instructions.EndMarker) {
		t.Errorf("content:\n%s", content)
	}

	root = copyFixture(t, "managed-section-malformed")
	original := readFile(t, filepath.Join(root, "CLAUDE.md"))
	r := run(t, nil, "generate", "--root", root, "--target", "claude-code")
	assertCode(t, r, ExitError)
	if !strings.Contains(r.stderr, "start marker without end marker") || readFile(t, filepath.Join(root, "CLAUDE.md")) != original {
		t.Errorf("stderr=%q", r.stderr)
	}
}

// TestReferenceNoADRs adapts the plugin's failOnNoAdrs=false fixture: this
// tool fails without --allow-empty and writes nothing; with --allow-empty it
// writes instructions stating that no decisions are included.
func TestReferenceNoADRs(t *testing.T) {
	root := copyFixture(t, "no-adrs")
	r := run(t, nil, "generate", "--root", root, "--target", "claude-code")
	assertCode(t, r, ExitError)
	if _, err := os.Stat(filepath.Join(root, "CLAUDE.md")); err == nil {
		t.Error("file written without ADRs")
	}
	if _, err := os.Stat(filepath.Join(root, ".github", "copilot-instructions.md")); err == nil {
		t.Error("copilot instructions written without ADRs")
	}
	assertCode(t, run(t, nil, "generate", "--root", root, "--target", "claude-code", "--allow-empty"), 0)
	if !strings.Contains(readFile(t, filepath.Join(root, "CLAUDE.md")), "No architecture decisions are currently included.") {
		t.Error("empty note missing")
	}
}
