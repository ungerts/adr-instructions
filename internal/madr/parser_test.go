package madr

import (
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
	adr, diags := Parse("docs/decisions/0001.md", []byte(doc))
	if HasErrors(diags) {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	return adr
}

func TestParseValidDocumentExtractsSelectedSections(t *testing.T) {
	adr := mustParse(t, validADR)
	want := ADR{
		Title:        "Use PostgreSQL",
		Status:       Status{Raw: "accepted", Class: StatusAccepted},
		Source:       "docs/decisions/0001.md",
		Decision:     "Chosen option: PostgreSQL.",
		Consequences: "- Database migrations must be version controlled.\n- Integration tests must use PostgreSQL.",
		Confirmation: "Database integration tests verify persistence behavior.",
	}
	if adr != want {
		t.Errorf("got  %#v\nwant %#v", adr, want)
	}
}

func TestParseCRLFAndBOMProduceSameResultAsLF(t *testing.T) {
	lf := mustParse(t, validADR)
	crlf := mustParse(t, "\xEF\xBB\xBF"+strings.ReplaceAll(validADR, "\n", "\r\n"))
	if lf != crlf {
		t.Errorf("CRLF+BOM result differs:\n%#v\n%#v", lf, crlf)
	}
	cr := mustParse(t, strings.ReplaceAll(validADR, "\n", "\r"))
	if lf != cr {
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
			_, diags := Parse("x.md", []byte(tt.doc))
			if len(diags) != 1 || diags[0].Code != tt.code || diags[0].Severity != Error || diags[0].Source != "x.md" {
				t.Errorf("got %v, want one %s error", diags, tt.code)
			}
		})
	}
}

func TestParseErrorLineNumbersAccountForFrontmatter(t *testing.T) {
	doc := "---\nstatus: accepted\n---\n\n# T\n\n## Decision Outcome\n\nx\n\n## Decision Outcome\n\ny\n"
	_, diags := Parse("x.md", []byte(doc))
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
		adr, diags := Parse("fuzz.md", data)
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
