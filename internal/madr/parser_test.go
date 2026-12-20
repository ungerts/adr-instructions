package madr

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

const validADR = `---
status: accepted
date: 2026-01-01
decision-makers: Architecture Team
---

# Use PostgreSQL

## Context and Problem Statement

We need a relational database.

## Decision Drivers

- ACID compliance.

## Considered Options

- PostgreSQL
- MySQL

## Decision Outcome

Chosen option: PostgreSQL.

### Consequences

- Database migrations must be version controlled.
- Integration tests must use PostgreSQL.

### Confirmation

Database integration tests verify persistence behavior.

## Pros and Cons of the Options

Additional evaluation details.

## More Information

Links.
`

func mustParse(t *testing.T, doc string) ADR {
	t.Helper()
	adr, diags := Parse("docs/decisions/0001.md", []byte(doc), Options{})
	if HasErrors(diags) {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	return adr
}

func TestParseValidDocumentExtractsSelectedSections(t *testing.T) {
	adr := mustParse(t, validADR)
	want := ADR{
		Title:          "Use PostgreSQL",
		Status:         Status{Raw: "accepted", Class: StatusAccepted},
		Source:         "docs/decisions/0001.md",
		Decision:       "Chosen option: PostgreSQL.",
		Consequences:   "- Database migrations must be version controlled.\n- Integration tests must use PostgreSQL.",
		Confirmation:   "Database integration tests verify persistence behavior.",
		Date:           "2026-01-01",
		DecisionMakers: []string{"Architecture Team"},
	}
	if !reflect.DeepEqual(adr, want) {
		t.Errorf("got  %#v\nwant %#v", adr, want)
	}
}

func TestParseCRLFAndBOMProduceSameResultAsLF(t *testing.T) {
	lf := mustParse(t, validADR)
	crlf := mustParse(t, "\xEF\xBB\xBF"+strings.ReplaceAll(validADR, "\n", "\r\n"))
	if !reflect.DeepEqual(lf, crlf) {
		t.Errorf("CRLF+BOM result differs:\n%#v\n%#v", lf, crlf)
	}
	cr := mustParse(t, strings.ReplaceAll(validADR, "\n", "\r"))
	if !reflect.DeepEqual(lf, cr) {
		t.Errorf("CR result differs:\n%#v\n%#v", lf, cr)
	}
}

func TestParseSectionBoundaries(t *testing.T) {
	tests := []struct {
		name                              string
		doc                               string
		decision, consequences, confirmed string
	}{
		{
			name:     "missing optional subsections",
			doc:      "# T\n\n## Decision Outcome\n\nOnly the decision.\n\n## Pros and Cons\n\nx\n",
			decision: "Only the decision.",
		},
		{
			name:         "fenced code block with fake headings is content",
			doc:          "# T\n\n## Decision Outcome\n\nUse this:\n\n```md\n## Not a section\n### Consequences\n```\n\n### Consequences\n\nReal.\n",
			decision:     "Use this:\n\n```md\n## Not a section\n### Consequences\n```",
			consequences: "Real.",
		},
		{
			name:     "indented code block heading is content",
			doc:      "# T\n\n## Decision Outcome\n\nText.\n\n    ## not a heading\n\n## Next\n",
			decision: "Text.\n\n    ## not a heading",
		},
		{
			name:     "blockquote heading is content",
			doc:      "# T\n\n## Decision Outcome\n\n> ## Quoted heading\n> text\n\n## Next\n",
			decision: "> ## Quoted heading\n> text",
		},
		{
			name:     "html comment heading is content",
			doc:      "# T\n\n## Decision Outcome\n\n<!--\n## hidden\n-->\nVisible.\n",
			decision: "<!--\n## hidden\n-->\nVisible.",
		},
		{
			name:         "setext headings",
			doc:          "T\n===\n\nDecision Outcome\n----------------\n\nChosen.\n\n### Consequences\n\nGood.\n\nOther\n-----\n\nignored\n",
			decision:     "Chosen.",
			consequences: "Good.",
		},
		{
			name:     "nested lists, tables, links and inline code are preserved verbatim",
			doc:      "# T\n\n## Decision Outcome\n\n- a\n  - nested `code`\n    1. deep [link](../x.md)\n\n| a | b |\n|---|---|\n| 1 | 2 |\n\n![img](img.png)\n",
			decision: "- a\n  - nested `code`\n    1. deep [link](../x.md)\n\n| a | b |\n|---|---|\n| 1 | 2 |\n\n![img](img.png)",
		},
		{
			name:      "unknown H3 subsection inside Decision Outcome is ignored",
			doc:       "# T\n\n## Decision Outcome\n\nLead.\n\n### Notes\n\nnot selected\n\n### Confirmation\n\nTests.\n",
			decision:  "Lead.",
			confirmed: "Tests.",
		},
		{
			name:         "H4 inside decision lead and consequences is nested content",
			doc:          "# T\n\n## Decision Outcome\n\nLead.\n\n#### Detail\n\nMore.\n\n### Consequences\n\nC.\n\n#### Sub\n\nD.\n\n## Next\n",
			decision:     "Lead.\n\n#### Detail\n\nMore.",
			consequences: "C.\n\n#### Sub\n\nD.",
		},
		{
			name:     "consequences outside Decision Outcome are not selected",
			doc:      "# T\n\n## Decision Outcome\n\nLead.\n\n## Other\n\n### Consequences\n\nnope\n",
			decision: "Lead.",
		},
		{
			name:         "heading names match case-insensitively with collapsed whitespace and inline markup",
			doc:          "# T\n\n##   decision   OUTCOME  ##\n\nLead.\n\n### *Consequences*\n\nC.\n",
			decision:     "Lead.",
			consequences: "C.",
		},
		{
			name:         "consequences without lead text",
			doc:          "# T\n\n## Decision Outcome\n\n### Consequences\n\nC.\n",
			consequences: "C.",
		},
		{
			name:     "unicode content",
			doc:      "# Entscheidung über Datenbanken 🚀\n\n## Decision Outcome\n\nWir wählen PostgreSQL — 日本語.\n",
			decision: "Wir wählen PostgreSQL — 日本語.",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			adr := mustParse(t, tt.doc)
			if adr.Decision != tt.decision {
				t.Errorf("decision:\n got %q\nwant %q", adr.Decision, tt.decision)
			}
			if adr.Consequences != tt.consequences {
				t.Errorf("consequences:\n got %q\nwant %q", adr.Consequences, tt.consequences)
			}
			if adr.Confirmation != tt.confirmed {
				t.Errorf("confirmation:\n got %q\nwant %q", adr.Confirmation, tt.confirmed)
			}
		})
	}
}

func TestParseDoesNotDuplicateSubsectionsInDecision(t *testing.T) {
	adr := mustParse(t, validADR)
	if strings.Contains(adr.Decision, "migrations") || strings.Contains(adr.Decision, "integration tests verify") {
		t.Errorf("decision contains subsection content: %q", adr.Decision)
	}
}

func TestParseTitle(t *testing.T) {
	tests := []struct{ doc, title string }{
		{"# Use `PostgreSQL` *now*\n\n## Decision Outcome\n\nx\n", "Use `PostgreSQL` *now*"},
		{"#   Spaced title   #\n\n## Decision Outcome\n\nx\n", "Spaced title"},
		{"Multi\nline title\n===\n\n## Decision Outcome\n\nx\n", "Multi line title"},
		{"intro paragraph\n\n# Real title\n\n# Second H1\n\n## Decision Outcome\n\nx\n", "Real title"},
	}
	for _, tt := range tests {
		if got := mustParse(t, tt.doc).Title; got != tt.title {
			t.Errorf("title of %q = %q, want %q", tt.doc, got, tt.title)
		}
	}
}

func TestParseStatusFromFrontmatter(t *testing.T) {
	tests := []struct {
		doc   string
		raw   string
		class StatusClass
	}{
		{"# T\n\n## Decision Outcome\n\nx\n", "", StatusMissing},
		{"---\ndate: 2026-01-01\n---\n# T\n\n## Decision Outcome\n\nx\n", "", StatusMissing},
		{"---\nstatus:\n---\n# T\n\n## Decision Outcome\n\nx\n", "", StatusMissing},
		{"---\n---\n# T\n\n## Decision Outcome\n\nx\n", "", StatusMissing},
		{"---\nstatus: \"Superseded by ADR-0009\"\nextra:\n  nested: [1, 2]\n...\n# T\n\n## Decision Outcome\n\nx\n", "Superseded by ADR-0009", StatusSuperseded},
		{"---\nStatus: proposed\n---\n# T\n\n## Decision Outcome\n\nx\n", "proposed", StatusProposed},
		// A status in the title or prose is never used.
		{"# Accepted: use X\n\nstatus: rejected\n\n## Decision Outcome\n\nx\n", "", StatusMissing},
	}
	for _, tt := range tests {
		adr := mustParse(t, tt.doc)
		if adr.Status.Raw != tt.raw || adr.Status.Class != tt.class {
			t.Errorf("status of %q = %+v, want %q/%v", tt.doc, adr.Status, tt.raw, tt.class)
		}
	}
}

func TestParseErrors(t *testing.T) {
	tests := []struct {
		name, doc, code string
	}{
		{"empty input", "", "missing-h1"},
		{"missing title", "## Decision Outcome\n\nx\n", "missing-h1"},
		{"title only in code block", "```\n# T\n```\n\n## Decision Outcome\n\nx\n", "missing-h1"},
		{"empty title", "#\n\n## Decision Outcome\n\nx\n", "empty-h1"},
		{"empty title with closing hashes", "# #\n\n## Decision Outcome\n\nx\n", "empty-h1"},
		{"missing decision outcome", "# T\n\n## Context\n\nx\n", "missing-decision-outcome"},
		{"decision outcome at wrong level", "# T\n\n### Decision Outcome\n\nx\n", "missing-decision-outcome"},
		{"duplicate decision outcome", "# T\n\n## Decision Outcome\n\nx\n\n## Decision Outcome\n\ny\n", "duplicate-decision-outcome"},
		{"duplicate consequences", "# T\n\n## Decision Outcome\n\nx\n\n### Consequences\n\na\n\n### Consequences\n\nb\n", "duplicate-subsection"},
		{"unclosed frontmatter", "---\nstatus: accepted\n# T\n", "malformed-frontmatter"},
		{"malformed yaml", "---\nstatus: [accepted\n---\n# T\n\n## Decision Outcome\n\nx\n", "malformed-frontmatter"},
		{"non-scalar status", "---\nstatus: [a, b]\n---\n# T\n\n## Decision Outcome\n\nx\n", "malformed-frontmatter"},
		{"non-mapping frontmatter", "---\n- a\n---\n# T\n\n## Decision Outcome\n\nx\n", "malformed-frontmatter"},
		{"duplicate status key", "---\nstatus: accepted\nStatus: rejected\n---\n# T\n\n## Decision Outcome\n\nx\n", "malformed-frontmatter"},
		{"invalid utf-8", "# T\xff\n\n## Decision Outcome\n\nx\n", "invalid-utf8"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, diags := Parse("x.md", []byte(tt.doc), Options{})
			if len(diags) != 1 || diags[0].Code != tt.code || diags[0].Severity != Error || diags[0].Source != "x.md" {
				t.Errorf("got %v, want one %s error", diags, tt.code)
			}
		})
	}
}

func TestParseErrorLineNumbersAccountForFrontmatter(t *testing.T) {
	doc := "---\nstatus: accepted\n---\n\n# T\n\n## Decision Outcome\n\nx\n\n## Decision Outcome\n\ny\n"
	_, diags := Parse("x.md", []byte(doc), Options{})
	if len(diags) != 1 || diags[0].Line != 11 {
		t.Fatalf("got %v, want error on line 11", diags)
	}
}

func TestParseEmptyDecisionOutcomeIsNotAnError(t *testing.T) {
	adr := mustParse(t, "# T\n\n## Decision Outcome\n\n## Next\n")
	if adr.Decision != "" || adr.Consequences != "" || adr.Confirmation != "" {
		t.Errorf("expected empty sections, got %#v", adr)
	}
}

func FuzzParse(f *testing.F) {
	f.Add([]byte(validADR))
	f.Add([]byte("T\n===\n\nDecision Outcome\n---\n\n### Consequences\n"))
	f.Add([]byte("---\nstatus: &a [*a]\n---\n# x\n"))
	f.Add([]byte("# \n## Decision Outcome\n```\n### Consequences"))
	f.Fuzz(func(t *testing.T, data []byte) {
		adr, diags := Parse("fuzz.md", data, Options{})
		if HasErrors(diags) {
			return
		}
		if adr.Title == "" {
			t.Fatalf("parsed ADR without title")
		}
		for _, s := range []string{adr.Decision, adr.Consequences, adr.Confirmation} {
			if strings.Contains(s, "\r") {
				t.Fatalf("section contains CR: %q", s)
			}
			if s != strings.TrimSpace(s) && strings.TrimSpace(s) != "" && (strings.HasPrefix(s, "\n") || strings.HasSuffix(s, "\n")) {
				t.Fatalf("section has surrounding blank lines: %q", s)
			}
		}
	})
}

func TestParseMetadata(t *testing.T) {
	tests := []struct {
		doc    string
		date   string
		makers []string
	}{
		{"# T\n\n## Decision Outcome\n\nx\n", "", nil},
		{"---\ndate: 2026-01-01\ndecision-makers: Alice, Bob\n---\n# T\n\n## Decision Outcome\n\nx\n", "2026-01-01", []string{"Alice, Bob"}},
		{"---\nDate: \"01.02.2026\"\ndecision-makers:\n  - Alice\n  - Bob\n---\n# T\n\n## Decision Outcome\n\nx\n", "01.02.2026", []string{"Alice", "Bob"}},
		{"---\ndecision-makers: []\n---\n# T\n\n## Decision Outcome\n\nx\n", "", nil},
	}
	for _, tt := range tests {
		adr := mustParse(t, tt.doc)
		if adr.Date != tt.date || !reflect.DeepEqual(adr.DecisionMakers, tt.makers) {
			t.Errorf("%q: date=%q makers=%q", tt.doc, adr.Date, adr.DecisionMakers)
		}
	}
	for _, bad := range []string{
		"---\ndate: [1, 2]\n---\n# T\n\n## Decision Outcome\n\nx\n",
		"---\ndecision-makers:\n  a: b\n---\n# T\n\n## Decision Outcome\n\nx\n",
		"---\ndecision-makers: [[a]]\n---\n# T\n\n## Decision Outcome\n\nx\n",
		"---\ndate: a\nDATE: b\n---\n# T\n\n## Decision Outcome\n\nx\n",
	} {
		if _, diags := Parse("x.md", []byte(bad), Options{}); len(diags) != 1 || diags[0].Code != "malformed-frontmatter" {
			t.Errorf("%q: got %v", bad, diags)
		}
	}
}

func TestParseContentFindings(t *testing.T) {
	doc := "# T\n\n## Context\n\n[ignored](../ctx.md)\n\n## Decision Outcome\n\n" +
		"See [ADR 2](0002-x.md), [web](https://example.com), [anchor](#a), [root](/abs.md), [mail](mailto:a@b.c).\n\n" +
		"#### Detail\n\n- ![diagram](img/d.png)\n\n" +
		"### Consequences\n\n> [ref][r]\n\n[r]: ../other.md\n\n##### Deep\n\n## Next\n\n[outside](x.md)\n"
	adr, diags := Parse("docs/decisions/0001.md", []byte(doc), Options{ChosenOption: []string{}})
	if HasErrors(diags) {
		t.Fatal(diags)
	}
	var got []string
	for _, f := range adr.Findings {
		got = append(got, fmt.Sprintf("%d %s", f.Line, f.Code))
	}
	want := []string{
		"3 unknown-section",
		"9 relative-link",
		"11 heading-level-conflict",
		"13 relative-link",
		"17 relative-link",
		"23 unknown-section",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("findings %q, want %q\n%v", got, want, adr.Findings)
	}
	for _, f := range adr.Findings {
		if (f.Severity != Warning) != (f.Code == "unknown-section") || f.Source != "docs/decisions/0001.md" {
			t.Errorf("unexpected finding %+v", f)
		}
	}
}

func TestParseConfiguredSectionNames(t *testing.T) {
	opts := Options{
		DecisionOutcome: []string{"Decision Outcome", "Entscheidung"},
		Consequences:    []string{"Konsequenzen"},
		Confirmation:    []string{"Bestätigung"},
	}
	doc := "# Titel\n\n## Entscheidung\n\nWir nehmen X.\n\n### Konsequenzen\n\nK.\n\n### Bestätigung\n\nB.\n\n### Consequences\n\nignored\n"
	adr, diags := Parse("x.md", []byte(doc), opts)
	if HasErrors(diags) {
		t.Fatal(diags)
	}
	if adr.Decision != "Wir nehmen X." || adr.Consequences != "K." || adr.Confirmation != "B." {
		t.Errorf("got %#v", adr)
	}
	_, diags = Parse("x.md", []byte("# T\n\n## Context\n"), Options{DecisionOutcome: []string{"Entscheidung"}})
	if len(diags) != 1 || !strings.Contains(diags[0].Message, "'## Entscheidung'") {
		t.Errorf("got %v", diags)
	}
}

func TestOptionsValidate(t *testing.T) {
	if err := (Options{}).Validate(); err != nil {
		t.Error(err)
	}
	if err := (Options{Consequences: []string{" "}}).Validate(); err == nil {
		t.Error("empty name accepted")
	}
	if err := (Options{Consequences: []string{"Decision  outcome"}}).Validate(); err == nil {
		t.Error("overlapping name accepted")
	}
	if err := (Options{ChosenOption: []string{"Chosen option", " "}}).Validate(); err == nil {
		t.Error("empty chosen-option prefix accepted")
	}
	if err := (Options{ChosenOption: []string{}}).Validate(); err != nil {
		t.Error(err)
	}
}

func findingCodes(adr ADR, code string) []string {
	var got []string
	for _, f := range adr.Findings {
		if f.Code == code {
			got = append(got, fmt.Sprintf("%d %s", f.Line, f.Severity))
		}
	}
	return got
}

func TestParseMisplacedSubsection(t *testing.T) {
	tests := []struct {
		name string
		doc  string
		opts Options
		want []string
	}{
		{"correct", "# T\n\n## Decision Outcome\n\nx\n\n### Consequences\n\nc\n\n### Confirmation\n\nf\n", Options{}, nil},
		{"sibling H2", "# T\n\n## Decision Outcome\n\nx\n\n## Consequences\n\nc\n", Options{}, []string{"7 warning"}},
		{"H3 under other section", "# T\n\n## Context\n\n### Confirmation\n\nf\n\n## Decision Outcome\n\nx\n", Options{}, []string{"5 warning"}},
		{"H4 inside", "# T\n\n## Decision Outcome\n\nx\n\n#### Consequences\n\nc\n", Options{}, []string{"7 warning"}},
		{"in code block", "# T\n\n## Decision Outcome\n\nx\n\n```\n## Consequences\n```\n", Options{}, nil},
		{"configured names", "# T\n\n## Entscheidung\n\nx\n\n## Konsequenzen\n\nc\n\n## Consequences\n",
			Options{DecisionOutcome: []string{"Entscheidung"}, Consequences: []string{"Konsequenzen"}}, []string{"7 warning"}},
	}
	for _, tt := range tests {
		adr, diags := Parse("x.md", []byte(tt.doc), tt.opts)
		if HasErrors(diags) {
			t.Fatalf("%s: %v", tt.name, diags)
		}
		if got := findingCodes(adr, "misplaced-subsection"); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: got %q, want %q\n%v", tt.name, got, tt.want, adr.Findings)
		}
	}
	adr := mustParse(t, "# T\n\n## Decision Outcome\n\nChosen option: x\n\n## *Consequences*\n\n#### Confirmation\n")
	adr2 := mustParse(t, "# T\n\n## Decision Outcome\n\nChosen option: x\n\n#### Confirmation\n")
	if f := adr.Findings; len(f) != 2 ||
		f[0].Message != "'## *Consequences*' is not a '### Consequences' subsection of '## Decision Outcome'; its content is not included in the instructions" ||
		f[1].Message != "'#### Confirmation' is not a '### Confirmation' subsection of '## Decision Outcome'; its content is not included in the instructions" {
		t.Errorf("messages: %v", f)
	}
	// Inside Decision Outcome, the level-4 heading is also a heading-level-conflict.
	if len(adr2.Findings) != 2 || adr2.Findings[0].Code != "heading-level-conflict" || adr2.Findings[1].Message != "'#### Confirmation' is not a '### Confirmation' subsection of '## Decision Outcome'; its content is included as part of the decision, not as Confirmation" {
		t.Errorf("inside message: %v", adr2.Findings)
	}
}

func TestParseChosenOption(t *testing.T) {
	tests := []struct {
		name    string
		lead    string
		opts    Options
		missing bool
	}{
		{"template", "Chosen option: \"X\", because y.", Options{}, false},
		{"emphasis", "**Chosen option**: X", Options{}, false},
		{"case and spaces", "chosen   OPTION: X", Options{}, false},
		{"alternative prefix", "Selected option: X", Options{}, false},
		{"free text", "We use X.", Options{}, true},
		{"word continues", "Chosen optionality: X", Options{}, true},
		{"list first", "- Chosen option: X", Options{}, true},
		{"disabled", "We use X.", Options{ChosenOption: []string{}}, false},
		{"configured", "Gewählte Option: X, weil y.", Options{ChosenOption: []string{"Gewählte Option"}}, false},
		{"configured replaces default", "Chosen option: X", Options{ChosenOption: []string{"Gewählte Option"}}, true},
	}
	for _, tt := range tests {
		doc := "# T\n\n## Decision Outcome\n\n" + tt.lead + "\n"
		adr, diags := Parse("x.md", []byte(doc), tt.opts)
		if HasErrors(diags) {
			t.Fatalf("%s: %v", tt.name, diags)
		}
		got := findingCodes(adr, "missing-chosen-option")
		if tt.missing != (len(got) == 1) || len(got) > 1 || tt.missing && got[0] != "3 info" {
			t.Errorf("%s: got %q, missing=%v", tt.name, got, tt.missing)
		}
	}
	if got := findingCodes(mustParse(t, "# T\n\n## Decision Outcome\n"), "missing-chosen-option"); got != nil {
		t.Errorf("empty outcome reported: %q", got)
	}
	adr := mustParse(t, "# T\n\n## Decision Outcome\n\n### Consequences\n\nc\n")
	if got := findingCodes(adr, "missing-chosen-option"); len(got) != 1 {
		t.Errorf("empty lead with consequences: %q", got)
	}
}

func TestParseUnknownSubsections(t *testing.T) {
	doc := "# T\n\n## Decision Outcome\n\nChosen option: x.\n\n### Identity\n\nKeys are stable.\n\n#### Detail\n\nd\n\n### Empty\n\n### Consequences\n\nC.\n\n### Rollout\n\nIn steps.\n\n### Confirmation\n\nF.\n"

	adr, diags := Parse("x.md", []byte(doc), Options{})
	if HasErrors(diags) {
		t.Fatal(diags)
	}
	if adr.Decision != "Chosen option: x." || adr.Consequences != "C." || adr.Confirmation != "F." {
		t.Errorf("ignore: %q / %q / %q", adr.Decision, adr.Consequences, adr.Confirmation)
	}
	if got := findingCodes(adr, "unknown-subsection"); !reflect.DeepEqual(got, []string{"7 warning", "15 warning", "21 warning"}) {
		t.Errorf("unknown-subsection: %q", got)
	}
	if f := adr.Findings[0]; f.Message != "'### Identity' is not a recognised subsection of '## Decision Outcome'; its content is not included in the instructions (set sections.decisionOutcomeSubsections to include to add it to the decision)" {
		t.Errorf("message: %q", f.Message)
	}
	if got := findingCodes(adr, "heading-level-conflict"); got != nil {
		t.Errorf("content of an ignored subsection reported: %q", got)
	}

	adr, diags = Parse("x.md", []byte(doc), Options{Subsections: SubsectionsInclude})
	if HasErrors(diags) {
		t.Fatal(diags)
	}
	want := "Chosen option: x.\n\n##### Identity\n\nKeys are stable.\n\n#### Detail\n\nd\n\n##### Rollout\n\nIn steps."
	if adr.Decision != want || adr.Consequences != "C." || adr.Confirmation != "F." {
		t.Errorf("include:\n got %q\nwant %q", adr.Decision, want)
	}
	if got := findingCodes(adr, "unknown-subsection"); got != nil {
		t.Errorf("unknown-subsection with include: %q", got)
	}
	if got := findingCodes(adr, "heading-level-conflict"); !reflect.DeepEqual(got, []string{"11 warning"}) {
		t.Errorf("content of an included subsection not checked: %q", got)
	}

	// Included subsections without a lead.
	adr, _ = Parse("x.md", []byte("# T\n\n## Decision Outcome\n\n### A\n\na\n"), Options{Subsections: SubsectionsInclude})
	if adr.Decision != "##### A\n\na" {
		t.Errorf("without lead: %q", adr.Decision)
	}
}

func TestParseUnknownSections(t *testing.T) {
	const outcome = "## Decision Outcome\n\nChosen option: x.\n\n"
	tests := []struct {
		name, doc string
		opts      Options
		want      []string
	}{
		{"option at the wrong level", "# T\n\n" + outcome + "## Pros and Cons of the Options\n\n### A\n\na\n\n## B\n\nb\n", Options{}, []string{"13 info"}},
		{"before Decision Outcome", "# T\n\n## Notes\n\nn\n\n" + outcome, Options{}, []string{"3 info"}},
		{"line counts frontmatter", "---\nstatus: accepted\n---\n# T\n\n## Notes\n\nn\n\n" + outcome, Options{}, []string{"6 info"}},
		{"only nested headings", "# T\n\n" + outcome + "## Notes\n\n### A\n", Options{}, []string{"7 info"}},
		{"setext", "# T\n\n" + outcome + "Notes\n---\n\nn\n", Options{}, []string{"7 info"}},
		{"each occurrence", "# T\n\n" + outcome + "## N\n\nn\n\n## N\n\nn\n", Options{}, []string{"7 info", "11 info"}},
		{"empty", "# T\n\n" + outcome + "## Notes\n\n## More Information\n\nm\n", Options{}, nil},
		{"recognised and duplicated", "# T\n\n" + outcome + "## Patterns\n\np\n\n## patterns\n\np\n", Options{}, nil},
		{"in code block", "# T\n\n" + outcome + "```\n## Notes\n\nn\n```\n", Options{}, nil},
		{"configured name", "# T\n\n" + outcome + "## Links\n\nl\n",
			Options{Additional: map[SectionID][]string{SectionMoreInformation: {"Links"}}}, nil},
		{"replaced default name", "# T\n\n" + outcome + "## More Information\n\nm\n",
			Options{Additional: map[SectionID][]string{SectionMoreInformation: {"Links"}}}, []string{"7 info"}},
		{"misplaced subsections", "# T\n\n" + outcome + "## Consequences\n\nc\n\n## Positive Consequences\n\np\n\n## Confirmation\n\nf\n", Options{}, nil},
		{"status section", "# T\n\n## Status\n\naccepted\n\n" + outcome, Options{}, nil},
		{"status after Decision Outcome", "# T\n\n" + outcome + "## Status\n\naccepted\n", Options{}, []string{"7 info"}},
	}
	for _, tt := range tests {
		adr, diags := Parse("x.md", []byte(tt.doc), tt.opts)
		if HasErrors(diags) {
			t.Fatalf("%s: %v", tt.name, diags)
		}
		if got := findingCodes(adr, "unknown-section"); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: got %q, want %q", tt.name, got, tt.want)
		}
	}

	adr := mustParse(t, "# T\n\n"+outcome+"## *My* Notes\n\nn\n")
	if f := adr.Findings; len(f) != 1 || f[0].Message != "'## *My* Notes' is not a recognised section; its content is not included in any view (correct the heading or its level, or add the name to a section under sections in the configuration)" {
		t.Errorf("message: %v", f)
	}

	// Excluded ADRs are not reported.
	adr = mustParse(t, "---\nstatus: rejected\n---\n# T\n\n"+outcome+"## Notes\n\nn\n")
	if got := Validate([]ADR{adr}, Policy{}); len(got) != 0 {
		t.Errorf("excluded ADR: %v", got)
	}
}

func TestParseConsequenceParts(t *testing.T) {
	tests := []struct {
		name string
		body string
		opts Options
		want string
	}{
		{"MADR 2.x parts", "### Positive Consequences\n\n* p\n\n### Negative Consequences\n\n* n\n",
			Options{}, "##### Positive Consequences\n\n* p\n\n##### Negative Consequences\n\n* n"},
		{"consequences followed by parts", "### Consequences\n\n* c\n\n### Positive Consequences\n\n* p\n\n### Negative Consequences\n\n* n\n",
			Options{}, "* c\n\n##### Positive Consequences\n\n* p\n\n##### Negative Consequences\n\n* n"},
		{"part before consequences", "### Negative Consequences\n\n* n\n\n### Consequences\n\n* c\n",
			Options{}, "##### Negative Consequences\n\n* n\n\n##### Consequences\n\n* c"},
		{"empty part is skipped", "### Positive Consequences\n\n### Negative Consequences\n\n* n\n",
			Options{}, "##### Negative Consequences\n\n* n"},
		{"inline markup kept in title", "### *Positive* Consequences\n\n* p\n",
			Options{}, "##### *Positive* Consequences\n\n* p"},
		{"configured parts", "### Vorteile\n\n* p\n",
			Options{ConsequenceParts: []string{"Vorteile"}}, "##### Vorteile\n\n* p"},
		{"disabled parts", "### Positive Consequences\n\n* p\n",
			Options{ConsequenceParts: []string{}}, ""},
		{"default part configured as consequences", "### Positive Consequences\n\n* p\n",
			Options{Consequences: []string{"Positive Consequences"}}, "* p"},
	}
	for _, tt := range tests {
		doc := "# T\n\n## Decision Outcome\n\nChosen option: x.\n\n" + tt.body
		adr, diags := Parse("x.md", []byte(doc), tt.opts)
		if HasErrors(diags) {
			t.Fatalf("%s: %v", tt.name, diags)
		}
		if adr.Consequences != tt.want {
			t.Errorf("%s:\n got %q\nwant %q", tt.name, adr.Consequences, tt.want)
		}
		if adr.Decision != "Chosen option: x." {
			t.Errorf("%s: decision %q", tt.name, adr.Decision)
		}
	}

	_, diags := Parse("x.md", []byte("# T\n\n## Decision Outcome\n\n### Positive Consequences\n\na\n\n### positive consequences\n\nb\n"), Options{})
	if len(diags) != 1 || diags[0].Code != "duplicate-subsection" || diags[0].Line != 9 ||
		diags[0].Message != "'## Decision Outcome' contains more than one '### positive consequences' subsection" {
		t.Errorf("duplicate part: %v", diags)
	}

	adr := mustParse(t, "# T\n\n## Decision Outcome\n\nChosen option: x\n\n## Positive Consequences\n\np\n")
	if got := findingCodes(adr, "misplaced-subsection"); !reflect.DeepEqual(got, []string{"7 warning"}) ||
		adr.Findings[0].Message != "'## Positive Consequences' is not a '### Positive Consequences' subsection of '## Decision Outcome'; its content is not included in the instructions" {
		t.Errorf("misplaced part: %v", adr.Findings)
	}
}

func TestParseMisplacedSubsectionEffect(t *testing.T) {
	tests := []struct {
		name, doc, effect string
		opts              Options
	}{
		{"inside ignored subsection", "# T\n\n## Decision Outcome\n\nx\n\n### Notes\n\n#### Confirmation\n",
			"its content is not included in the instructions", Options{}},
		{"inside included subsection", "# T\n\n## Decision Outcome\n\nx\n\n### Notes\n\n#### Confirmation\n",
			"its content is included as part of the decision, not as Confirmation", Options{Subsections: SubsectionsInclude}},
		{"inside consequences", "# T\n\n## Decision Outcome\n\nx\n\n### Consequences\n\n#### Confirmation\n",
			"its content is included as part of Consequences, not as Confirmation", Options{}},
		{"inside an additional section", "# T\n\n## Decision Outcome\n\nx\n\n## More Information\n\n#### Confirmation\n",
			"its content is not included in the instructions", Options{}},
	}
	for _, tt := range tests {
		adr, diags := Parse("x.md", []byte(tt.doc), tt.opts)
		if HasErrors(diags) {
			t.Fatalf("%s: %v", tt.name, diags)
		}
		var msg string
		for _, f := range adr.Findings {
			if f.Code == "misplaced-subsection" {
				msg = f.Message
			}
		}
		if !strings.HasSuffix(msg, "; "+tt.effect) {
			t.Errorf("%s: %q", tt.name, msg)
		}
	}
}

func TestParsePlaceholderTitle(t *testing.T) {
	for doc, want := range map[string][]string{
		"# {short title of solved problem and solution}\n\n## Decision Outcome\n\nChosen option: x\n": {"1 warning"},
		"# *{title}*\n\n## Decision Outcome\n\nChosen option: x\n":                                    {"1 warning"},
		"# Use {braces} in templates\n\n## Decision Outcome\n\nChosen option: x\n":                    nil,
	} {
		if got := findingCodes(mustParse(t, doc), "placeholder-title"); !reflect.DeepEqual(got, want) {
			t.Errorf("%q: got %q, want %q", doc, got, want)
		}
	}
}

func TestParseToolDirectiveInContent(t *testing.T) {
	tests := []struct {
		name, tail string
		want       []string
	}{
		{"file-wide markdownlint directive at the end", "\n<!-- markdownlint-disable-file MD022 MD041 -->\n", []string{"7 warning"}},
		{"range directive", "\n<!-- markdownlint-disable MD013 -->\nlong\n\n<!-- markdownlint-enable MD013 -->\n", []string{"7 warning", "10 warning"}},
		{"prettier range", "\n<!-- prettier-ignore-start -->\n\n| a |\n\n<!-- prettier-ignore-end -->\n", []string{"7 warning", "11 warning"}},
		{"next-line directive is local", "\n<!-- markdownlint-disable-next-line MD013 -->\nlong\n", nil},
		{"plain comment", "\n<!-- This is an optional element. -->\n", nil},
		{"in code block", "\n```\n<!-- markdownlint-disable-file -->\n```\n", nil},
	}
	for _, tt := range tests {
		adr := mustParse(t, "# T\n\n## Decision Outcome\n\nChosen option: x.\n"+tt.tail)
		if got := findingCodes(adr, "tool-directive-in-content"); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: got %q, want %q", tt.name, got, tt.want)
		}
	}
	adr := mustParse(t, "# T\n\n## Decision Outcome\n\nChosen option: x.\n\n<!-- markdownlint-disable-file MD022 -->\n")
	if f := adr.Findings; len(f) != 1 || f[0].Message != `selected content contains the tool directive "markdownlint-disable-file", which is copied unchanged and then applies to the rest of the generated instruction file; move it out of the section, for example to the top of the ADR` {
		t.Errorf("message: %v", f)
	}
	// Outside the selected sections a directive is not reported.
	adr = mustParse(t, "# T\n\n## Decision Outcome\n\nChosen option: x.\n\n## More Information\n\n<!-- markdownlint-disable-file -->\n")
	if got := findingCodes(adr, "tool-directive-in-content"); got != nil {
		t.Errorf("unselected section: %q", got)
	}
}
