package madr

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

const outcome = "## Decision Outcome\n\nChosen option: A.\n"

// codes returns "line code" for every diagnostic.
func codes(diags []Diagnostic) []string {
	var out []string
	for _, d := range diags {
		out = append(out, fmt.Sprintf("%d %s", d.Line, d.Code))
	}
	return out
}

func TestFrontmatterIsReadCompletely(t *testing.T) {
	for name, fm := range map[string]string{
		"first key indented":    " title-x: a\nstatus: rejected",
		"flow mapping first":    "{a: b}\nstatus: rejected",
		"second document":       "a: 1\n--- b\nstatus: rejected",
		"line break in status":  `status: "proposed\n\n### Fake"`,
		"control in date":       `date: "a\eb"`,
		"line break in a maker": `decision-makers: ["a\nb"]`,
	} {
		_, diags := Parse("a.md", []byte("---\n"+fm+"\n---\n# T\n\n"+outcome), Options{})
		if len(diags) != 1 || diags[0].Code != "malformed-frontmatter" {
			t.Errorf("%s: got %v", name, diags)
		}
	}
	for name, fm := range map[string]string{
		"empty": "", "comment only": "# c", "null": "~", "folded status": "status: >\n  accepted\n",
	} {
		if _, diags := Parse("a.md", []byte("---\n"+fm+"\n---\n# T\n\n"+outcome), Options{}); len(diags) != 0 {
			t.Errorf("%s: got %v", name, diags)
		}
	}
}

func TestStatusOutsideFrontmatterIsReported(t *testing.T) {
	tests := []struct {
		name, doc string
		want      []string
	}{
		{"blank line before frontmatter", "\n---\nstatus: rejected\n---\n# T\n\n" + outcome, []string{"2 misplaced-frontmatter"}},
		{"comment before frontmatter", "<!-- a\nb -->\n---\ntitle: x\nstatus: rejected\n---\n# T\n\n" + outcome, []string{"3 misplaced-frontmatter"}},
		{"indented opening line", " ---\nStatus: rejected\n---\n# T\n\n" + outcome, []string{"1 misplaced-frontmatter"}},
		{"no status in the block", "\n---\ntitle: x\n---\n# T\n\n" + outcome, nil},
		{"empty status in real frontmatter", "---\nstatus:\n---\n# T\n\n" + outcome, nil},
		{"empty status, status in the body", "---\nstatus:\n---\n# T\n\nStatus: rejected\n\n" + outcome, []string{"6 status-outside-frontmatter"}},
		{"thematic break", "\n---\n\n# T\n\n" + outcome, nil},
		{"MADR 2 bullet", "# T\n\n* Status: rejected\n* Date: x\n\n" + outcome, []string{"3 status-outside-frontmatter"}},
		{"later bullet, bold", "# T\n\n- Deciders: x\n- **Status:** *Superseded* by 9\n\n" + outcome, []string{"4 status-outside-frontmatter"}},
		{"paragraph", "# T\n\nStatus: proposed\n\n" + outcome, []string{"3 status-outside-frontmatter"}},
		{"section", "# T\n\n## Status\n\nDeprecated\n\n" + outcome, []string{"5 status-outside-frontmatter"}},
		{"accepted in the body", "# T\n\n* Status: accepted\n\n" + outcome, nil},
		{"frontmatter status wins", "---\nstatus: accepted\n---\n# T\n\n* Status: rejected\n\n" + outcome, nil},
		{"status in a later section", "# T\n\n## Context and Problem Statement\n\n* Status: rejected\n\n" + outcome, nil},
		{"status in code", "# T\n\n```\nStatus: rejected\n```\n\n" + outcome, nil},
	}
	for _, tt := range tests {
		if got := codes(mustParse(t, tt.doc).Findings); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: got %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestUnclosedBlock(t *testing.T) {
	for name, tail := range map[string]string{
		"fence": "### Confirmation\n\n```sh\nmake", "tilde": "### Confirmation\n\n~~~\nx\n", "comment": "### Consequences\n\n<!-- x\n", "pre": "\n<pre>\nx\n",
	} {
		d := mustParseDocument(t, "# T\n\n"+outcome+"\n"+tail, Options{})
		if got := d.CheckSelection(LegacySelection); len(got) != 1 || got[0].Code != "unclosed-block" || got[0].Severity != Error || got[0].Line == 0 {
			t.Errorf("%s: got %v", name, got)
		}
	}
	d := mustParseDocument(t, "# T\n\n"+outcome+"\n## Patterns\n\n```\nx\n", Options{})
	if got := d.CheckSelection(LegacySelection); got != nil {
		t.Errorf("unselected section: %v", got)
	}
	if got := d.CheckSelection([]SectionID{SectionPatterns}); len(got) != 1 {
		t.Errorf("selected section: %v", got)
	}
	for _, tail := range []string{"```\nx\n```", "- ```\n  x", "<div>\nx", "    ```", "> ```", "text <!-- x"} {
		d := mustParseDocument(t, "# T\n\n"+outcome+"\n"+tail, Options{})
		if got := d.CheckSelection(LegacySelection); got != nil {
			t.Errorf("%q: %v", tail, got)
		}
	}
}

func TestContradictoryStatus(t *testing.T) {
	for raw, want := range map[string]bool{
		"accepted, superseded by ADR-0009": true, "Accepted (Superseded by 9)": true, "accepted but deprecated": true, "accepted/rejected": false,
		"accepted": false, "accepted; supersedes ADR-0045": false, "superseded by accepted ADR": false, "rejected": false,
	} {
		s := ParseStatus(raw)
		if s.Contradictory() != want {
			t.Errorf("%q: %v", raw, s.Contradictory())
		}
		a := ADR{Title: "T", Status: s, Decision: "x"}
		found := strings.Contains(strings.Join(codes(Validate([]ADR{a}, Policy{AcceptedStatuses: DefaultAcceptedStatuses})), " "), "contradictory-status")
		if found != want {
			t.Errorf("%q: reported = %v", raw, found)
		}
		if d := Validate([]ADR{a}, Policy{AcceptedStatuses: []string{raw}}); strings.Contains(fmt.Sprint(d), "contradictory-status") {
			t.Errorf("%q: reported although the full value is accepted", raw)
		}
	}
}

func TestReferences(t *testing.T) {
	doc := "# T\n\n## Decision Outcome\n\nChosen option: [A], see [spec][1], [ok], [1][] and ![i][1].\n\n[ok]: https://ok\n\n## More Information\n\n[1]: https://a\n[a]: https://b\n"
	d := mustParseDocument(t, doc, Options{})
	if got, want := codes(d.Findings(LegacySelection)), []string{"5 unresolved-reference", "5 unresolved-reference"}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if got := d.Findings([]SectionID{SectionDecision, SectionMoreInformation}); got != nil {
		t.Errorf("definitions are selected: %v", got)
	}

	adr := func(source, label, dest string) ADR {
		a, _ := Parse(source, []byte("---\nstatus: accepted\n---\n# "+source+"\n\n"+outcome+"\nSee [x]["+label+"].\n\n["+label+"]: "+dest+"\n"), Options{})
		return a
	}
	p := Policy{AcceptedStatuses: DefaultAcceptedStatuses}
	diags := Validate([]ADR{adr("a.md", "Ref", "https://a"), adr("b.md", "ref", "https://b"), adr("c.md", "other", "https://c")}, p)
	if len(diags) != 1 || diags[0].Code != "conflicting-reference" || diags[0].Severity != Warning || !strings.Contains(diags[0].Message, "b.md") || strings.Contains(diags[0].Message, "c.md") {
		t.Errorf("conflict: %v", diags)
	}
	if diags := Validate([]ADR{adr("a.md", "r", "https://a"), adr("b.md", "r", "https://a")}, p); len(diags) != 0 {
		t.Errorf("equal definitions: %v", diags)
	}
	excluded := adr("b.md", "r", "https://b")
	excluded.Status = ParseStatus("rejected")
	if diags := Validate([]ADR{adr("a.md", "r", "https://a"), excluded}, p); len(diags) != 0 {
		t.Errorf("excluded ADR: %v", diags)
	}
}
