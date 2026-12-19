package instructions

import (
	"encoding/json"
	"reflect"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/ungerts/adr-instructions/internal/madr"
)

// assertSameData fails unless the YAML conversion of data decodes to the same
// value as data itself.
func assertSameData(t *testing.T, data []byte) []byte {
	t.Helper()
	out, err := JSONToYAML(data)
	if err != nil {
		t.Fatalf("JSONToYAML: %v", err)
	}
	var fromJSON, fromYAML any
	if err := json.Unmarshal(data, &fromJSON); err != nil {
		t.Fatal(err)
	}
	if err := yaml.Unmarshal(out, &fromYAML); err != nil {
		t.Fatalf("invalid YAML: %v\n%s", err, out)
	}
	if !reflect.DeepEqual(fromJSON, fromYAML) {
		t.Fatalf("YAML and JSON differ:\n%#v\n%#v\n%s", fromJSON, fromYAML, out)
	}
	return out
}

func TestYAMLGolden(t *testing.T) {
	d := madr.Document{
		ADR: madr.ADR{Title: "Use \"X\": yes", Source: "a.md", Date: "2026-01-01", Status: madr.ParseStatus("accepted"),
			DecisionMakers: []string{"no"}, Decision: "Chosen option: X.\n\n    code\n- a: b", Confirmation: "hidden"},
		Sections: map[madr.SectionID]string{madr.SectionPatterns: "- ü 日本"},
	}
	data, err := ViewCollectionJSONBytes([]madr.Document{d}, View{ID: "v", Include: []madr.SectionID{madr.SectionPatterns}})
	if err != nil {
		t.Fatal(err)
	}
	const want = `decisions:
  - title: "Use \"X\": yes"
    status: "accepted"
    source: "a.md"
    date: "2026-01-01"
    decisionMakers:
      - "no"
    view: "v"
    selectedSections:
      - "decision"
      - "consequences"
      - "constraints"
      - "patterns"
    decision: |-
      Chosen option: X.

          code
      - a: b
    consequences: ""
    confirmation: ""
    sections:
      constraints: ""
      patterns: "- ü 日本"
`
	if got := string(assertSameData(t, data)); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestYAMLEmptyResults(t *testing.T) {
	one, _ := ViewDecisionJSONBytes(nil, LegacyView())
	if got := string(assertSameData(t, one)); got != "null\n" {
		t.Errorf("excluded ADR: %q", got)
	}
	none, _ := ViewCollectionJSONBytes(nil, LegacyView())
	if got := string(assertSameData(t, none)); got != "decisions: []\n" {
		t.Errorf("empty collection: %q", got)
	}
}

func FuzzYAMLString(f *testing.F) {
	for _, s := range []string{"", "a\nb", "\n a\nb\n\n", "  x\n\ty ", "a \nb", "a\u2028b\nc", "a\u0085\nb", "\r\n", "# x\n---\n...", "\x00\x1b\n", "\ufeff\n", "null", "😀\n"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		data, err := encode(map[string]any{"decisions": []any{map[string]any{"sections": map[string]string{"x": s}, "list": []string{s}}}})
		if err != nil {
			t.Fatal(err)
		}
		assertSameData(t, data)
	})
}
