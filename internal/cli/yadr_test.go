package cli

import (
	"encoding/json"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

const yadrADR = `metadata:
  status: accepted
title: Use an outbox
decision-outcome:
  chosen-option:
    link: Outbox
    justification: No new infrastructure.
x-adr-instructions:
  patterns:
  - PATTERN-TEXT
`

const fixtures = "../../testdata/yadr/equivalent/0001-use-outbox"
const exampleConfig = "../../docs/examples/yadr/.adr-instructions.yaml"

// newMixedRepo has two MADR documents, one YADR document and an unrelated
// YAML file outside the ADR directory.
func newMixedRepo(t *testing.T, cfg string) string {
	t.Helper()
	root := newRepo(t)
	writeFile(t, filepath.Join(root, "docs", "decisions", "0001a-use-outbox.yaml"), yadrADR)
	writeFile(t, filepath.Join(root, "unrelated.yaml"), "a: [")
	if cfg != "" {
		writeFile(t, filepath.Join(root, ".adr-instructions.yaml"), cfg)
	}
	return root
}

func decode(t *testing.T, r result, format string) any {
	t.Helper()
	assertCode(t, r, 0)
	var v any
	unmarshal := json.Unmarshal
	if format == "yaml" {
		unmarshal = func(b []byte, v any) error { return yaml.Unmarshal(b, v) }
	}
	if err := unmarshal([]byte(r.stdout), &v); err != nil {
		t.Fatalf("%s: %v\n%s", format, err, r.stdout)
	}
	return v
}

// Every combination of input format and view gives the same content, and YAML
// and JSON carry the same data.
func TestCrossFormatContract(t *testing.T) {
	cfg, err := filepath.Abs("../../docs/examples/views/.adr-instructions.yaml")
	if err != nil {
		t.Fatal(err)
	}
	for _, view := range []string{"legacy", "planning", "implementation", "review", "verification", "architecture", "full"} {
		args := func(ext, format string) []string {
			return []string{"extract", fixtures + ext, "--config", cfg, "--view", view, "--format", format, "--show-metadata"}
		}
		m, y := decode(t, run(t, nil, args(".md", "json")...), "json").(map[string]any), decode(t, run(t, nil, args(".yaml", "json")...), "json").(map[string]any)
		if !reflect.DeepEqual(y, decode(t, run(t, nil, args(".yaml", "yaml")...), "yaml")) ||
			!reflect.DeepEqual(m, decode(t, run(t, nil, args(".md", "yaml")...), "yaml")) {
			t.Errorf("%s: YAML and JSON differ", view)
		}
		if m["source"] == y["source"] {
			t.Errorf("%s: source must name the file", view)
		}
		delete(m, "source")
		delete(y, "source")
		if !reflect.DeepEqual(m, y) {
			t.Errorf("%s: projections differ:\n%v\n%v", view, m, y)
		}
		if view == "full" {
			if n := len(m["selectedSections"].([]any)); n != 13 {
				t.Errorf("full view selects %d of 13 sections", n)
			}
		}
		md, yd := run(t, nil, args(".md", "markdown")...), run(t, nil, args(".yaml", "markdown")...)
		if strings.ReplaceAll(yd.stdout, "outbox.yaml", "outbox.md") != md.stdout || md.stdout == "" {
			t.Errorf("%s: Markdown differs", view)
		}
	}
}

func TestInputFormatSelection(t *testing.T) {
	root := newMixedRepo(t, "")
	in := func() *strings.Reader { return strings.NewReader(yadrADR) }

	// Default: YAML files in the ADR directory are not discovered.
	r := run(t, nil, "generate", "--root", root, "--output", "-")
	assertCode(t, r, 0)
	if strings.Contains(r.stdout, "outbox") {
		t.Error("YADR discovered without being enabled")
	}
	// A file argument uses the extension, unless the flag overrides it.
	file := filepath.Join(root, "docs", "decisions", "0001a-use-outbox.yaml")
	assertCode(t, run(t, nil, "extract", file), 0)
	assertCode(t, run(t, nil, "validate", "--root", root, file), 0)
	assertCode(t, run(t, nil, "extract", file, "--input-format", "madr"), 1)
	// Stdin is never guessed, also not from --source-name.
	assertCode(t, run(t, in(), "extract", "-", "--source-name", "a.yaml"), 1)
	assertCode(t, run(t, in(), "extract", "-", "--input-format", "yadr"), 0)
	assertCode(t, run(t, in(), "validate", "-", "--input-format", "yadr"), 0)
	assertCode(t, run(t, in(), "generate", "--source", "-", "--output", "-", "--input-format", "yadr"), 0)
	// Only YADR.
	r = run(t, nil, "generate", "--root", root, "--output", "-", "--input-format", "yadr")
	assertCode(t, r, 0)
	if !strings.Contains(r.stdout, "outbox") || strings.Contains(r.stdout, "PostgreSQL") {
		t.Errorf("yadr only:\n%s", r.stdout)
	}
	assertCode(t, run(t, nil, "extract", file, "--input-format", "yaml"), 1)

	// Configuration: one format applies to stdin; with two it is ambiguous.
	single := newMixedRepo(t, "inputFormats: [yadr]\n")
	assertCode(t, run(t, in(), "extract", "-", "--root", single), 0)
	mixed := newMixedRepo(t, "inputFormats: [madr, yadr]\n")
	r = run(t, nil, "extract", "-", "--root", mixed)
	assertCode(t, r, 1)
	if !strings.Contains(r.stderr, "--input-format") {
		t.Errorf("stderr: %s", r.stderr)
	}
	assertCode(t, run(t, in(), "extract", "-", "--root", mixed, "--input-format", "yadr"), 0)
	// The flag replaces the configuration, including the default patterns.
	r = run(t, nil, "generate", "--root", mixed, "--output", "-", "--input-format", "madr")
	assertCode(t, r, 0)
	if strings.Contains(r.stdout, "outbox") {
		t.Error("flag did not replace inputFormats")
	}
}

func TestMixedCollection(t *testing.T) {
	root := newMixedRepo(t, "inputFormats: [yadr, madr]\ntargets: [agents-md]\nviews: {impl: {includeSections: [patterns]}}\ndefaultView: impl\n")
	writeFile(t, filepath.Join(root, "docs", "decisions", "adr-template.yaml"), "not: [valid")

	args := []string{"generate", "--root", root, "--output", "-", "--include-non-accepted", "--format", "yaml"}
	first := run(t, nil, args...)
	v := decode(t, first, "yaml").(map[string]any)
	var sources []string
	for _, d := range v["decisions"].([]any) {
		sources = append(sources, d.(map[string]any)["source"].(string))
	}
	want := []string{"docs/decisions/0001-use-postgresql.md", "docs/decisions/0001a-use-outbox.yaml", "docs/decisions/events/0002-use-kafka.md"}
	if !reflect.DeepEqual(sources, want) {
		t.Errorf("order: %q", sources)
	}
	for range 3 {
		if again := run(t, nil, args...); again != first {
			t.Fatal("output is not reproducible")
		}
	}

	assertCode(t, run(t, nil, "check", "--root", root), 2)
	assertCode(t, run(t, nil, "generate", "--root", root), 0)
	assertCode(t, run(t, nil, "check", "--root", root), 0)
	if got := readFile(t, filepath.Join(root, "AGENTS.md")); !strings.Contains(got, "- PATTERN-TEXT") || !strings.Contains(got, "Chosen option: PostgreSQL.") {
		t.Errorf("AGENTS.md:\n%s", got)
	}
	file := filepath.Join(root, "docs", "decisions", "0001a-use-outbox.yaml")
	writeFile(t, file, strings.Replace(yadrADR, "PATTERN-TEXT", "CHANGED", 1))
	assertCode(t, run(t, nil, "check", "--root", root), 2)

	// Invalid YADR and marker injection: no output, no file modified.
	for _, bad := range []string{yadrADR + "title: again\n",
		strings.Replace(yadrADR, "PATTERN-TEXT", `"\u003c!-- adr-instructions:end -->"`, 1)} {
		writeFile(t, file, bad)
		before := snapshot(t, root)
		assertCode(t, run(t, nil, "generate", "--root", root), 1)
		if r := run(t, nil, args...); r.code != 1 || r.stdout != "" {
			t.Errorf("code %d, stdout %q", r.code, r.stdout)
		}
		if !reflect.DeepEqual(before, snapshot(t, root)) {
			t.Error("files modified after failed validation")
		}
	}
}

func TestYADROutputSafety(t *testing.T) {
	root := newMixedRepo(t, "inputFormats: [madr, yadr]\ntargets: [agents-md]\n")
	before := snapshot(t, root)
	assertCode(t, run(t, nil, "generate", "--root", root, "--output", "docs/decisions/0001a-use-outbox.yaml", "--overwrite-existing-file"), 1)
	assertCode(t, run(t, nil, "generate", "--root", root, "--format", "yaml"), 1)
	assertCode(t, run(t, nil, "check", "--root", root, "--format", "yaml"), 1)
	if !reflect.DeepEqual(before, snapshot(t, root)) {
		t.Error("files modified")
	}
}

func TestYADRRejectsMavenCompatibility(t *testing.T) {
	root := newMixedRepo(t, "")
	file := filepath.Join(root, "docs", "decisions", "0001a-use-outbox.yaml")
	for _, args := range [][]string{
		{"extract", file},
		{"generate", "--root", root, "--input-format", "yadr"},
		{"generate", "--root", root, "--input-format", "madr", "--input-format", "yadr", "--output", "-"},
		{"check", "--root", root, "--input-format", "yadr"},
		{"extract", "-", "--input-format", "yadr"},
	} {
		r := run(t, nil, append(args, "--compat", "maven")...)
		assertCode(t, r, 1)
		if !strings.Contains(r.stderr, "Maven compatibility") || r.stdout != "" {
			t.Errorf("%v: %s", args, r.stderr)
		}
	}
	assertCode(t, run(t, nil, "generate", "--root", root, "--output", "-", "--compat", "maven"), 0)
}

func TestYAMLExcludedADR(t *testing.T) {
	adr := strings.Replace(yadrADR, "accepted", "decided", 1)
	r := run(t, strings.NewReader(adr), "extract", "-", "--input-format", "yadr", "--format", "yaml")
	assertCode(t, r, 0)
	if r.stdout != "null\n" || !strings.Contains(r.stderr, "unknown-status") {
		t.Errorf("%q %s", r.stdout, r.stderr)
	}
	r = run(t, strings.NewReader(adr), "extract", "-", "--input-format", "yadr", "--format", "yaml", "--accepted-status", "decided")
	if !strings.HasPrefix(r.stdout, "title: \"Use an outbox\"\nstatus: \"decided\"\n") {
		t.Errorf("%q", r.stdout)
	}
}

func TestYADRExampleIsValid(t *testing.T) {
	r := run(t, nil, "generate", "--root", filepath.Dir(exampleConfig), "--output", "-", "--view", "full", "--fail-on-warnings")
	assertCode(t, r, 0)
	if r.stderr != "" {
		t.Errorf("stderr: %s", r.stderr)
	}
}

func TestFormatCompletion(t *testing.T) {
	for flag, want := range map[string]string{"--format": "yaml\n", "--input-format": "yadr\t"} {
		if r := run(t, nil, "__complete", "extract", flag, ""); !strings.Contains(r.stdout, want) {
			t.Errorf("%s: %q", flag, r.stdout)
		}
	}
}
