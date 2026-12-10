package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/ungerts/adr-instructions/internal/instructions"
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
		"unknown target":       "targets: [cursor]\n",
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
