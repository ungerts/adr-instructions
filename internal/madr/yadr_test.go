package madr

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const minimalYADR = "title: T\ndecision-outcome:\n  chosen-option:\n    link: X\n    justification: Y\n"

func mustParseYADR(t *testing.T, src string) Document {
	t.Helper()
	d, diags := ParseYADR("a.yaml", []byte(src))
	if len(diags) > 0 {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	return d
}

func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "yadr", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// Equivalent documents have the same canonical model in both formats.
func TestYADRMatchesMADR(t *testing.T) {
	y := mustParseYADR(t, string(readFixture(t, "equivalent/0001-use-outbox.yaml")))
	m, diags := ParseDocument("a.yaml", readFixture(t, "equivalent/0001-use-outbox.md"), Options{})
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	for _, id := range SectionIDs() {
		if y.Section(id) == "" || y.Section(id) != m.Section(id) {
			t.Errorf("%s:\nYADR:\n%s\nMADR:\n%s", id, y.Section(id), m.Section(id))
		}
	}
	if y.Title != m.Title || y.Status != m.Status || y.Date != m.Date || !reflect.DeepEqual(y.DecisionMakers, m.DecisionMakers) {
		t.Errorf("metadata differs: %+v %+v", y.ADR, m.ADR)
	}
	if f := y.Findings(SectionIDs()); len(f) != 0 {
		t.Errorf("findings: %v", f)
	}
	if f := m.Findings(SectionIDs()); len(f) != 0 {
		t.Errorf("MADR findings: %v", f)
	}
}

func TestYADRUpstream(t *testing.T) {
	d := mustParseYADR(t, string(readFixture(t, "upstream/use-yaml-as-adr-syntax.yaml")))
	if d.Status.Class != StatusProposed || d.Date != "2026-01-23" {
		t.Errorf("metadata: %+v", d.ADR)
	}
	// Anchor names in pros-and-cons resolve to option titles; text that only
	// looks like an alias is copied as it is.
	if pc := d.Section(SectionProsAndCons); !strings.HasPrefix(pc, "##### Markdown with additional semantic anchors\n\n###### Pros\n\n- good for humans\n\n###### Neutral\n\n") {
		t.Errorf("pros and cons:\n%s", pc)
	}
	if !strings.HasPrefix(d.Decision, "Chosen option: YAML (*yaml)\n\npromising PoC") {
		t.Errorf("decision: %q", d.Decision)
	}

	d = mustParseYADR(t, string(readFixture(t, "upstream/yaml-as-additional-syntax-for-madr.yaml")))
	if d.Status.Class != StatusUnrecognized || d.Confirmation != "Dec 17 meeting, usage of online schema validation tools" {
		t.Errorf("%+v", d.ADR)
	}
	if diags := Validate([]ADR{d.ADR}, Policy{AcceptedStatuses: DefaultAcceptedStatuses}); len(diags) != 1 || diags[0].Code != "unknown-status" {
		t.Errorf("decided must stay unrecognised: %v", diags)
	}

	d = mustParseYADR(t, string(readFixture(t, "upstream/yadr-template-full.yaml")))
	if !strings.HasPrefix(d.Decision, "Chosen option: {title of option 1}\n") || !strings.Contains(d.Consequences, "- {argument a}") {
		t.Errorf("aliases not resolved: %q %q", d.Decision, d.Consequences)
	}
	if len(d.ADR.Findings) != 1 || d.ADR.Findings[0].Code != "placeholder-title" {
		t.Errorf("findings: %v", d.ADR.Findings)
	}

	d = mustParseYADR(t, string(readFixture(t, "upstream/yadr-template-bare.yaml")))
	if !strings.Contains(d.Consequences, "##### Positive Consequences\n\n- TODO <!-- argument1 -->") || d.Confirmation != "TODO" || len(d.ADR.Findings) != 0 {
		t.Errorf("bare template: %+v", d.ADR)
	}
}

func TestYADRMinimalAndNulls(t *testing.T) {
	d := mustParseYADR(t, minimalYADR)
	if d.Title != "T" || d.Status.Class != StatusMissing || d.Decision != "Chosen option: X\n\nY" || d.Sections != nil || len(d.ADR.Findings) != 0 {
		t.Errorf("%+v", d)
	}
	d = mustParseYADR(t, "metadata:\ntitle: 2026\ndecision-drivers:\n- \n- ''\nmore-information: null\ndecision-outcome:\n")
	if d.Title != "2026" || d.Decision != "" || d.Section(SectionDecisionDrivers) != "" {
		t.Errorf("%+v", d)
	}
	diags := Validate([]ADR{d.ADR}, Policy{})
	if len(diags) != 2 || diags[0].Code != "no-status" || diags[1].Code != "empty-decision-outcome" {
		t.Errorf("%v", diags)
	}
}

func TestYADREncodingIsNormalised(t *testing.T) {
	src := "title: T\ndecision-outcome:\n  confirmation: |\n\n    a\n\n      b\n\n"
	want := mustParseYADR(t, src)
	got := mustParseYADR(t, "\ufeff"+strings.ReplaceAll(src, "\n", "\r\n"))
	if want.Confirmation != "a\n\n  b" || !reflect.DeepEqual(got, want) {
		t.Errorf("%q %q", want.Confirmation, got.Confirmation)
	}
	if d := mustParseYADR(t, "title: T\ndecision-outcome:\n  confirmation: \"a\\r\\nb\"\n"); d.Confirmation != "a\nb" {
		t.Errorf("escaped CRLF: %q", d.Confirmation)
	}
}

func TestYADRErrors(t *testing.T) {
	many := func(n int, item string) string {
		return minimalYADR + "decision-drivers:\n- &a " + strings.Repeat("x", 2000) + "\n" + strings.Repeat(item, n)
	}
	tests := []struct {
		name, src, code string
		line            int
	}{
		{"empty", "", "malformed-yadr", 0},
		{"comment only", "# x\n", "malformed-yadr", 0},
		{"sequence", "- a\n", "malformed-yadr", 0},
		{"syntax", "title: T\n  bad: [\n", "malformed-yadr", 2},
		{"invalid utf8", "title: \xff\n", "invalid-utf8", 0},
		{"two documents", minimalYADR + "---\n" + minimalYADR, "malformed-yadr", 6},
		{"broken second document", minimalYADR + "---\na: [\n", "malformed-yadr", 0},
		{"duplicate key", minimalYADR + "title: U\n", "malformed-yadr", 6},
		{"duplicate key in unknown field", minimalYADR + "x: {a: 1, a: 2}\n", "malformed-yadr", 6},
		{"complex key", minimalYADR + "? [a]\n: b\n", "malformed-yadr", 6},
		{"merge key", minimalYADR + "x: &x {a: 1}\ny:\n  <<: *x\n", "malformed-yadr", 8},
		{"alias to mapping", minimalYADR + "x: &x {a: 1}\ny: *x\n", "malformed-yadr", 7},
		{"cyclic alias", minimalYADR + "x: &x [*x]\n", "malformed-yadr", 6},
		{"unknown alias", minimalYADR + "x: *x\n", "malformed-yadr", 0},
		{"too many aliases", many(1001, "- *a\n"), "malformed-yadr", 0},
		{"alias expansion size", many(600, "- *a\n"), "malformed-yadr", 0},
		{"missing title", "decision-outcome: {}\n", "missing-h1", 0},
		{"empty title", "title: ' '\ndecision-outcome: {}\n", "empty-h1", 1},
		{"multi-line title", "title: \"a\\nb\"\ndecision-outcome: {}\n", "invalid-field", 1},
		{"missing outcome", "title: T\n", "missing-decision-outcome", 0},
		{"outcome type", "title: T\ndecision-outcome: X\n", "invalid-field", 2},
		{"list type", minimalYADR + "decision-drivers: x\n", "invalid-field", 6},
		{"item type", minimalYADR + "decision-drivers:\n- a: b\n", "invalid-field", 7},
		{"text type", minimalYADR + "more-information: [x]\n", "invalid-field", 6},
		{"custom tag", minimalYADR + "more-information: !x y\n", "invalid-field", 6},
		{"binary tag", minimalYADR + "more-information: !!binary aGk=\n", "invalid-field", 6},
		{"control character", minimalYADR + "more-information: \"a\\eb\"\n", "invalid-field", 6},
		{"two spellings", "title: T\ndecision-outcome:\n  consequences:\n    good: [a]\n    positive: [b]\n", "conflicting-fields", 5},
		{"two confirmations", "title: T\nconfirmation: a\ndecision-outcome:\n  confirmation: b\n", "conflicting-fields", 4},
		{"open fence", minimalYADR + "more-information: |\n  ```\n  x\n", "unclosed-block", 6},
		{"open comment", minimalYADR + "more-information: <!-- x\n", "unclosed-block", 6},
	}
	for _, tt := range tests {
		_, diags := ParseYADR("a.yaml", []byte(tt.src))
		if len(diags) != 1 || diags[0].Code != tt.code || diags[0].Severity != Error {
			t.Errorf("%s: got %v, want one %s", tt.name, diags, tt.code)
			continue
		}
		if tt.line > 0 && diags[0].Line != tt.line {
			t.Errorf("%s: line %d, want %d (%s)", tt.name, diags[0].Line, tt.line, diags[0])
		}
	}
	// Independent field errors are all reported, in line order.
	_, diags := ParseYADR("a.yaml", []byte("more-information: []\ndecision-drivers: x\ntitle: [a]\ndecision-outcome: {}\n"))
	var lines []int
	for _, d := range diags {
		lines = append(lines, d.Line)
	}
	if !reflect.DeepEqual(lines, []int{1, 2, 3}) {
		t.Errorf("errors: %v", diags)
	}
}

func TestYADRFindings(t *testing.T) {
	d := mustParseYADR(t, `title: T
typo: x
decision-outcome:
  consequences:
    positive:
    - see [x](../x.md)
    netural: []
  confirmation: |

    text

    # Top

    [y](y.md)
`)
	var got []string
	for _, f := range d.ADR.Findings {
		got = append(got, fmt.Sprintf("%s:%d", f.Code, f.Line))
	}
	want := []string{"unknown-field:2", "missing-chosen-option:4", "relative-link:6", "unknown-field:7", "heading-level-conflict:12", "relative-link:14"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v\nwant %v", got, want)
	}
}

func FuzzParseYADR(f *testing.F) {
	f.Add([]byte(minimalYADR))
	f.Add([]byte("title: &a T\nconsidered-options: [&o *a]\ndecision-outcome: {chosen-option: {link: *a}}\n"))
	f.Add([]byte("title: T\ndecision-outcome:\n  confirmation: |2\n\n      a\n     b\n  consequences: {bad: [\"x\\n\\ny\"]}\n"))
	f.Add([]byte("title: T\npros-and-cons-of-the-options: {o: {description: \"```\\n```\", pros: [a]}}\ndecision-outcome: {}\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		d, diags := ParseYADR("f.yaml", data)
		d2, diags2 := ParseYADR("f.yaml", data)
		if !reflect.DeepEqual(d, d2) || !reflect.DeepEqual(diags, diags2) {
			t.Fatal("non-deterministic result")
		}
		if HasErrors(diags) {
			return
		}
		if d.Title == "" || strings.Contains(d.Title, "\n") {
			t.Fatalf("invalid title %q", d.Title)
		}
		for _, id := range SectionIDs() {
			s := d.Section(id)
			if strings.Contains(s, "\r") || strings.HasPrefix(s, "\n") || strings.HasSuffix(s, "\n") {
				t.Fatalf("%s is not normalised: %q", id, s)
			}
		}
	})
}
