package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/ungerts/adr-instructions/internal/instructions"
	"github.com/ungerts/adr-instructions/internal/madr"
)

func TestParseFullConfiguration(t *testing.T) {
	f, err := Parse([]byte(`
source: docs/adr
targets:
  - agents-md
  - claude-code
acceptedStatuses: [accepted, approved]
include: ["**/*.md"]
exclude: ["**/template.md"]
includeNonAccepted: true
failOnWarnings: true
allowEmpty: true
initializeManagedSection: true
overwriteExistingFile: false
writeMode: replace-file
`))
	if err != nil {
		t.Fatal(err)
	}
	got := f.Resolve()
	want := Settings{
		Source:                   "docs/adr",
		Targets:                  []string{"agents-md", "claude-code"},
		AcceptedStatuses:         []string{"accepted", "approved"},
		InputFormats:             []madr.Format{madr.FormatMADR},
		Include:                  []string{"**/*.md"},
		Exclude:                  []string{"**/template.md"},
		IncludeNonAccepted:       true,
		FailOnWarnings:           true,
		AllowEmpty:               true,
		InitializeManagedSection: true,
		WriteMode:                instructions.ReplaceFile,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

func TestEmptyConfigurationUsesDefaults(t *testing.T) {
	for _, data := range []string{"", "# comment only\n"} {
		f, err := Parse([]byte(data))
		if err != nil {
			t.Fatal(err)
		}
		if got := f.Resolve(); !reflect.DeepEqual(got, Defaults()) {
			t.Errorf("got %+v", got)
		}
	}
}

func TestParseRejectsInvalidConfiguration(t *testing.T) {
	tests := map[string]string{
		"unknown key":          "sources: x\n",
		"wrong type":           "failOnWarnings: maybe\n",
		"empty targets":        "targets: []\n",
		"unknown target":       "targets: [windsurf]\n",
		"empty source":         "source: ''\n",
		"stdin source":         "source: '-'\n",
		"empty status":         "acceptedStatuses: ['']\n",
		"empty status list":    "acceptedStatuses: []\n",
		"empty include list":   "include: []\n",
		"invalid pattern":      "exclude: ['[']\n",
		"invalid write mode":   "writeMode: append\n",
		"multiple documents":   "source: a\n---\nsource: b\n",
		"malformed yaml":       "source: [\n",
		"not a mapping":        "- a\n",
		"backslash in pattern": "include: ['docs\\*.md']\n",
	}
	for name, data := range tests {
		if _, err := Parse([]byte(data)); err == nil {
			t.Errorf("%s: accepted %q", name, data)
		}
	}
}

func TestExplicitFalseOverridesDefault(t *testing.T) {
	f, err := Parse([]byte("failOnWarnings: false\nallowEmpty: true\n"))
	if err != nil {
		t.Fatal(err)
	}
	if f.FailOnWarnings == nil || *f.FailOnWarnings {
		t.Errorf("explicit false not retained: %v", f.FailOnWarnings)
	}
}

func TestLoad(t *testing.T) {
	root := t.TempDir()
	if _, found, err := Load(root, ""); found || err != nil {
		t.Errorf("absent default config: found=%v err=%v", found, err)
	}
	if _, _, err := Load(root, "custom.yaml"); err == nil {
		t.Error("missing explicit config accepted")
	}
	if err := os.WriteFile(filepath.Join(root, DefaultFileName), []byte("source: adr\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	f, found, err := Load(root, "")
	if err != nil || !found || f.Resolve().Source != "adr" {
		t.Errorf("default config: %+v %v %v", f, found, err)
	}
	if err := os.WriteFile(filepath.Join(root, "custom.yaml"), []byte("bogus: 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Load(root, "custom.yaml"); err == nil || !strings.Contains(err.Error(), "custom.yaml") {
		t.Errorf("invalid explicit config: %v", err)
	}
}

func TestParseNewKeys(t *testing.T) {
	f, err := Parse([]byte(`
compatibility: maven
showMetadata: true
customTargets:
  - id: my-agent
    path: docs/AGENT.md
    lineLimit: 300
targets: [my-agent, cursor]
sections:
  decisionOutcome: ["Decision Outcome", "Entscheidung"]
  consequences: ["Konsequenzen"]
`))
	if err != nil {
		t.Fatal(err)
	}
	s := f.Resolve()
	if s.Style != instructions.StyleMaven || !s.ShowMetadata {
		t.Errorf("style/metadata: %+v", s)
	}
	if !reflect.DeepEqual(s.CustomTargets, []instructions.Target{{ID: "my-agent", Path: "docs/AGENT.md", LineLimit: 300}}) {
		t.Errorf("custom targets: %+v", s.CustomTargets)
	}
	if !reflect.DeepEqual(s.Sections.DecisionOutcome, []string{"Decision Outcome", "Entscheidung"}) ||
		!reflect.DeepEqual(s.Sections.Consequences, []string{"Konsequenzen"}) || s.Sections.Confirmation != nil {
		t.Errorf("sections: %+v", s.Sections)
	}
}

func TestParseChosenOption(t *testing.T) {
	for data, want := range map[string][]string{
		"sections: {consequences: [K]}\n":                   nil,
		"sections: {chosenOption: []}\n":                    {},
		"sections: {chosenOption: [\"Gewählte Option\"]}\n": {"Gewählte Option"},
	} {
		f, err := Parse([]byte(data))
		if err != nil {
			t.Fatalf("%q: %v", data, err)
		}
		got := f.Resolve().Sections.ChosenOption
		if !reflect.DeepEqual(got, want) || (got == nil) != (want == nil) {
			t.Errorf("%q: got %#v, want %#v", data, got, want)
		}
	}
}

func TestParseSubsectionSettings(t *testing.T) {
	f, err := Parse([]byte("sections: {consequenceParts: [], decisionOutcomeSubsections: include}\n"))
	if err != nil {
		t.Fatal(err)
	}
	o := f.Resolve().Sections
	if o.ConsequenceParts == nil || len(o.ConsequenceParts) != 0 || o.Subsections != madr.SubsectionsInclude {
		t.Errorf("sections: %+v", o)
	}
	f, err = Parse([]byte("sections: {consequences: [Positive Consequences]}\n"))
	if err != nil {
		t.Fatalf("a default part name configured as consequences: %v", err)
	}
	if o := f.Resolve().Sections; o.ConsequenceParts != nil || o.Subsections != madr.SubsectionsIgnore {
		t.Errorf("defaults: %+v", o)
	}
}

func TestParseRejectsInvalidNewKeys(t *testing.T) {
	tests := map[string]string{
		"unknown compatibility":      "compatibility: gradle\n",
		"custom target clashes":      "customTargets: [{id: agents-md, path: x.md}]\n",
		"custom target unknown key":  "customTargets: [{id: a, path: x.md, prefix: y}]\n",
		"custom target without path": "customTargets: [{id: a}]\n",
		"undefined target":           "targets: [my-agent]\n",
		"empty section list":         "sections: {consequences: []}\n",
		"empty section name":         "sections: {consequences: ['']}\n",
		"section name used twice":    "sections: {consequences: [Confirmation]}\n",
		"unknown section key":        "sections: {rationale: [x]}\n",
		"empty chosen-option prefix": "sections: {chosenOption: [' ']}\n",
		"show metadata wrong type":   "showMetadata: sometimes\n",
		"unknown subsection mode":    "sections: {decisionOutcomeSubsections: merge}\n",
		"part used twice":            "sections: {consequenceParts: [Pros, pros]}\n",
		"part named like a section":  "sections: {consequenceParts: [Confirmation]}\n",
	}
	for name, data := range tests {
		if _, err := Parse([]byte(data)); err == nil {
			t.Errorf("%s: accepted %q", name, data)
		}
	}
}

const viewsConfig = `
defaultView: planning
views:
  planning:
    description: Architecture context for planning agents
    includeSections: [context, decisionDrivers, consideredOptions, confirmation]
  review:
    includeSections: [antiPatterns, confirmation]
  minimal:
    includeSections: []
customTargets:
  - id: review-context
    path: docs/agent-context/review.md
targetViews:
  agents-md: legacy
  review-context: review
targets: [agents-md, review-context]
sections:
  constraints: [Constraints, Randbedingungen]
`

func TestParseViews(t *testing.T) {
	f, err := Parse([]byte(viewsConfig))
	if err != nil {
		t.Fatal(err)
	}
	s := f.Resolve()
	if s.DefaultView != "planning" || len(s.Views) != 3 {
		t.Fatalf("got %+v", s)
	}
	want := instructions.View{ID: "planning", Description: "Architecture context for planning agents",
		Include: []madr.SectionID{"context", "decisionDrivers", "consideredOptions", "confirmation"}}
	if !reflect.DeepEqual(s.Views["planning"], want) {
		t.Errorf("planning = %+v", s.Views["planning"])
	}
	if v := s.Views["minimal"]; v.Include == nil || len(v.Include) != 0 {
		t.Errorf("explicit empty selection = %#v", v.Include)
	}
	if !reflect.DeepEqual(s.TargetViews, map[string]string{"agents-md": "legacy", "review-context": "review"}) {
		t.Errorf("targetViews = %v", s.TargetViews)
	}
	if !reflect.DeepEqual(s.Sections.Additional, map[madr.SectionID][]string{"constraints": {"Constraints", "Randbedingungen"}}) {
		t.Errorf("section aliases = %v", s.Sections.Additional)
	}
}

func TestParseRejectsInvalidViews(t *testing.T) {
	tests := map[string]string{
		"redefine legacy":         "views: {legacy: {includeSections: []}}\n",
		"invalid view id":         "views: {Review: {includeSections: []}}\n",
		"invalid view id symbol":  "views: {review_1: {includeSections: []}}\n",
		"missing includeSections": "views: {review: {description: x}}\n",
		"null includeSections":    "views: {review: {includeSections: }}\n",
		"unknown section":         "views: {review: {includeSections: [rationale]}}\n",
		"section wrong case":      "views: {review: {includeSections: [AntiPatterns]}}\n",
		"duplicate section":       "views: {review: {includeSections: [confirmation, confirmation]}}\n",
		"unknown view key":        "views: {review: {includeSections: [], extends: legacy}}\n",
		"views wrong type":        "views: [review]\n",
		"sections wrong type":     "views: {review: {includeSections: confirmation}}\n",
		"description wrong type":  "views: {review: {description: [a], includeSections: []}}\n",
		"duplicate view":          "views:\n  review: {includeSections: []}\n  review: {includeSections: []}\n",
		"unknown default view":    "defaultView: review\n",
		"default view wrong type": "defaultView: [legacy]\n",
		"unknown bound view":      "targetViews: {agents-md: review}\n",
		"unknown bound target":    "targetViews: {my-agent: legacy}\n",
		"upper-case bound target": "targetViews: {AGENTS-MD: legacy}\n",
		"targetViews wrong type":  "targetViews: [agents-md]\n",
		"empty additional names":  "sections: {patterns: []}\n",
		"additional names clash":  "sections: {patterns: [Consequences]}\n",
	}
	for name, data := range tests {
		if _, err := Parse([]byte(data)); err == nil {
			t.Errorf("%s: accepted %q", name, data)
		}
	}
}

func TestParseViewDescriptions(t *testing.T) {
	for data, want := range map[string]string{
		"views: {v: {includeSections: []}}\n":                                           "",
		"views: {v: {description: \"\", includeSections: []}}\n":                        "",
		"views:\n  v:\n    description: >\n      a\n      b\n    includeSections: []\n": "a b\n",
		"views:\n  v:\n    description: |\n      a\n      b\n    includeSections: []\n": "a\nb\n",
	} {
		f, err := Parse([]byte(data))
		if err != nil {
			t.Errorf("%q: %v", data, err)
			continue
		}
		if got := f.Resolve().Views["v"].Description; got != want {
			t.Errorf("%q: description = %q, want %q", data, got, want)
		}
	}
}

func TestViewsAreOptional(t *testing.T) {
	f, err := Parse([]byte("targets: [agents-md]\n"))
	if err != nil {
		t.Fatal(err)
	}
	s := f.Resolve()
	if s.DefaultView != "" || s.Views != nil || s.TargetViews != nil {
		t.Errorf("got %+v", s)
	}
	if _, err := Parse([]byte("defaultView: legacy\ntargetViews: {agents-md: legacy}\n")); err != nil {
		t.Errorf("legacy is always available: %v", err)
	}
}

func TestInputFormats(t *testing.T) {
	resolve := func(src string) Settings {
		t.Helper()
		f, err := Parse([]byte(src))
		if err != nil {
			t.Fatalf("%q: %v", src, err)
		}
		return f.Resolve()
	}
	yadr := resolve("inputFormats: [yadr]")
	if !reflect.DeepEqual(yadr.Include, []string{"**/*.yaml", "**/*.yml"}) {
		t.Errorf("yadr include: %q", yadr.Include)
	}
	// The order of the list has no effect.
	if a, b := resolve("inputFormats: [yadr, madr]"), resolve("inputFormats: [madr, yadr]"); !reflect.DeepEqual(a, b) {
		t.Errorf("order matters:\n%+v\n%+v", a, b)
	}
	if s := resolve("inputFormats: [yadr]\ninclude: [\"a/*.yaml\"]\nexclude: []"); !reflect.DeepEqual(s.Include, []string{"a/*.yaml"}) || len(s.Exclude) != 0 {
		t.Errorf("configured patterns replaced: %q %q", s.Include, s.Exclude)
	}
	if !reflect.DeepEqual(resolve("inputFormats: [madr]"), Defaults()) {
		t.Error("madr is not the default")
	}
	for _, src := range []string{"inputFormats: []", "inputFormats: [json]", "inputFormats: [yadr, yadr]", "inputFormats: [YADR]", "inputFormats: yadr"} {
		if _, err := Parse([]byte(src)); err == nil {
			t.Errorf("%q accepted", src)
		}
	}
}
