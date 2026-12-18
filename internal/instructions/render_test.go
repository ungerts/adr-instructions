package instructions

import (
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ungerts/adr-instructions/internal/madr"
)

var update = flag.Bool("update", false, "update golden files")

func golden(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", name)
	if *update {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading golden file (run with -update to create): %v", err)
	}
	if got != string(want) {
		t.Errorf("output differs from %s:\n--- got ---\n%s\n--- want ---\n%s", path, got, want)
	}
}

var sampleADRs = []madr.ADR{
	{
		Title:          "Use PostgreSQL",
		Status:         madr.ParseStatus("accepted"),
		Source:         "docs/decisions/0001-use-postgresql.md",
		Date:           "2026-01-01",
		DecisionMakers: []string{"Architecture Team"},
		Decision:       "Chosen option: PostgreSQL.",
		Consequences:   "- Database migrations must be version controlled.\n- Integration tests must use PostgreSQL.",
		Confirmation:   "Database integration tests verify persistence behavior.",
	},
	{
		Title:    "Version REST APIs",
		Status:   madr.ParseStatus(""),
		Source:   "docs/decisions/api/0002-version-rest-apis.md",
		Decision: "Use path-based versioning:\n\n```text\n/api/v1/orders\n```",
	},
}

func TestMarkdownGolden(t *testing.T) {
	golden(t, "single.md", Markdown(sampleADRs[:1], RenderOptions{}))
	golden(t, "multiple.md", Markdown(sampleADRs, RenderOptions{}))
	golden(t, "empty.md", Markdown(nil, RenderOptions{}))

	withStatus := append([]madr.ADR{}, sampleADRs...)
	withStatus = append(withStatus, madr.ADR{
		Title: "Use Kafka", Status: madr.ParseStatus("superseded by ADR-0009"), Source: "docs/decisions/0003-kafka.md", Decision: "Kafka.",
	})
	golden(t, "non-accepted.md", Markdown(withStatus, RenderOptions{ShowAllStatuses: true}))
	golden(t, "maven-non-accepted.md", Markdown(withStatus, RenderOptions{ShowAllStatuses: true, Style: StyleMaven}))
	golden(t, "maven-multiple.md", Markdown(sampleADRs, RenderOptions{Style: StyleMaven}))
	golden(t, "maven-empty.md", Markdown(nil, RenderOptions{Style: StyleMaven}))
}

func TestMarkdownMetadata(t *testing.T) {
	adr := madr.ADR{Title: "T", Source: "a.md", Status: madr.ParseStatus("accepted"), Decision: "d",
		Date: "2026-01-01", DecisionMakers: []string{"Alice", "Bob `B`"}}
	without := ADRMarkdown(adr, RenderOptions{})
	if strings.Contains(without, "Date:") || strings.Contains(without, "Decision makers:") {
		t.Errorf("metadata rendered without option:\n%s", without)
	}
	got := ADRMarkdown(adr, RenderOptions{ShowMetadata: true})
	want := "### T\n\nSource: `a.md`\nDate: `2026-01-01`\nDecision makers: `Alice`, `` Bob `B` ``\n\n#### Decision\n\nd\n"
	if got != want {
		t.Errorf("got %q\nwant %q", got, want)
	}
}

func TestParseStyle(t *testing.T) {
	if s, err := ParseStyle(" Maven "); err != nil || s != StyleMaven {
		t.Errorf("got %v, %v", s, err)
	}
	if s, err := ParseStyle("default"); err != nil || s != StyleDefault {
		t.Errorf("got %v, %v", s, err)
	}
	if _, err := ParseStyle("gradle"); err == nil {
		t.Error("accepted unknown style")
	}
}

func TestMarkdownIsDeterministicAndLF(t *testing.T) {
	a := Markdown(sampleADRs, RenderOptions{})
	b := Markdown(sampleADRs, RenderOptions{})
	if a != b {
		t.Fatal("rendering is not deterministic")
	}
	if strings.Contains(a, "\r") || !strings.HasSuffix(a, "\n") || strings.HasSuffix(a, "\n\n") {
		t.Errorf("unexpected line endings: %q", a)
	}
}

func TestMarkdownOmitsEmptySections(t *testing.T) {
	out := Markdown(sampleADRs[1:], RenderOptions{})
	if strings.Contains(out, "#### Consequences") || strings.Contains(out, "#### Confirmation") {
		t.Errorf("empty sections rendered:\n%s", out)
	}
}

func TestMarkdownShowsNonAcceptedStatusEvenWithoutOption(t *testing.T) {
	adr := madr.ADR{Title: "P", Status: madr.ParseStatus("proposed"), Source: "p.md", Decision: "d"}
	if out := ADRMarkdown(adr, RenderOptions{}); !strings.Contains(out, "Status: `proposed`") {
		t.Errorf("status not visible:\n%s", out)
	}
	adr.Status = madr.ParseStatus("accepted")
	if out := ADRMarkdown(adr, RenderOptions{}); strings.Contains(out, "Status:") {
		t.Errorf("accepted status rendered without option:\n%s", out)
	}
}

func TestCodeSpan(t *testing.T) {
	tests := map[string]string{
		"docs/a.md":     "`docs/a.md`",
		"a`b.md":        "``a`b.md``",
		"a``b":          "```a``b```",
		"`start.md":     "`` `start.md ``",
		"*not-emph*.md": "`*not-emph*.md`",
	}
	for in, want := range tests {
		if got := codeSpan(in); got != want {
			t.Errorf("codeSpan(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestJSON(t *testing.T) {
	data, err := DecisionJSONBytes(&sampleADRs[1])
	if err != nil {
		t.Fatal(err)
	}
	golden(t, "decision.json", string(data))

	var decoded map[string]any
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"title", "status", "source", "date", "decisionMakers", "decision", "consequences", "confirmation"} {
		if _, ok := decoded[key]; !ok {
			t.Errorf("missing key %q", key)
		}
	}

	null, err := DecisionJSONBytes(nil)
	if err != nil || string(null) != "null\n" {
		t.Errorf("excluded ADR: %q, %v", null, err)
	}

	coll, err := CollectionJSONBytes(sampleADRs)
	if err != nil {
		t.Fatal(err)
	}
	golden(t, "collection.json", string(coll))

	empty, err := CollectionJSONBytes(nil)
	if err != nil || string(empty) != "{\n  \"decisions\": []\n}\n" {
		t.Errorf("empty collection: %q, %v", empty, err)
	}
}

func TestTargets(t *testing.T) {
	got, err := ResolveTargets([]string{"agents-md", "Claude-Code", "agents-md"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].ID != "agents-md" || got[1].ID != "claude-code" || got[1].LineLimit != 200 {
		t.Errorf("got %+v", got)
	}
	if _, err := ResolveTargets([]string{"windsurf"}, nil); err == nil {
		t.Error("expected error for unknown target")
	}
	if c, _ := LookupTarget(DefaultTargetID, nil); c.Path != ".github/copilot-instructions.md" || c.LineLimit != 1000 {
		t.Errorf("default target = %+v", c)
	}
}

func TestNewTargetsAndCustomTargets(t *testing.T) {
	cursor, err := LookupTarget("cursor", nil)
	if err != nil || cursor.Path != ".cursor/rules/adr-instructions.mdc" || !strings.HasPrefix(cursor.NewFilePrefix, "---\n") {
		t.Errorf("cursor = %+v, %v", cursor, err)
	}
	if g, err := LookupTarget("gemini-cli", nil); err != nil || g.Path != "GEMINI.md" {
		t.Errorf("gemini = %+v, %v", g, err)
	}
	custom := []Target{{ID: "my-agent", Path: "docs/AGENT.md", LineLimit: 50}}
	if err := ValidateCustomTargets(custom); err != nil {
		t.Fatal(err)
	}
	got, err := ResolveTargets([]string{"my-agent", "agents-md"}, custom)
	if err != nil || len(got) != 2 || got[0] != custom[0] {
		t.Errorf("got %+v, %v", got, err)
	}
	for _, bad := range [][]Target{
		{{ID: "agents-md", Path: "x.md"}},
		{{ID: "My_Agent", Path: "x.md"}},
		{{ID: "a", Path: "x.md"}, {ID: "a", Path: "y.md"}},
		{{ID: "a", Path: ""}},
		{{ID: "a", Path: "/abs.md"}},
		{{ID: "a", Path: `dir\x.md`}},
		{{ID: "a", Path: "C:/x.md"}},
		{{ID: "a", Path: "x.md", LineLimit: -1}},
	} {
		if ValidateCustomTargets(bad) == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
}

func TestLineCount(t *testing.T) {
	for in, want := range map[string]int{"": 0, "a": 1, "a\n": 1, "a\nb": 2, "a\n\n": 2} {
		if got := LineCount(in); got != want {
			t.Errorf("LineCount(%q) = %d, want %d", in, got, want)
		}
	}
}
