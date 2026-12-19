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

const viewsADR = `---
status: accepted
---

# Use PostgreSQL

## Context and Problem Statement

CONTEXT-TEXT

## Decision Outcome

Chosen option: PostgreSQL.

### Consequences

- Migrations are versioned.

### Confirmation

CONFIRMATION-TEXT

## Constraints

CONSTRAINTS-TEXT

## Patterns

PREFERRED-TEXT

## Anti-Patterns

AVOIDED-TEXT
`

const viewsYAML = `
views:
  planning:
    description: Planning context
    includeSections: [context]
  implementation:
    includeSections: [patterns, antiPatterns]
  review:
    includeSections: [antiPatterns, confirmation]
customTargets:
  - id: review-context
    path: docs/agent-context/review.md
targetViews:
  claude-code: implementation
  review-context: review
targets: [agents-md, claude-code, review-context]
`

// newViewsRepo creates a repository with one ADR using the extension
// sections and the given configuration.
func newViewsRepo(t *testing.T, cfg string) string {
	t.Helper()
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "docs", "decisions", "0001-use-postgresql.md"), viewsADR)
	if cfg != "" {
		writeFile(t, filepath.Join(root, ".adr-instructions.yaml"), cfg)
	}
	return root
}

func TestExtractWithView(t *testing.T) {
	root := newViewsRepo(t, viewsYAML)
	adr := filepath.Join(root, "docs", "decisions", "0001-use-postgresql.md")

	r := run(t, nil, "extract", adr, "--root", root, "--view", "implementation")
	assertCode(t, r, 0)
	for _, want := range []string{"#### Decision", "#### Constraints\n\nCONSTRAINTS-TEXT", "#### Patterns\n\nPREFERRED-TEXT", "#### Anti-Patterns\n\nAVOIDED-TEXT"} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("missing %q:\n%s", want, r.stdout)
		}
	}
	for _, leak := range []string{"CONTEXT-TEXT", "CONFIRMATION-TEXT"} {
		if strings.Contains(r.stdout, leak) {
			t.Errorf("unselected %s leaked", leak)
		}
	}

	// Without --view the legacy projection is unchanged.
	legacy := run(t, nil, "extract", adr, "--root", root)
	explicit := run(t, nil, "extract", adr, "--root", root, "--view", "legacy")
	if legacy.stdout != explicit.stdout || strings.Contains(legacy.stdout, "PREFERRED-TEXT") || strings.Contains(legacy.stdout, "View:") {
		t.Errorf("legacy extraction changed:\n%s", legacy.stdout)
	}

	// stdin with --source-name and JSON.
	r = run(t, strings.NewReader(viewsADR), "extract", "-", "--root", root, "--view", "review", "--format", "json", "--source-name", "docs/decisions/0001.md")
	assertCode(t, r, 0)
	var j map[string]any
	if err := json.Unmarshal([]byte(r.stdout), &j); err != nil {
		t.Fatal(err)
	}
	if j["view"] != "review" || j["source"] != "docs/decisions/0001.md" || j["confirmation"] != "CONFIRMATION-TEXT" {
		t.Errorf("got %v", j)
	}
	if !reflect.DeepEqual(j["sections"], map[string]any{"constraints": "CONSTRAINTS-TEXT", "antiPatterns": "AVOIDED-TEXT"}) {
		t.Errorf("sections = %v", j["sections"])
	}
	r = run(t, strings.NewReader(viewsADR), "extract", "-", "--root", root, "--view", "implementation", "--format", "json")
	if strings.Contains(r.stdout, "CONFIRMATION-TEXT") {
		t.Error("unselected confirmation leaked into JSON")
	}
}

func TestExtractExcludedADRWithView(t *testing.T) {
	root := newViewsRepo(t, viewsYAML)
	r := run(t, strings.NewReader(strings.Replace(viewsADR, "accepted", "proposed", 1)), "extract", "-", "--root", root, "--view", "review", "--format", "json")
	assertCode(t, r, 0)
	if r.stdout != "null\n" || !strings.Contains(r.stderr, "status-excluded") {
		t.Errorf("stdout %q stderr %q", r.stdout, r.stderr)
	}
}

func TestUnknownViewIsUsageError(t *testing.T) {
	root := newViewsRepo(t, viewsYAML)
	for _, args := range [][]string{
		{"extract", filepath.Join(root, "docs", "decisions", "0001-use-postgresql.md")},
		{"generate", "--output", "-"},
		{"generate"},
		{"check"},
		{"validate"},
	} {
		r := run(t, nil, append(args, "--root", root, "--view", "nope")...)
		assertCode(t, r, 1)
		if !strings.Contains(r.stderr, `unknown view "nope"`) || !strings.Contains(r.stderr, "--help") {
			t.Errorf("%v: %s", args, r.stderr)
		}
	}
}

func TestGenerateStdoutViewPrecedence(t *testing.T) {
	root := newViewsRepo(t, viewsYAML+"defaultView: planning\n")
	// defaultView applies; target bindings are ignored in stdout mode.
	r := run(t, nil, "generate", "--root", root, "--output", "-")
	assertCode(t, r, 0)
	if !strings.Contains(r.stdout, "View: `planning`") || !strings.Contains(r.stdout, "CONTEXT-TEXT") {
		t.Errorf("defaultView not applied:\n%s", r.stdout)
	}
	// --view overrides defaultView.
	r = run(t, nil, "generate", "--root", root, "--output", "-", "--view", "implementation", "--format", "json")
	assertCode(t, r, 0)
	var c struct {
		Decisions []map[string]any `json:"decisions"`
	}
	if err := json.Unmarshal([]byte(r.stdout), &c); err != nil || len(c.Decisions) != 1 || c.Decisions[0]["view"] != "implementation" {
		t.Errorf("got %s (%v)", r.stdout, err)
	}
	// --view legacy reproduces the original output.
	legacy := run(t, nil, "generate", "--root", root, "--output", "-", "--view", "legacy")
	plain := run(t, nil, "generate", "--root", newViewsRepo(t, ""), "--output", "-")
	if legacy.stdout != plain.stdout {
		t.Error("--view legacy differs from the default output without configuration")
	}
}

func TestGenerateTargetsWithDifferentViews(t *testing.T) {
	root := newViewsRepo(t, viewsYAML)
	adrBefore := readFile(t, filepath.Join(root, "docs", "decisions", "0001-use-postgresql.md"))

	dry := run(t, nil, "generate", "--root", root, "--dry-run")
	assertCode(t, dry, 0)
	if dry.stdout != "AGENTS.md: would create\nCLAUDE.md: would create\ndocs/agent-context/review.md: would create\nDry run: no files were modified.\n" {
		t.Errorf("dry run: %q", dry.stdout)
	}

	r := run(t, nil, "generate", "--root", root)
	assertCode(t, r, 0)
	agents := readFile(t, filepath.Join(root, "AGENTS.md"))
	claude := readFile(t, filepath.Join(root, "CLAUDE.md"))
	review := readFile(t, filepath.Join(root, "docs", "agent-context", "review.md"))
	if strings.Contains(agents, "View:") || strings.Contains(agents, "CONSTRAINTS-TEXT") || !strings.Contains(agents, "CONFIRMATION-TEXT") {
		t.Errorf("AGENTS.md is not the legacy projection:\n%s", agents)
	}
	if !strings.Contains(claude, "View: `implementation`") || !strings.Contains(claude, "PREFERRED-TEXT") || strings.Contains(claude, "CONFIRMATION-TEXT") {
		t.Errorf("CLAUDE.md:\n%s", claude)
	}
	if !strings.Contains(review, "View: `review`") || !strings.Contains(review, "CONFIRMATION-TEXT") || strings.Contains(review, "PREFERRED-TEXT") {
		t.Errorf("review.md:\n%s", review)
	}
	if readFile(t, filepath.Join(root, "docs", "decisions", "0001-use-postgresql.md")) != adrBefore {
		t.Error("source ADR modified")
	}

	// Each target's content equals the stdout projection of its view.
	for file, view := range map[string]string{"CLAUDE.md": "implementation", "AGENTS.md": "legacy"} {
		out := run(t, nil, "generate", "--root", root, "--output", "-", "--view", view)
		if !strings.Contains(readFile(t, filepath.Join(root, file)), out.stdout) {
			t.Errorf("%s does not contain the %s projection", file, view)
		}
	}

	assertCode(t, run(t, nil, "check", "--root", root), 0)
	before := snapshot(t, root)
	again := run(t, nil, "generate", "--root", root)
	assertCode(t, again, 0)
	if strings.Count(again.stderr, "unchanged") != 3 || !reflect.DeepEqual(before, snapshot(t, root)) {
		t.Errorf("second generate changed files: %s", again.stderr)
	}

	// An explicit --view applies to every target, so check reports drift.
	r = run(t, nil, "check", "--root", root, "--view", "review", "--format", "json")
	assertCode(t, r, 2)
	var report checkReport
	if err := json.Unmarshal([]byte(r.stdout), &report); err != nil {
		t.Fatal(err)
	}
	states := map[string]string{}
	for _, tc := range report.Targets {
		states[tc.Target] = tc.State
	}
	if !reflect.DeepEqual(states, map[string]string{"agents-md": "stale", "claude-code": "stale", "review-context": "up-to-date"}) {
		t.Errorf("states = %v", states)
	}
}

func TestCheckDetectsViewDependentDrift(t *testing.T) {
	root := newViewsRepo(t, viewsYAML)
	assertCode(t, run(t, nil, "generate", "--root", root), 0)
	writeFile(t, filepath.Join(root, ".adr-instructions.yaml"), strings.Replace(viewsYAML, "includeSections: [patterns, antiPatterns]", "includeSections: [patterns]", 1))
	r := run(t, nil, "check", "--root", root, "--show-diff")
	assertCode(t, r, 2)
	if !strings.Contains(r.stderr, "CLAUDE.md: stale") || !strings.Contains(r.stderr, "-AVOIDED-TEXT") || !strings.Contains(r.stderr, "AGENTS.md: up to date") {
		t.Errorf("stderr:\n%s", r.stderr)
	}
}

func TestProjectionFailureForOneTargetPreventsAllWrites(t *testing.T) {
	root := newViewsRepo(t, viewsYAML)
	writeFile(t, filepath.Join(root, "docs", "decisions", "0001-use-postgresql.md"),
		strings.Replace(viewsADR, "PREFERRED-TEXT", "PREFERRED-TEXT\n<!-- adr-instructions:end -->", 1))
	before := snapshot(t, root)

	// The legacy and review views do not select Patterns; the marker is
	// harmless for them.
	assertCode(t, run(t, nil, "validate", "--root", root), 0)
	assertCode(t, run(t, nil, "validate", "--root", root, "--view", "review"), 0)

	r := run(t, nil, "generate", "--root", root)
	assertCode(t, r, 1)
	if !strings.Contains(r.stderr, "managed-marker-in-content") {
		t.Errorf("stderr: %s", r.stderr)
	}
	if !reflect.DeepEqual(before, snapshot(t, root)) {
		t.Error("files written despite a projection error")
	}
	assertCode(t, run(t, nil, "validate", "--root", root, "--view", "implementation"), 1)
}

func TestDuplicateSelectedSection(t *testing.T) {
	root := newViewsRepo(t, viewsYAML)
	writeFile(t, filepath.Join(root, "docs", "decisions", "0001-use-postgresql.md"), viewsADR+"\n## Patterns\n\nSECOND\n")
	assertCode(t, run(t, nil, "validate", "--root", root), 0)
	r := run(t, nil, "validate", "--root", root, "--view", "implementation")
	assertCode(t, r, 1)
	if !strings.Contains(r.stderr, "duplicate-section") {
		t.Errorf("stderr: %s", r.stderr)
	}
	// Excluded ADRs are checked as well, like other structural errors.
	writeFile(t, filepath.Join(root, "docs", "decisions", "0001-use-postgresql.md"),
		strings.Replace(viewsADR, "accepted", "rejected", 1)+"\n## Patterns\n\nSECOND\n")
	assertCode(t, run(t, nil, "validate", "--root", root, "--view", "implementation"), 1)
}

func TestDiagnosticsAreNotRepeatedAcrossViews(t *testing.T) {
	root := newViewsRepo(t, viewsYAML)
	writeFile(t, filepath.Join(root, "docs", "decisions", "0001-use-postgresql.md"),
		strings.Replace(strings.Replace(viewsADR, "Chosen option: PostgreSQL.", "See [x](../x.md).", 1), "PREFERRED-TEXT", "[y](y.md)", 1))
	r := run(t, nil, "generate", "--root", root, "--dry-run")
	assertCode(t, r, 0)
	if n := strings.Count(r.stderr, `relative path "../x.md"`); n != 1 {
		t.Errorf("decision link reported %d times:\n%s", n, r.stderr)
	}
	if n := strings.Count(r.stderr, "missing-chosen-option"); n != 1 {
		t.Errorf("missing-chosen-option reported %d times", n)
	}
	if !strings.Contains(r.stderr, `relative path "y.md"`) {
		t.Errorf("pattern link of the implementation view not reported:\n%s", r.stderr)
	}
	first := r.stderr
	for range 5 {
		if again := run(t, nil, "generate", "--root", root, "--dry-run"); again.stderr != first {
			t.Fatal("diagnostic order is not deterministic")
		}
	}
}

func TestLineThresholdPerTargetView(t *testing.T) {
	long := strings.Repeat("- pattern line\n", 250)
	root := newViewsRepo(t, viewsYAML)
	writeFile(t, filepath.Join(root, "docs", "decisions", "0001-use-postgresql.md"), strings.Replace(viewsADR, "PREFERRED-TEXT", long, 1))
	r := run(t, nil, "generate", "--root", root, "--dry-run")
	assertCode(t, r, 0)
	if !strings.Contains(r.stderr, "CLAUDE.md: generated instructions for target claude-code") {
		t.Errorf("threshold not applied to the implementation view:\n%s", r.stderr)
	}
	// With the legacy view the same target stays below its threshold.
	r = run(t, nil, "generate", "--root", root, "--dry-run", "--view", "legacy")
	if strings.Contains(r.stderr, "line-threshold-exceeded") {
		t.Errorf("threshold reported for the legacy view:\n%s", r.stderr)
	}
}

func TestMavenCompatibilityRejectsNamedViews(t *testing.T) {
	root := newViewsRepo(t, viewsYAML)
	adr := filepath.Join(root, "docs", "decisions", "0001-use-postgresql.md")
	for _, args := range [][]string{
		{"generate", "--output", "-", "--view", "review", "--compat", "maven"},
		{"extract", adr, "--view", "review", "--compat", "maven"},
		{"generate", "--compat", "maven"},
		{"check", "--compat", "maven"},
	} {
		before := snapshot(t, root)
		r := run(t, nil, append(args, "--root", root)...)
		assertCode(t, r, 1)
		if !strings.Contains(r.stderr, "Maven compatibility") || !strings.Contains(r.stderr, "legacy") {
			t.Errorf("%v: %s", args, r.stderr)
		}
		if !reflect.DeepEqual(before, snapshot(t, root)) {
			t.Errorf("%v modified files", args)
		}
	}
	// Unused view definitions do not matter; the legacy view works.
	assertCode(t, run(t, nil, "generate", "--root", root, "--compat", "maven", "--target", "agents-md"), 0)
	assertCode(t, run(t, nil, "generate", "--root", root, "--output", "-", "--compat", "maven"), 0)
	assertCode(t, run(t, nil, "extract", adr, "--compat", "maven"), 0)

	// compatibility: maven in the configuration with a named default view.
	root = newViewsRepo(t, viewsYAML+"compatibility: maven\ndefaultView: review\n")
	r := run(t, nil, "validate", "--root", root)
	assertCode(t, r, 1)
	if !strings.Contains(r.stderr, "Maven compatibility") {
		t.Errorf("validate: %s", r.stderr)
	}
	assertCode(t, run(t, nil, "generate", "--root", root, "--output", "-", "--view", "legacy"), 0)
}

func TestValidateWithView(t *testing.T) {
	root := newViewsRepo(t, viewsYAML)
	writeFile(t, filepath.Join(root, "docs", "decisions", "0001-use-postgresql.md"),
		strings.Replace(viewsADR, "CONTEXT-TEXT", "### Nested\n\n[a](a.md)", 1))
	before := snapshot(t, root)
	plain := run(t, nil, "validate", "--root", root)
	assertCode(t, plain, 0)
	if strings.Contains(plain.stderr, "warning:") {
		t.Errorf("legacy validation reports context findings: %s", plain.stderr)
	}
	r := run(t, nil, "validate", "--root", root, "--view", "planning")
	assertCode(t, r, 0)
	if !strings.Contains(r.stderr, "heading-level-conflict") || !strings.Contains(r.stderr, "relative-link") {
		t.Errorf("planning validation: %s", r.stderr)
	}
	assertCode(t, run(t, nil, "validate", "--root", root, "--view", "planning", "--fail-on-warnings"), 1)
	if !reflect.DeepEqual(before, snapshot(t, root)) {
		t.Error("validate modified files")
	}
}

func TestViewCompletion(t *testing.T) {
	root := newViewsRepo(t, viewsYAML)
	r := run(t, nil, "__complete", "generate", "--root", root, "--view", "")
	assertCode(t, r, 0)
	for _, want := range []string{"legacy\t", "implementation\n", "planning\tPlanning context", "review\n"} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("completion lacks %q:\n%s", want, r.stdout)
		}
	}
}

func TestViewTargetsKeepFilesystemGuarantees(t *testing.T) {
	root := newViewsRepo(t, viewsYAML)
	manual := "# Review notes\n\nKeep this.\n\n<!-- adr-instructions:start -->\nold\n<!-- adr-instructions:end -->\n\nFooter.\n"
	writeFile(t, filepath.Join(root, "docs", "agent-context", "review.md"), manual)
	assertCode(t, run(t, nil, "generate", "--root", root), 0)
	got := readFile(t, filepath.Join(root, "docs", "agent-context", "review.md"))
	if !strings.HasPrefix(got, "# Review notes\n\nKeep this.\n\n") || !strings.HasSuffix(got, "\n\nFooter.\n") || !strings.Contains(got, "View: `review`") {
		t.Errorf("manual content not preserved:\n%s", got)
	}

	for name, cfg := range map[string]string{
		"traversal":  strings.Replace(viewsYAML, "docs/agent-context/review.md", "../outside.md", 1),
		"adr source": strings.Replace(viewsYAML, "docs/agent-context/review.md", "docs/decisions/0001-use-postgresql.md", 1),
	} {
		root := newViewsRepo(t, cfg)
		before := snapshot(t, root)
		r := run(t, nil, "generate", "--root", root)
		assertCode(t, r, 1)
		if !reflect.DeepEqual(before, snapshot(t, root)) {
			t.Errorf("%s: files modified: %s", name, r.stderr)
		}
	}
}

const legacyViewText = `legacy (default)
  description: Decision Outcome, Consequences and Confirmation (built-in default)
  sections: decision, consequences, confirmation
`

func TestViewsListWithoutConfiguration(t *testing.T) {
	root := t.TempDir()
	r := run(t, nil, "views", "list", "--root", root)
	assertCode(t, r, 0)
	if r.stdout != legacyViewText || r.stderr != "" {
		t.Errorf("stdout:\n%s\nstderr:\n%s", r.stdout, r.stderr)
	}
	r = run(t, nil, "views", "list", "--root", root, "--format", "json")
	assertCode(t, r, 0)
	want := `{
  "defaultView": "legacy",
  "views": [
    {
      "id": "legacy",
      "description": "Decision Outcome, Consequences and Confirmation (built-in default)",
      "sections": [
        "decision",
        "consequences",
        "confirmation"
      ]
    }
  ]
}
`
	if r.stdout != want || r.stderr != "" {
		t.Errorf("stdout:\n%s\nstderr:\n%s", r.stdout, r.stderr)
	}
}

// Views are listed once each, sorted after legacy, with the resolved
// selection: mandatory sections first, then the configured order.
func TestViewsList(t *testing.T) {
	root := newViewsRepo(t, `
defaultView: review
views:
  review:
    description: >
      Constraints and anti-patterns
      for code review.
    includeSections: [confirmation, constraints, antiPatterns]
  empty:
    description: ""
    includeSections: []
  implementation:
    description: "one\n\ttwo \e[31mred\u009b"
    includeSections: [patterns, antiPatterns]
targetViews:
  agents-md: implementation
  claude-code: implementation
`)
	before := snapshot(t, root)

	text := run(t, nil, "views", "list", "--root", root)
	assertCode(t, text, 0)
	want := strings.Replace(legacyViewText, " (default)\n", "\n", 1) + `empty
  sections: decision, consequences, constraints
implementation
  description: one two \x1b[31mred\u009b
  sections: decision, consequences, constraints, patterns, antiPatterns
review (default)
  description: Constraints and anti-patterns for code review.
  sections: decision, consequences, constraints, confirmation, antiPatterns
`
	if text.stdout != want || text.stderr != "" {
		t.Errorf("got:\n%s\nwant:\n%s\nstderr:\n%s", text.stdout, want, text.stderr)
	}

	jsonOut := run(t, nil, "views", "list", "--root", root, "--format", "json")
	assertCode(t, jsonOut, 0)
	var got instructions.ViewListJSON
	if err := json.Unmarshal([]byte(jsonOut.stdout), &got); err != nil {
		t.Fatal(err)
	}
	wantList := instructions.ViewListJSON{DefaultView: "review", Views: []instructions.ViewJSON{
		{ID: "legacy", Description: instructions.LegacyView().Description, Sections: []madr.SectionID{"decision", "consequences", "confirmation"}},
		{ID: "empty", Sections: []madr.SectionID{"decision", "consequences", "constraints"}},
		{ID: "implementation", Description: "one\n\ttwo \x1b[31mred\u009b", Sections: []madr.SectionID{"decision", "consequences", "constraints", "patterns", "antiPatterns"}},
		{ID: "review", Description: "Constraints and anti-patterns for code review.\n", Sections: []madr.SectionID{"decision", "consequences", "constraints", "confirmation", "antiPatterns"}},
	}}
	if !reflect.DeepEqual(got, wantList) {
		t.Errorf("got  %+v\nwant %+v", got, wantList)
	}
	if n := strings.Count(jsonOut.stdout, `"description"`); n != 4 {
		t.Errorf("description is present %d times, want 4", n)
	}

	yamlOut := run(t, nil, "views", "list", "--root", root, "--format", "yaml")
	if !reflect.DeepEqual(decode(t, yamlOut, "yaml"), decode(t, jsonOut, "json")) {
		t.Errorf("YAML and JSON differ:\n%s\n%s", yamlOut.stdout, jsonOut.stdout)
	}

	for format, first := range map[string]result{"text": text, "json": jsonOut, "yaml": yamlOut} {
		for range 10 {
			if again := run(t, nil, "views", "list", "--root", root, "--format", format); again != first {
				t.Fatalf("%s output is not deterministic", format)
			}
		}
	}
	if !reflect.DeepEqual(before, snapshot(t, root)) {
		t.Error("views list modified files")
	}
}

func TestViewsListDoesNotReadADRs(t *testing.T) {
	want := run(t, nil, "views", "list", "--root", newViewsRepo(t, viewsYAML))
	assertCode(t, want, 0)

	missing := t.TempDir()
	writeFile(t, filepath.Join(missing, ".adr-instructions.yaml"), viewsYAML)
	invalid := newViewsRepo(t, viewsYAML)
	writeFile(t, filepath.Join(invalid, "docs", "decisions", "0002-broken.md"), "---\nstatus: [\n")
	assertCode(t, run(t, nil, "validate", "--root", invalid), 1)
	notDir := t.TempDir()
	writeFile(t, filepath.Join(notDir, ".adr-instructions.yaml"), viewsYAML)
	writeFile(t, filepath.Join(notDir, "docs", "decisions"), "a file")
	outside := t.TempDir()
	writeFile(t, filepath.Join(outside, ".adr-instructions.yaml"), "source: ../elsewhere\n"+viewsYAML)

	for name, root := range map[string]string{"missing": missing, "invalid": invalid, "not a directory": notDir, "outside": outside} {
		if r := run(t, nil, "views", "list", "--root", root); r != want {
			t.Errorf("%s ADR source: got %+v", name, r)
		}
	}
}

func TestViewsListConfigurationPath(t *testing.T) {
	root := newViewsRepo(t, viewsYAML)
	writeFile(t, filepath.Join(root, "conf", "other.yaml"), "views: {other: {includeSections: []}}\n")
	r := run(t, nil, "views", "list", "--root", root, "--config", "conf/other.yaml")
	assertCode(t, r, 0)
	if !strings.Contains(r.stdout, "\nother\n") || strings.Contains(r.stdout, "planning") {
		t.Errorf("--config not honoured:\n%s", r.stdout)
	}
}

func TestViewsListErrors(t *testing.T) {
	root := newViewsRepo(t, viewsYAML)
	invalid := newViewsRepo(t, "defaultView: nope\n")
	badDescription := newViewsRepo(t, "views: {v: {description: [a], includeSections: []}}\n")
	for name, tt := range map[string]struct {
		args   []string
		stderr string
	}{
		"format":             {[]string{"views", "list", "--root", root, "--format", "markdown"}, "--format must be text, json or yaml"},
		"argument":           {[]string{"views", "list", "x"}, "unknown command"},
		"unknown subcommand": {[]string{"views", "lst"}, "unknown command"},
		"missing config":     {[]string{"views", "list", "--root", root, "--config", "nope.yaml"}, "reading configuration"},
		"empty config":       {[]string{"views", "list", "--root", root, "--config", ""}, "--config must not be empty"},
		"missing root":       {[]string{"views", "list", "--root", filepath.Join(root, "nope")}, "repository root"},
		"invalid view":       {[]string{"views", "list", "--root", invalid}, "unknown view"},
		"description type":   {[]string{"views", "list", "--root", badDescription}, "cannot unmarshal"},
	} {
		r := run(t, nil, tt.args...)
		if r.code != 1 || r.stdout != "" || !strings.Contains(r.stderr, tt.stderr) {
			t.Errorf("%s: got %+v", name, r)
		}
	}
	r := run(t, nil, "views")
	assertCode(t, r, 0)
	if !strings.Contains(r.stdout, "list") {
		t.Errorf("views prints no help:\n%s", r.stdout)
	}
}

// With Maven compatibility, named views stay listed although the other
// commands reject them; --compat default makes them usable.
func TestViewsListWithMavenCompatibility(t *testing.T) {
	want := run(t, nil, "views", "list", "--root", newViewsRepo(t, viewsYAML))
	if r := run(t, nil, "views", "list", "--root", newViewsRepo(t, "compatibility: maven\n"+viewsYAML)); r != want {
		t.Errorf("got %+v", r)
	}
	root := newViewsRepo(t, "compatibility: maven\n"+viewsYAML)
	assertCode(t, run(t, nil, "generate", "--root", root, "--output", "-", "--view", "review"), 1)
	assertCode(t, run(t, nil, "generate", "--root", root, "--output", "-", "--view", "review", "--compat", "default"), 0)
}

func TestViewDescriptionDoesNotAffectInstructions(t *testing.T) {
	root := newViewsRepo(t, viewsYAML)
	assertCode(t, run(t, nil, "generate", "--root", root), 0)
	stdout := func() string {
		var out string
		for _, format := range []string{"markdown", "json", "yaml"} {
			r := run(t, nil, "generate", "--root", root, "--output", "-", "--view", "planning", "--format", format)
			assertCode(t, r, 0)
			out += r.stdout
		}
		return out
	}
	before := stdout()

	changed := strings.Replace(viewsYAML, "Planning context", "Something else", 1)
	changed = strings.Replace(changed, "  implementation:\n", "  implementation:\n    description: New description\n", 1)
	writeFile(t, filepath.Join(root, ".adr-instructions.yaml"), changed)
	if r := run(t, nil, "views", "list", "--root", root); !strings.Contains(r.stdout, "Something else") || !strings.Contains(r.stdout, "New description") {
		t.Fatalf("descriptions not changed:\n%s", r.stdout)
	}
	if stdout() != before {
		t.Error("description changed the projection")
	}
	assertCode(t, run(t, nil, "check", "--root", root), 0)
}
