package cli

import (
	"encoding/json"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/ungerts/adr-instructions/internal/instructions"
	"github.com/ungerts/adr-instructions/internal/madr"
)

func TestCheckJSONReport(t *testing.T) {
	root := newRepo(t)
	writeFile(t, filepath.Join(root, "CLAUDE.md"), "# Manual\n")
	r := run(t, nil, "check", "--root", root, "--target", "agents-md", "--target", "claude-code", "--format", "json")
	assertCode(t, r, ExitError)
	var report checkReport
	if err := json.Unmarshal([]byte(r.stdout), &report); err != nil {
		t.Fatalf("%v: %q", err, r.stdout)
	}
	if report.UpToDate || len(report.Targets) != 2 ||
		report.Targets[0] != (targetCheck{Target: "agents-md", Path: "AGENTS.md", State: "missing", Message: "file does not exist"}) ||
		report.Targets[1].State != "uninitialized" || report.Targets[1].Target != "claude-code" {
		t.Errorf("report: %+v", report)
	}
	if strings.Contains(r.stderr, "AGENTS.md: missing") {
		t.Errorf("text report written in json mode: %q", r.stderr)
	}

	assertCode(t, run(t, nil, "generate", "--root", root, "--target", "agents-md"), 0)
	r = run(t, nil, "check", "--root", root, "--target", "agents-md", "--format", "json")
	assertCode(t, r, 0)
	if r.stdout != "{\n  \"upToDate\": true,\n  \"targets\": [\n    {\n      \"target\": \"agents-md\",\n      \"path\": \"AGENTS.md\",\n      \"state\": \"up-to-date\",\n      \"message\": \"up to date\"\n    }\n  ]\n}\n" {
		t.Errorf("stdout=%q", r.stdout)
	}

	adr := filepath.Join(root, "docs", "decisions", "0001-use-postgresql.md")
	writeFile(t, adr, strings.Replace(acceptedADR, "PostgreSQL.", "SQLite.", 1))
	r = run(t, nil, "check", "--root", root, "--target", "agents-md", "--format", "json", "--show-diff")
	assertCode(t, r, ExitDrift)
	report = checkReport{}
	if err := json.Unmarshal([]byte(r.stdout), &report); err != nil {
		t.Fatal(err)
	}
	if report.Targets[0].State != "stale" || !strings.Contains(report.Targets[0].Diff, "+Chosen option: SQLite.") {
		t.Errorf("report: %+v", report)
	}

	assertCode(t, run(t, nil, "check", "--root", root, "--format", "yaml"), ExitError)
}

func TestCheckHonoursInitializeSetting(t *testing.T) {
	root := newRepo(t)
	writeFile(t, filepath.Join(root, "AGENTS.md"), "# Manual\n")
	assertCode(t, run(t, nil, "check", "--root", root, "--target", "agents-md"), ExitError)
	r := run(t, nil, "check", "--root", root, "--target", "agents-md", "--initialize-managed-section")
	assertCode(t, r, ExitDrift)
	assertCode(t, run(t, nil, "generate", "--root", root, "--target", "agents-md", "--initialize-managed-section"), 0)
	assertCode(t, run(t, nil, "check", "--root", root, "--target", "agents-md"), 0)
}

func TestCheckDetectsWhitespaceDriftInsideSection(t *testing.T) {
	root := newRepo(t)
	assertCode(t, run(t, nil, "generate", "--root", root, "--target", "agents-md"), 0)
	path := filepath.Join(root, "AGENTS.md")
	writeFile(t, path, strings.Replace(readFile(t, path), "Chosen option: PostgreSQL.", "Chosen option: PostgreSQL.  ", 1))
	assertCode(t, run(t, nil, "check", "--root", root, "--target", "agents-md"), ExitDrift)
	assertCode(t, run(t, nil, "generate", "--root", root, "--target", "agents-md"), 0)
	assertCode(t, run(t, nil, "check", "--root", root, "--target", "agents-md"), 0)
}

func TestDiagnosticsFormats(t *testing.T) {
	root := newRepo(t)
	writeFile(t, filepath.Join(root, "docs", "decisions", "0003-custom.md"),
		"---\nstatus: \"in review, 50%\"\n---\n# Custom\n\n## Decision Outcome\n\nSee [x](0001-use-postgresql.md).\n")
	r := run(t, nil, "validate", "--root", root, "--include-non-accepted", "--diagnostics-format", "github")
	assertCode(t, r, 0)
	for _, want := range []string{
		"::notice file=docs/decisions/0003-custom.md,title=custom-status::ADR has non-standard status \"in review, 50%25\" and is included because non-accepted ADRs are included",
		"::warning file=docs/decisions/0003-custom.md,line=8,title=relative-link::",
		"::notice file=docs/decisions/0003-custom.md,line=6,title=missing-chosen-option::",
	} {
		if !strings.Contains(r.stderr, want) {
			t.Errorf("missing %q in:\n%s", want, r.stderr)
		}
	}

	r = run(t, nil, "validate", "--root", root, "--include-non-accepted", "--diagnostics-format", "json")
	assertCode(t, r, 0)
	var codes []string
	for _, line := range strings.Split(r.stderr, "\n") {
		if !strings.HasPrefix(line, "{") {
			continue
		}
		var d diagnosticJSON
		if err := json.Unmarshal([]byte(line), &d); err != nil {
			t.Fatalf("%v: %q", err, line)
		}
		codes = append(codes, d.Source+" "+d.Code)
	}
	want := []string{
		"docs/decisions/0003-custom.md custom-status",
		"docs/decisions/0003-custom.md missing-chosen-option",
		"docs/decisions/0003-custom.md relative-link",
		"docs/decisions/events/0002-use-kafka.md missing-chosen-option",
	}
	if !reflect.DeepEqual(codes, want) {
		t.Errorf("JSON diagnostics %q, want %q:\n%s", codes, want, r.stderr)
	}
	assertCode(t, run(t, nil, "validate", "--root", root, "--diagnostics-format", "xml"), ExitError)
}

func TestGithubAnnotationEscaping(t *testing.T) {
	var b strings.Builder
	writeDiagnostics(&b, diagGitHub, []madr.Diagnostic{{Code: "c,d", Source: "a:b.md", Message: "x%\ny\r"}})
	if got := b.String(); got != "::notice file=a%3Ab.md,title=c%2Cd::x%25%0Ay%0D\n" {
		t.Errorf("got %q", got)
	}
}

func TestNewTargets(t *testing.T) {
	root := newRepo(t)
	assertCode(t, run(t, nil, "generate", "--root", root, "--target", "cursor", "--target", "gemini-cli"), 0)
	cursor := readFile(t, filepath.Join(root, ".cursor", "rules", "adr-instructions.mdc"))
	if !strings.HasPrefix(cursor, "---\ndescription: Architecture decisions derived from the repository's ADRs\nalwaysApply: true\n---\n\n"+instructions.StartMarker+"\n") {
		t.Errorf("cursor rule:\n%s", cursor)
	}
	gemini := readFile(t, filepath.Join(root, "GEMINI.md"))
	if !strings.HasPrefix(gemini, instructions.StartMarker+"\n") {
		t.Errorf("GEMINI.md:\n%s", gemini)
	}
	// Regeneration keeps the frontmatter once.
	assertCode(t, run(t, nil, "generate", "--root", root, "--target", "cursor"), 0)
	if again := readFile(t, filepath.Join(root, ".cursor", "rules", "adr-instructions.mdc")); again != cursor {
		t.Errorf("regenerated cursor rule differs:\n%s", again)
	}
	assertCode(t, run(t, nil, "check", "--root", root, "--target", "cursor", "--target", "gemini-cli"), 0)
}

func TestCustomTargets(t *testing.T) {
	root := newRepo(t)
	writeFile(t, filepath.Join(root, ".adr-instructions.yaml"),
		"customTargets:\n  - id: my-agent\n    path: docs/agent/RULES.md\n    lineLimit: 5\ntargets: [my-agent]\n")
	r := run(t, nil, "generate", "--root", root)
	assertCode(t, r, 0)
	if !strings.Contains(readFile(t, filepath.Join(root, "docs", "agent", "RULES.md")), instructions.StartMarker) ||
		!strings.Contains(r.stderr, "line-threshold-exceeded") {
		t.Errorf("stderr=%q", r.stderr)
	}
	assertCode(t, run(t, nil, "check", "--root", root, "--target", "my-agent"), 0)

	writeFile(t, filepath.Join(root, ".adr-instructions.yaml"),
		"customTargets:\n  - id: my-agent\n    path: ./AGENTS.md\ntargets: [agents-md, my-agent]\n")
	r = run(t, nil, "generate", "--root", root)
	assertCode(t, r, ExitError)
	if !strings.Contains(r.stderr, "write the same file") {
		t.Errorf("stderr=%q", r.stderr)
	}
}

func TestShowMetadataAndCompat(t *testing.T) {
	root := newRepo(t)
	adr := filepath.Join(root, "docs", "decisions", "0001-use-postgresql.md")
	writeFile(t, adr, strings.Replace(acceptedADR, "status: accepted\n", "status: accepted\ndate: 2026-01-01\ndecision-makers: [Alice, Bob]\n", 1))

	r := run(t, nil, "extract", adr, "--root", root, "--show-metadata")
	assertCode(t, r, 0)
	if !strings.Contains(r.stdout, "Date: `2026-01-01`\nDecision makers: `Alice`, `Bob`\n") {
		t.Errorf("stdout=%q", r.stdout)
	}
	r = run(t, nil, "extract", adr, "--root", root, "--format", "json")
	if !strings.Contains(r.stdout, "\"date\": \"2026-01-01\"") || !strings.Contains(r.stdout, "\"Alice\"") {
		t.Errorf("stdout=%q", r.stdout)
	}

	r = run(t, nil, "generate", "--root", root, "--output", "-", "--compat", "maven")
	assertCode(t, r, 0)
	if !strings.Contains(r.stdout, "instead of editing this generated section") {
		t.Errorf("stdout=%q", r.stdout)
	}
	assertCode(t, run(t, nil, "generate", "--root", root, "--target", "agents-md", "--compat", "maven"), 0)
	if !strings.Contains(readFile(t, filepath.Join(root, "AGENTS.md")), instructions.LegacyGeneratedMarker) {
		t.Error("maven marker missing")
	}
	assertCode(t, run(t, nil, "check", "--root", root, "--target", "agents-md"), ExitDrift)
	assertCode(t, run(t, nil, "check", "--root", root, "--target", "agents-md", "--compat", "maven"), 0)
	assertCode(t, run(t, nil, "generate", "--root", root, "--output", "-", "--compat", "gradle"), ExitError)
}

func TestConfiguredSectionNames(t *testing.T) {
	root := newRepo(t)
	writeFile(t, filepath.Join(root, "docs", "decisions", "0003-de.md"),
		"---\nstatus: accepted\n---\n# Deutsch\n\n## Entscheidung\n\nWir nutzen X.\n\n### Konsequenzen\n\nY.\n")
	r := run(t, nil, "validate", "--root", root)
	assertCode(t, r, ExitError)
	writeFile(t, filepath.Join(root, ".adr-instructions.yaml"),
		"sections:\n  decisionOutcome: [Decision Outcome, Entscheidung]\n  consequences: [Consequences, Konsequenzen]\n")
	r = run(t, nil, "generate", "--root", root, "--output", "-")
	assertCode(t, r, 0)
	if !strings.Contains(r.stdout, "### Deutsch\n\nSource: `docs/decisions/0003-de.md`\n\n#### Decision\n\nWir nutzen X.\n\n#### Consequences\n\nY.\n") {
		t.Errorf("stdout=%q", r.stdout)
	}
}

func TestMADR2ConsequencePartsAndMavenCompat(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "docs", "decisions", "0001-x.md"),
		"---\nstatus: accepted\n---\n# X\n\n## Decision Outcome\n\nChosen option: x.\n\n### Positive Consequences\n\n* p\n\n### Negative Consequences\n\n* n\n")

	r := run(t, nil, "generate", "--root", root, "--output", "-")
	assertCode(t, r, 0)
	if !strings.Contains(r.stdout, "#### Consequences\n\n##### Positive Consequences\n\n* p\n\n##### Negative Consequences\n\n* n\n") {
		t.Errorf("default:\n%s", r.stdout)
	}
	r = run(t, nil, "generate", "--root", root, "--output", "-", "--compat", "maven")
	assertCode(t, r, 0)
	if strings.Contains(r.stdout, "Consequences") {
		t.Errorf("maven compat projects consequence parts:\n%s", r.stdout)
	}
	writeFile(t, filepath.Join(root, ".adr-instructions.yaml"), "sections: {consequenceParts: [Positive Consequences]}\n")
	r = run(t, nil, "generate", "--root", root, "--output", "-", "--compat", "maven")
	assertCode(t, r, 0)
	if !strings.Contains(r.stdout, "##### Positive Consequences") || strings.Contains(r.stdout, "Negative") {
		t.Errorf("explicit parts in maven compat:\n%s", r.stdout)
	}
}
