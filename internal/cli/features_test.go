package cli

import (
	"encoding/json"
	"fmt"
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

func TestDefaultExcludesAndMissingStatus(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "docs", "decisions")
	adr := func(title string) string { return "# " + title + "\n\n## Decision Outcome\n\nChosen option: x.\n" }
	writeFile(t, filepath.Join(dir, "0001-use-a-template-engine.md"), "---\nstatus: accepted\n---\n"+adr("Use a template engine"))
	writeFile(t, filepath.Join(dir, "0002-no-status.md"), adr("No status"))
	writeFile(t, filepath.Join(dir, "index.md"), "# Decision Records\n\nList.\n")
	writeFile(t, filepath.Join(dir, "README.md"), "# Read me\n")
	writeFile(t, filepath.Join(dir, "adr-template.md"), adr("{short title}"))
	writeFile(t, filepath.Join(dir, "sub", "template.md"), adr("{short title}"))

	r := run(t, nil, "generate", "--root", root, "--output", "-")
	assertCode(t, r, 0)
	if !strings.Contains(r.stdout, "### Use a template engine") || !strings.Contains(r.stdout, "### No status") || strings.Contains(r.stdout, "{short title}") {
		t.Errorf("default excludes:\n%s\n%s", r.stdout, r.stderr)
	}

	r = run(t, nil, "generate", "--root", root, "--output", "-", "--missing-status", "exclude")
	assertCode(t, r, 0)
	if strings.Contains(r.stdout, "No status") || strings.Contains(r.stderr, "no-status") {
		t.Errorf("--missing-status exclude:\n%s\n%s", r.stdout, r.stderr)
	}
	r = run(t, nil, "extract", "--root", root, filepath.Join(dir, "0002-no-status.md"), "--missing-status", "exclude")
	assertCode(t, r, 0)
	if r.stdout != "" || !strings.Contains(r.stderr, "ADR without status is excluded; use --missing-status include") {
		t.Errorf("extract:\n%s\n%s", r.stdout, r.stderr)
	}
	assertCode(t, run(t, nil, "validate", "--root", root, "--missing-status", "maybe"), 1)

	// An explicit exclude list replaces the defaults.
	writeFile(t, filepath.Join(root, ".adr-instructions.yaml"), "exclude: []\n")
	r = run(t, nil, "validate", "--root", root)
	assertCode(t, r, 1)
	for _, code := range []string{"docs/decisions/index.md: document has no '## Decision Outcome' section", "[placeholder-title]"} {
		if !strings.Contains(r.stderr, code) {
			t.Errorf("without default excludes, missing %q:\n%s", code, r.stderr)
		}
	}
	writeFile(t, filepath.Join(root, ".adr-instructions.yaml"), "missingStatus: sometimes\n")
	assertCode(t, run(t, nil, "validate", "--root", root), 1)
}

func TestNoStatusSummary(t *testing.T) {
	root := t.TempDir()
	for i := 1; i <= 7; i++ {
		writeFile(t, filepath.Join(root, "docs", "decisions", fmt.Sprintf("%04d.md", i)),
			fmt.Sprintf("# ADR %d\n\n## Decision Outcome\n\nChosen option: x.\n", i))
	}
	r := run(t, nil, "validate", "--root", root)
	assertCode(t, r, 0)
	want := "info: 7 ADRs have no status in their frontmatter and are included by default (first: docs/decisions/0001.md, docs/decisions/0002.md, docs/decisions/0003.md); set missingStatus: exclude to exclude them, or use --diagnostics-format json to list every file [no-status]\n"
	if !strings.HasPrefix(r.stderr, want) || strings.Count(r.stderr, "[no-status]") != 1 {
		t.Errorf("text:\n%s", r.stderr)
	}
	r = run(t, nil, "--diagnostics-format", "json", "validate", "--root", root)
	assertCode(t, r, 0)
	if strings.Count(r.stderr, `"code":"no-status"`) != 7 {
		t.Errorf("json:\n%s", r.stderr)
	}
	r = run(t, nil, "--diagnostics-format", "github", "validate", "--root", root)
	if strings.Count(r.stderr, "::notice") != 1 {
		t.Errorf("github:\n%s", r.stderr)
	}
}
