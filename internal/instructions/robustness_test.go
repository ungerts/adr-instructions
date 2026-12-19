package instructions

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"

	"github.com/ungerts/adr-instructions/internal/madr"
)

// Manual text must never be lost because the generated marker occurs
// somewhere in the file.
func TestApplyProtectsManualText(t *testing.T) {
	prefix := cursorRulePrefix
	replace := ApplyOptions{Mode: ReplaceFile}
	section := ApplyOptions{Mode: ManagedSection}
	whole := GeneratedContent(body, StyleDefault)
	for name, existing := range map[string]string{
		"marker quoted in text":    "# Rules\n\nNever edit files with `" + GeneratedMarker + "`.\n",
		"marker line after text":   "# Rules\n\n" + whole,
		"marker shares first line": GeneratedMarker + " is our marker\n\nText\n",
		"unknown frontmatter":      "---\nmine: true\n---\n\n" + whole,
	} {
		for mode, opts := range map[string]ApplyOptions{"section": section, "replace": replace} {
			opts.NewFilePrefix = prefix
			if _, err := Apply([]byte(existing), body, opts); !errors.Is(err, ErrUnmanagedFile) {
				t.Errorf("%s (%s): err = %v", name, mode, err)
			}
			opts.OverwriteExistingFile = true
			if _, err := Apply([]byte(existing), body, opts); err != nil {
				t.Errorf("%s (%s): overwrite: %v", name, mode, err)
			}
		}
	}
	for name, existing := range map[string]string{"text before": "Mine\n" + managed, "text after": managed + "Mine\n", "marker, then section": whole + "\nMine\n" + managed} {
		if _, err := Apply([]byte(existing), body, replace); !errors.Is(err, ErrUnmanagedFile) {
			t.Errorf("replace-file, %s: err = %v", name, err)
		}
	}
	for name, existing := range map[string]string{
		"whole file": whole, "BOM and CRLF": "\ufeff" + strings.ReplaceAll(whole, "\n", "\r\n"), "target prefix": prefix + whole,
		"section only": managed, "prefix and section": prefix + managed + "\n",
	} {
		opts := replace
		opts.NewFilePrefix = prefix
		if _, err := Apply([]byte(existing), body, opts); err != nil {
			t.Errorf("tool-owned %s: %v", name, err)
		}
	}
}

func TestApplyEncodings(t *testing.T) {
	opts := ApplyOptions{Mode: ManagedSection, InitializeManagedSection: true}
	got, err := Apply([]byte("\ufeff"+StartMarker+"\nold\n"+EndMarker+"\nafter"), body, opts)
	if err != nil || string(got) != "\ufeff"+managed+"after" {
		t.Errorf("BOM before the start marker: %q, %v", got, err)
	}
	for _, existing := range []string{"\xff\xfe#\x00 \x00x\x00", "caf\xe9\n", "caf\xe9\n" + managed} {
		if _, err := Apply([]byte(existing), body, opts); err == nil || !strings.Contains(err.Error(), "UTF-8") {
			t.Errorf("%q: err = %v", existing, err)
		}
	}
}

func TestMarkersInMetadataAreRejected(t *testing.T) {
	for name, a := range map[string]madr.ADR{
		"status": {Status: madr.ParseStatus("proposed " + EndMarker)}, "date": {Date: EndMarker},
		"makers": {DecisionMakers: []string{"a", StartMarker}}, "source": {Source: EndMarker + ".md"},
	} {
		if d := CheckContent(a); len(d) != 1 || d[0].Code != "managed-marker-in-content" {
			t.Errorf("%s: %v", name, d)
		}
		if d := CheckProjection(madr.Document{ADR: a}, View{ID: "v"}); len(d) != 1 {
			t.Errorf("%s in a view: %v", name, d)
		}
	}
}

func TestContradictoryStatusIsShown(t *testing.T) {
	a := madr.ADR{Title: "T", Source: "a.md", Status: madr.ParseStatus("accepted, superseded by 9"), Decision: "x"}
	if got := ADRMarkdown(a, RenderOptions{}); !strings.Contains(got, "Status: `accepted, superseded by 9`\n") {
		t.Errorf("status not shown:\n%s", got)
	}
	if got := ADRMarkdown(a, RenderOptions{Style: StyleMaven}); strings.Contains(got, "Status:") {
		t.Errorf("Maven output changed:\n%s", got)
	}
}

func TestYAMLQuotesUnicodeLineBreaks(t *testing.T) {
	for _, s := range []string{"a\u2028b\nc", "a\u2029\nc", "a\u0085\nc"} {
		data, err := encode(map[string]string{"k": s})
		if err != nil {
			t.Fatal(err)
		}
		if got := string(assertSameData(t, data)); !strings.HasPrefix(got, `k: "`) || strings.ContainsAny(got, "\u0085\u2028\u2029") {
			t.Errorf("%q is written as %q", s, got)
		}
	}
}

// assertIsolated fails if the content of d hides or changes the structure of
// the ADR rendered after it.
func assertIsolated(t *testing.T, d madr.Document, v View) {
	t.Helper()
	next, _ := madr.ParseDocument("n.md", []byte("# SENTINEL\n\n## Decision Outcome\n\nX\n"), madr.Options{})
	md := []byte(ViewMarkdown([]madr.Document{d, next}, v, RenderOptions{ShowAllStatuses: true, ShowMetadata: true}))
	for n := goldmark.DefaultParser().Parse(text.NewReader(md)).FirstChild(); n != nil; n = n.NextSibling() {
		if h, ok := n.(*ast.Heading); ok && h.Level == 3 && h.Lines().Len() == 1 {
			if s := h.Lines().At(0); string(s.Value(md)) == "SENTINEL" {
				return
			}
		}
	}
	t.Fatalf("the next ADR is hidden:\n%s", md)
}

// assertStable fails if generated content is rejected or changed by the next
// run.
func assertStable(t *testing.T, d madr.Document, v View) {
	t.Helper()
	b := ViewMarkdown([]madr.Document{d}, v, RenderOptions{ShowAllStatuses: true, ShowMetadata: true})
	for _, mode := range []WriteMode{ManagedSection, ReplaceFile} {
		opts := ApplyOptions{Mode: mode}
		out, err := Apply(nil, b, opts)
		if err != nil {
			t.Fatal(err)
		}
		if r := Check(out, b, opts); r.State != Current {
			t.Fatalf("%s: state after generate is %s: %v", mode, r.State, r.Err)
		}
	}
}

func allSections() View { return View{ID: "all", Include: madr.SectionIDs()} }

func checkDocument(t *testing.T, d madr.Document, diags []madr.Diagnostic) {
	t.Helper()
	if madr.HasErrors(diags) {
		return
	}
	for _, v := range []View{LegacyView(), allSections()} {
		if !madr.HasErrors(CheckProjection(d, v)) {
			assertIsolated(t, d, v)
			assertStable(t, d, v)
		}
	}
}

func FuzzMADRIsolation(f *testing.F) {
	f.Add([]byte(viewADR))
	f.Add([]byte("# T\n\n## Decision Outcome\n\nX\n\n### Confirmation\n\n```sh\nmake\n"))
	f.Add([]byte("---\nstatus: \"x " + EndMarker + "\"\ndate: \"`\"\n---\n# T\n\n## Decision Outcome\n\n- a\n  <!-- b\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		d, diags := madr.ParseDocument("f.md", data, madr.Options{Subsections: madr.SubsectionsInclude})
		checkDocument(t, d, diags)
	})
}

func FuzzYADRIsolation(f *testing.F) {
	f.Add([]byte("title: T\nconsidered-options: [&o A]\npros-and-cons-of-the-options: {o: {description: d, pros: [a]}}\ndecision-outcome: {chosen-option: {link: *o, justification: \"x\\n\\ny\"}, consequences: {good: [\"a\\nb\"]}, confirmation: c}\nmore-information: m\nx-adr-instructions: {patterns: p, constraints: [c]}\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		d, diags := madr.ParseYADR("f.yaml", data)
		checkDocument(t, d, diags)
	})
}

// CRLF and LF documents must give the same model and diagnostics.
func FuzzNewlines(f *testing.F) {
	f.Add([]byte("---\nstatus: accepted\n---\n# T\n\n## Decision Outcome\n\nX\n\n```\na\n```\n\n### Consequences\n\n* a\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		lf := strings.ReplaceAll(strings.ReplaceAll(string(data), "\r\n", "\n"), "\r", "\n")
		a, da := madr.ParseDocument("f", []byte(lf), madr.Options{})
		b, db := madr.ParseDocument("f", []byte(strings.ReplaceAll(lf, "\n", "\r\n")), madr.Options{})
		if !reflect.DeepEqual(a, b) || !reflect.DeepEqual(da, db) {
			t.Fatal("LF and CRLF differ")
		}
	})
}
