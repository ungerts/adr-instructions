package madr

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

const agentADR = `---
status: accepted
---

# Use PostgreSQL

## Context and Problem Statement

We need a database.

## Decision Drivers

- ACID.

## Considered Options

- PostgreSQL
- MySQL

## Decision Outcome

Chosen option: PostgreSQL.

### Consequences

- Migrations are versioned.

### Confirmation

Integration tests.

## Pros and Cons of the Options

PostgreSQL is mature.

## More Information

See the wiki.

## Patterns

- Repositories.

## Anti-Patterns

- Manual schema changes.

## Constraints

- Flyway only.

## Agent Guidance

- Add a migration first.

## Implementation References

- ` + "`OrderRepository.java`" + `
`

func mustParseDocument(t *testing.T, doc string, opts Options) Document {
	t.Helper()
	d, diags := ParseDocument("a.md", []byte(doc), opts)
	if HasErrors(diags) {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	return d
}

func TestParseDocumentExtractsEverySection(t *testing.T) {
	d := mustParseDocument(t, agentADR, Options{})
	want := map[SectionID]string{
		SectionContext:                  "We need a database.",
		SectionDecisionDrivers:          "- ACID.",
		SectionConsideredOptions:        "- PostgreSQL\n- MySQL",
		SectionDecision:                 "Chosen option: PostgreSQL.",
		SectionConsequences:             "- Migrations are versioned.",
		SectionConfirmation:             "Integration tests.",
		SectionProsAndCons:              "PostgreSQL is mature.",
		SectionMoreInformation:          "See the wiki.",
		SectionPatterns:                 "- Repositories.",
		SectionAntiPatterns:             "- Manual schema changes.",
		SectionConstraints:              "- Flyway only.",
		SectionAgentGuidance:            "- Add a migration first.",
		SectionImplementationReferences: "- `OrderRepository.java`",
	}
	for _, id := range SectionIDs() {
		if got := d.Section(id); got != want[id] {
			t.Errorf("%s = %q, want %q", id, got, want[id])
		}
	}
	if len(d.Sections) != len(AdditionalSectionIDs()) {
		t.Errorf("Sections has %d entries, want %d", len(d.Sections), len(AdditionalSectionIDs()))
	}
}

func TestParseDocumentKeepsLegacyADR(t *testing.T) {
	for _, doc := range []string{validADR, agentADR} {
		adr, diags := Parse("a.md", []byte(doc), Options{})
		d, ddiags := ParseDocument("a.md", []byte(doc), Options{})
		if !reflect.DeepEqual(adr, d.ADR) || !reflect.DeepEqual(diags, ddiags) {
			t.Errorf("Parse and ParseDocument differ:\n%#v\n%#v", adr, d.ADR)
		}
		if !reflect.DeepEqual(d.Findings(LegacySelection), adr.Findings) {
			t.Errorf("legacy findings differ: %v vs %v", d.Findings(LegacySelection), adr.Findings)
		}
	}
}

func TestParseDocumentMissingAndEmptySections(t *testing.T) {
	d := mustParseDocument(t, "# T\n\n## Patterns\n\n## Decision Outcome\n\nX.\n", Options{})
	if got, ok := d.Sections[SectionPatterns]; !ok || got != "" {
		t.Errorf("empty Patterns = %q, %v; want present and empty", got, ok)
	}
	if _, ok := d.Sections[SectionConstraints]; ok {
		t.Error("absent Constraints recorded")
	}
	if d.Section(SectionConstraints) != "" {
		t.Error("absent section has content")
	}
}

func TestParseDocumentSectionBoundariesAndNesting(t *testing.T) {
	doc := "# T\n\n## Decision Outcome\n\nX.\n\n" +
		"## Patterns\n\n### Persistence\n\n- Repositories.\n\n#### Detail\n\nText.\n\n" +
		"```markdown\n## Constraints\nfake\n```\n\n" +
		"> ## Constraints\n\n" +
		"- ## Constraints\n\n" +
		"<div>\n## Constraints\n</div>\n\n" +
		"## Other\n\nIgnored.\n\n# Second title\n\n## Agent Guidance\n\nG.\n"
	d := mustParseDocument(t, doc, Options{})
	patterns := d.Section(SectionPatterns)
	for _, want := range []string{"### Persistence", "#### Detail", "```markdown\n## Constraints\nfake\n```", "> ## Constraints", "- ## Constraints"} {
		if !strings.Contains(patterns, want) {
			t.Errorf("Patterns lacks %q:\n%s", want, patterns)
		}
	}
	if strings.Contains(patterns, "Ignored") {
		t.Error("Patterns extends past the next H2")
	}
	if _, ok := d.Sections[SectionConstraints]; ok {
		t.Error("heading inside a code block, quote, list or HTML block became a section")
	}
	if d.Section(SectionAgentGuidance) != "G." {
		t.Errorf("Agent Guidance = %q", d.Section(SectionAgentGuidance))
	}
}

func TestParseDocumentHeadingVariants(t *testing.T) {
	doc := "# T\n\n## Decision Outcome\n\nX.\n\n" +
		"Anti-Patterns\n-------------\n\nA.\n\n" +
		"## *Agent*  `Guidance`\n\nG.\n\n" +
		"##   implementation REFERENCES  ##\n\nR.\n"
	d := mustParseDocument(t, doc, Options{})
	for id, want := range map[SectionID]string{
		SectionAntiPatterns:             "A.",
		SectionAgentGuidance:            "G.",
		SectionImplementationReferences: "R.",
	} {
		if got := d.Section(id); got != want {
			t.Errorf("%s = %q, want %q", id, got, want)
		}
	}
}

func TestParseDocumentAliases(t *testing.T) {
	doc := "# T\n\n## Entscheidung\n\nX.\n\n## Randbedingungen\n\nC.\n\n## Constraints\n\nEnglish.\n\n## Muster\n\nP.\n"
	opts := Options{
		DecisionOutcome: []string{"Entscheidung"},
		Additional: map[SectionID][]string{
			SectionConstraints: {"Randbedingungen"},
			SectionPatterns:    {"Patterns", "Muster"},
		},
	}
	d := mustParseDocument(t, doc, opts)
	if d.Section(SectionConstraints) != "C." || d.Section(SectionPatterns) != "P." {
		t.Errorf("aliases not applied: %#v", d.Sections)
	}
	if len(d.CheckSelection([]SectionID{SectionConstraints})) != 0 {
		t.Error("configured aliases replace the default name; '## Constraints' must be ignored")
	}
}

func TestParseDocumentLegacyNamesTakePrecedenceOverDefaults(t *testing.T) {
	// A configuration that uses an additional section's default name for a
	// legacy section stays valid; the legacy section wins.
	opts := Options{DecisionOutcome: []string{"Constraints"}}
	if err := opts.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	d := mustParseDocument(t, "# T\n\n## Constraints\n\nX.\n", opts)
	if d.Decision != "X." || len(d.Sections) != 0 {
		t.Errorf("decision %q, sections %#v", d.Decision, d.Sections)
	}
	opts = Options{Consequences: []string{"Patterns"}}
	if err := opts.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
}

func TestOptionsValidateAdditionalNames(t *testing.T) {
	for name, opts := range map[string]Options{
		"explicit clash with legacy":  {Additional: map[SectionID][]string{SectionPatterns: {"Consequences"}}},
		"explicit clash with default": {Additional: map[SectionID][]string{SectionPatterns: {"Constraints"}}},
		"empty name":                  {Additional: map[SectionID][]string{SectionPatterns: {" "}}},
		"core id":                     {Additional: map[SectionID][]string{SectionDecision: {"X"}}},
		"unknown id":                  {Additional: map[SectionID][]string{"rationale": {"X"}}},
	} {
		if err := opts.Validate(); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestDuplicateSectionsOnlyMatterWhenSelected(t *testing.T) {
	doc := "# T\n\n## Decision Outcome\n\nX.\n\n## Patterns\n\nA.\n\n## Context and Problem Statement\n\nC.\n\n## Patterns\n\nB.\n"
	d, diags := ParseDocument("a.md", []byte(doc), Options{})
	if len(diags) != 0 {
		t.Fatalf("parse reported duplicates: %v", diags)
	}
	if got := d.CheckSelection(LegacySelection); len(got) != 0 {
		t.Errorf("legacy selection: %v", got)
	}
	got := d.CheckSelection([]SectionID{SectionDecision, SectionPatterns})
	if len(got) != 1 || got[0].Code != "duplicate-section" || got[0].Severity != Error || got[0].Line != 15 {
		t.Errorf("got %v", got)
	}
}

func TestSectionFindingsFollowSelection(t *testing.T) {
	doc := "# T\n\n## Decision Outcome\n\nChosen option: See [x](../x.md).\n\n## Patterns\n\n### Sub\n\nSee [y](y.md).\n\n## More Information\n\n#### Deep\n"
	d := mustParseDocument(t, doc, Options{})
	codes := func(diags []Diagnostic) []string {
		var out []string
		for _, d := range diags {
			out = append(out, d.Code)
		}
		return out
	}
	if got := codes(d.Findings(LegacySelection)); !reflect.DeepEqual(got, []string{"relative-link"}) {
		t.Errorf("legacy: %v", got)
	}
	got := codes(d.Findings([]SectionID{SectionDecision, SectionPatterns}))
	if !reflect.DeepEqual(got, []string{"relative-link", "heading-level-conflict", "relative-link"}) {
		t.Errorf("patterns: %v", got)
	}
	if got := codes(d.Findings([]SectionID{SectionMoreInformation})); !reflect.DeepEqual(got, []string{"heading-level-conflict"}) {
		t.Errorf("more information: %v", got)
	}
}

func TestParseDocumentNormalization(t *testing.T) {
	lf := mustParseDocument(t, agentADR, Options{})
	crlf := mustParseDocument(t, "\xEF\xBB\xBF"+strings.ReplaceAll(agentADR, "\n", "\r\n"), Options{})
	cr := mustParseDocument(t, strings.ReplaceAll(agentADR, "\n", "\r"), Options{})
	if !reflect.DeepEqual(lf, crlf) || !reflect.DeepEqual(lf, cr) {
		t.Error("BOM or line endings change the parsed document")
	}
}

func TestParseSectionID(t *testing.T) {
	for _, id := range SectionIDs() {
		if got, err := ParseSectionID(string(id)); err != nil || got != id {
			t.Errorf("%s: %v", id, err)
		}
	}
	for _, bad := range []string{"", "Decision", "anti-patterns", "rationale"} {
		if _, err := ParseSectionID(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestHeadingLevelConflictsAreBundled(t *testing.T) {
	src := "# T\n\n## Considered Options\n\n### A\n\n## Decision Outcome\n\nChosen option: A.\n\n#### One\n\n#### Two\n\n## Pros and Cons of the Options\n\n### A\n\nGood.\n\n### B\n\nBad.\n\n### C\n\nBad.\n\n## More Information\n\n### Links\n\n### Notes\n"
	doc, diags := ParseDocument("x.md", []byte(src), Options{})
	if HasErrors(diags) {
		t.Fatal(diags)
	}
	got := doc.Findings([]SectionID{SectionDecision, SectionConsideredOptions, SectionProsAndCons, SectionMoreInformation})
	var lines []string
	for _, d := range got {
		if d.Code == "heading-level-conflict" {
			lines = append(lines, fmt.Sprintf("%d %s %s", d.Line, d.Severity, d.Message))
		}
	}
	want := []string{
		"5 info selected content contains a level-3 heading, which appears at the same level as the generated ADR title headings; MADR uses one '###' heading per option in this section",
		"11 warning selected content contains a level-4 heading, which appears at the same level as the generated '#### Decision' headings (2 such headings in decision; the first is at this line)",
		"17 info selected content contains a level-3 heading, which appears at the same level as the generated ADR title headings; MADR uses one '###' heading per option in this section (3 such headings in prosAndCons; the first is at this line)",
		"31 warning selected content contains a level-3 heading, which appears at the same level as the generated ADR title headings (2 such headings in moreInformation; the first is at this line)",
	}
	if !reflect.DeepEqual(lines, want) {
		t.Errorf("got:\n%s\nwant:\n%s", strings.Join(lines, "\n"), strings.Join(want, "\n"))
	}
}
