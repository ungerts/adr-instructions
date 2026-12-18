package instructions

import (
	"bytes"
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/ungerts/adr-instructions/internal/madr"
)

const viewADR = `---
status: accepted
date: 2026-01-01
decision-makers: Architecture Team
---

# Use PostgreSQL

## Context and Problem Statement

CONTEXT-TEXT

## Decision Drivers

DRIVERS-TEXT

## Considered Options

- PostgreSQL
- OPTION-MYSQL

## Decision Outcome

Chosen option: PostgreSQL.

### Consequences

- Database migrations must be version controlled.

### Confirmation

Database integration tests verify persistence behavior.

## Pros and Cons of the Options

PROSCONS-TEXT

## Constraints

- Production schema changes must use migrations.

## Anti-Patterns

- Manual production schema changes.

## Patterns

PATTERNS-TEXT

## Agent Guidance

GUIDANCE-TEXT

## More Information

MOREINFO-TEXT
`

func parseDoc(t *testing.T, source, doc string) madr.Document {
	t.Helper()
	d, diags := madr.ParseDocument(source, []byte(doc), madr.Options{})
	if madr.HasErrors(diags) {
		t.Fatalf("parse: %v", diags)
	}
	return d
}

var (
	reviewView = View{ID: "review", Include: []madr.SectionID{madr.SectionAntiPatterns, madr.SectionConfirmation, madr.SectionImplementationReferences}}
	planView   = View{ID: "planning", Include: []madr.SectionID{madr.SectionContext, madr.SectionDecisionDrivers, madr.SectionConsideredOptions, madr.SectionProsAndCons, madr.SectionMoreInformation}}
)

func TestViewSelection(t *testing.T) {
	tests := []struct {
		view View
		want []madr.SectionID
	}{
		{View{}, madr.LegacySelection},
		{LegacyView(), madr.LegacySelection},
		{View{ID: "empty", Include: []madr.SectionID{}}, []madr.SectionID{"decision", "consequences", "constraints"}},
		{reviewView, []madr.SectionID{"decision", "consequences", "constraints", "antiPatterns", "confirmation", "implementationReferences"}},
		{View{ID: "dup", Include: []madr.SectionID{"patterns", "decision", "constraints", "context"}}, []madr.SectionID{"decision", "consequences", "constraints", "patterns", "context"}},
	}
	for _, tt := range tests {
		if got := tt.view.Selection(); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: got %v, want %v", tt.view.Name(), got, tt.want)
		}
	}
}

func TestLookupView(t *testing.T) {
	views := map[string]View{"review": reviewView}
	if v, err := LookupView("legacy", views); err != nil || !v.IsLegacy() {
		t.Errorf("legacy: %v %v", v, err)
	}
	if v, err := LookupView("review", views); err != nil || v.ID != "review" {
		t.Errorf("review: %v %v", v, err)
	}
	if _, err := LookupView("Review", views); err == nil {
		t.Error("view ids are case-sensitive")
	}
	if got := ViewIDs(map[string]View{"b": {}, "a": {}}); !reflect.DeepEqual(got, []string{"legacy", "a", "b"}) {
		t.Errorf("ViewIDs = %v", got)
	}
	for _, bad := range []string{"", "Review", "1st", "a_b", "a b", "-a"} {
		if ValidateViewID(bad) == nil {
			t.Errorf("view id %q accepted", bad)
		}
	}
}

func TestLegacyViewRendersExactlyLikeLegacyFunctions(t *testing.T) {
	docs := []madr.Document{parseDoc(t, "a.md", viewADR), parseDoc(t, "b.md", strings.Replace(viewADR, "status: accepted", "status: proposed", 1))}
	adrs := []madr.ADR{docs[0].ADR, docs[1].ADR}
	for _, opts := range []RenderOptions{{}, {ShowAllStatuses: true, ShowMetadata: true}, {Style: StyleMaven}, {Style: StyleMaven, ShowAllStatuses: true}} {
		for _, v := range []View{{}, LegacyView()} {
			if ViewMarkdown(docs, v, opts) != Markdown(adrs, opts) {
				t.Errorf("ViewMarkdown(legacy) differs for %+v", opts)
			}
			if ViewADRMarkdown(docs[0], v, opts) != ADRMarkdown(adrs[0], opts) {
				t.Errorf("ViewADRMarkdown(legacy) differs for %+v", opts)
			}
		}
	}
	a, _ := ViewCollectionJSONBytes(docs, LegacyView())
	b, _ := CollectionJSONBytes(adrs)
	c, _ := ViewDecisionJSONBytes(&docs[0], LegacyView())
	d, _ := DecisionJSONBytes(&adrs[0])
	if !bytes.Equal(a, b) || !bytes.Equal(c, d) {
		t.Error("legacy JSON differs")
	}
}

func TestViewGolden(t *testing.T) {
	doc := parseDoc(t, "docs/decisions/0001-use-postgresql.md", viewADR)
	proposed := parseDoc(t, "docs/decisions/0002-use-kafka.md", "---\nstatus: proposed\n---\n\n# Use Kafka\n\n## Decision Outcome\n\nChosen option: Kafka.\n\n## Considered Options\n\n- Kafka\n- RabbitMQ\n")
	golden(t, "view-review.md", ViewMarkdown([]madr.Document{doc}, reviewView, RenderOptions{}))
	golden(t, "view-planning.md", ViewMarkdown([]madr.Document{doc, proposed}, planView, RenderOptions{ShowAllStatuses: true, ShowMetadata: true}))
	golden(t, "view-empty.md", ViewMarkdown(nil, reviewView, RenderOptions{}))
	data, err := ViewDecisionJSONBytes(&doc, reviewView)
	if err != nil {
		t.Fatal(err)
	}
	golden(t, "view-review.json", string(data))
	data, err = ViewCollectionJSONBytes(nil, reviewView)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "{\n  \"decisions\": []\n}\n" {
		t.Errorf("empty collection: %s", data)
	}
}

func TestNamedViewMavenStyleFallsBackToDefault(t *testing.T) {
	doc := parseDoc(t, "a.md", viewADR)
	if ViewMarkdown([]madr.Document{doc}, reviewView, RenderOptions{Style: StyleMaven}) != ViewMarkdown([]madr.Document{doc}, reviewView, RenderOptions{}) {
		t.Error("named views must not render the Maven format")
	}
}

// markers maps each section to a token that occurs only in that section of
// viewADR.
var markers = map[madr.SectionID]string{
	madr.SectionContext:           "CONTEXT-TEXT",
	madr.SectionDecisionDrivers:   "DRIVERS-TEXT",
	madr.SectionConsideredOptions: "OPTION-MYSQL",
	madr.SectionConfirmation:      "Database integration tests verify",
	madr.SectionProsAndCons:       "PROSCONS-TEXT",
	madr.SectionPatterns:          "PATTERNS-TEXT",
	madr.SectionAgentGuidance:     "GUIDANCE-TEXT",
	madr.SectionMoreInformation:   "MOREINFO-TEXT",
	madr.SectionAntiPatterns:      "Manual production schema changes",
	madr.SectionConstraints:       "Production schema changes must use migrations",
	madr.SectionDecision:          "Chosen option: PostgreSQL.",
	madr.SectionConsequences:      "Database migrations must be version controlled",
}

func TestNoLeakageAndMarkdownJSONEquivalence(t *testing.T) {
	doc := parseDoc(t, "a.md", viewADR)
	views := []View{
		reviewView, planView,
		{ID: "empty", Include: []madr.SectionID{}},
		{ID: "all", Include: madr.SectionIDs()},
		{ID: "verification", Include: []madr.SectionID{madr.SectionConfirmation, madr.SectionImplementationReferences}},
	}
	for _, v := range views {
		sel := v.Selection()
		md := ViewADRMarkdown(doc, v, RenderOptions{})
		data, err := ViewDecisionJSONBytes(&doc, v)
		if err != nil {
			t.Fatal(err)
		}
		js := string(data)
		for id, token := range markers {
			selected := slices.Contains(sel, id)
			if strings.Contains(md, token) != selected {
				t.Errorf("%s: Markdown contains %s = %v, selected = %v", v.ID, id, !selected, selected)
			}
			if strings.Contains(js, token) != selected {
				t.Errorf("%s: JSON contains %s = %v, selected = %v", v.ID, id, !selected, selected)
			}
		}

		var j map[string]any
		if err := json.Unmarshal(data, &j); err != nil {
			t.Fatal(err)
		}
		sections := j["sections"].(map[string]any)
		for _, s := range Project(doc, v).Sections {
			var value string
			if madr.IsCore(s.ID) {
				value = j[string(s.ID)].(string)
				if _, dup := sections[string(s.ID)]; dup {
					t.Errorf("%s: %s duplicated in sections", v.ID, s.ID)
				}
			} else {
				value = sections[string(s.ID)].(string)
			}
			if value != s.Content {
				t.Errorf("%s: JSON %s = %q, want %q", v.ID, s.ID, value, s.Content)
			}
			if s.Content != "" && !strings.Contains(md, "\n\n"+s.Content+"\n") {
				t.Errorf("%s: Markdown lacks verbatim %s", v.ID, s.ID)
			}
		}
		if !slices.Contains(sel, madr.SectionConfirmation) && j["confirmation"] != "" {
			t.Errorf("%s: unselected confirmation leaked: %v", v.ID, j["confirmation"])
		}
	}
}

func TestSelectedButAbsentSections(t *testing.T) {
	doc := parseDoc(t, "a.md", "# T\n\n## Decision Outcome\n\nChosen option: X.\n")
	data, _ := ViewDecisionJSONBytes(&doc, reviewView)
	var j struct {
		SelectedSections []string          `json:"selectedSections"`
		Sections         map[string]string `json:"sections"`
	}
	if err := json.Unmarshal(data, &j); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"constraints": "", "antiPatterns": "", "implementationReferences": ""}
	if !reflect.DeepEqual(j.Sections, want) || len(j.SelectedSections) != 6 {
		t.Errorf("got %s", data)
	}
	md := ViewADRMarkdown(doc, reviewView, RenderOptions{})
	if strings.Contains(md, "#### Constraints") || strings.Contains(md, "#### Anti-Patterns") {
		t.Errorf("empty sections rendered:\n%s", md)
	}
}

func TestBackgroundSectionsAreMarked(t *testing.T) {
	md := ViewADRMarkdown(parseDoc(t, "a.md", viewADR), planView, RenderOptions{})
	for _, h := range []string{
		"#### Context and Problem Statement (background)",
		"#### Considered Options (background, not approved)",
		"#### Pros and Cons of the Options (background, not approved)",
		"#### More Information (background)",
	} {
		if !strings.Contains(md, "\n"+h+"\n") {
			t.Errorf("missing heading %q", h)
		}
	}
}

func TestNonAcceptedStatusIsShownInNamedViews(t *testing.T) {
	doc := parseDoc(t, "a.md", strings.Replace(viewADR, "status: accepted", "status: proposed", 1))
	md := ViewMarkdown([]madr.Document{doc}, reviewView, RenderOptions{ShowAllStatuses: true})
	if !strings.Contains(md, "Status: `proposed`") || !strings.Contains(md, "not in force") {
		t.Errorf("status not shown:\n%s", md)
	}
}

func TestCheckProjection(t *testing.T) {
	doc := parseDoc(t, "a.md", strings.Replace(viewADR, "PATTERNS-TEXT", "x "+EndMarker, 1))
	if got := CheckProjection(doc, LegacyView()); len(got) != 0 {
		t.Errorf("legacy view reports unselected marker: %v", got)
	}
	if got := CheckProjection(doc, reviewView); len(got) != 0 {
		t.Errorf("review view reports unselected marker: %v", got)
	}
	got := CheckProjection(doc, View{ID: "impl", Include: []madr.SectionID{madr.SectionPatterns}})
	if len(got) != 1 || got[0].Code != "managed-marker-in-content" {
		t.Errorf("got %v", got)
	}
	// Legacy view equals CheckContent.
	legacy := parseDoc(t, "a.md", strings.Replace(viewADR, "Chosen option: PostgreSQL.", "Chosen option: "+StartMarker, 1))
	if !reflect.DeepEqual(CheckProjection(legacy, LegacyView()), CheckContent(legacy.ADR)) {
		t.Error("legacy CheckProjection differs from CheckContent")
	}
}

func TestRenderingIsDeterministic(t *testing.T) {
	doc := parseDoc(t, "a.md", viewADR)
	all := View{ID: "all", Include: madr.SectionIDs()}
	first, _ := ViewDecisionJSONBytes(&doc, all)
	md := ViewMarkdown([]madr.Document{doc}, all, RenderOptions{})
	for range 20 {
		again := parseDoc(t, "a.md", viewADR)
		if data, _ := ViewDecisionJSONBytes(&again, all); !bytes.Equal(data, first) {
			t.Fatal("JSON differs between runs")
		}
		if ViewMarkdown([]madr.Document{again}, all, RenderOptions{}) != md {
			t.Fatal("Markdown differs between runs")
		}
	}
}

func FuzzViewProjection(f *testing.F) {
	f.Add([]byte(viewADR))
	f.Add([]byte("# T\n\n## Decision Outcome\n\nX\n\n## Patterns\n\n```\n## Constraints\n```\n"))
	all := View{ID: "all", Include: madr.SectionIDs()}
	f.Fuzz(func(t *testing.T, data []byte) {
		d, diags := madr.ParseDocument("f.md", data, madr.Options{})
		if madr.HasErrors(diags) {
			return
		}
		for _, v := range []View{LegacyView(), reviewView, all} {
			md := ViewMarkdown([]madr.Document{d}, v, RenderOptions{})
			if md != ViewMarkdown([]madr.Document{d}, v, RenderOptions{}) || !strings.HasSuffix(md, "\n") {
				t.Fatal("non-deterministic or unterminated Markdown")
			}
			out, err := ViewDecisionJSONBytes(&d, v)
			if err != nil || !json.Valid(out) {
				t.Fatalf("invalid JSON: %v", err)
			}
			_ = CheckProjection(d, v)
		}
	})
}
