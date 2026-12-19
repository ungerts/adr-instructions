package instructions

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/ungerts/adr-instructions/internal/madr"
)

const body = "## Architecture Decisions\n\nBody.\n"

var managed = ManagedBlock(body, StyleDefault)

func TestApplyManagedSection(t *testing.T) {
	tests := []struct {
		name     string
		existing []byte
		opts     ApplyOptions
		want     string
		err      error
	}{
		{
			name: "new file",
			want: managed,
		},
		{
			name:     "existing managed section replaced, surroundings preserved",
			existing: []byte("# Mine\n\n" + StartMarker + "\nold\n" + EndMarker + "\n\n## After\ntrailing"),
			want:     "# Mine\n\n" + managed + "\n## After\ntrailing",
		},
		{
			name:     "indented markers recognised",
			existing: []byte("a\n  " + StartMarker + "\t\nold\n " + EndMarker + "\nb\n"),
			want:     "a\n" + managed + "b\n",
		},
		{
			name:     "end marker at EOF without newline",
			existing: []byte("a\n" + StartMarker + "\nold\n" + EndMarker),
			want:     "a\n" + managed,
		},
		{
			name:     "CRLF file keeps CRLF and surrounding bytes",
			existing: []byte("# Mine\r\n" + StartMarker + "\r\nold\r\n" + EndMarker + "\r\nafter\r\n"),
			want:     "# Mine\r\n" + strings.ReplaceAll(managed, "\n", "\r\n") + "after\r\n",
		},
		{
			name:     "manually maintained file is protected",
			existing: []byte("# Mine\n"),
			err:      ErrUnmanagedFile,
		},
		{
			name:     "explicit initialization appends after blank line",
			existing: []byte("# Mine\nText"),
			opts:     ApplyOptions{InitializeManagedSection: true},
			want:     "# Mine\nText\n\n" + managed,
		},
		{
			name:     "initialization does not add a second blank line",
			existing: []byte("# Mine\n\n"),
			opts:     ApplyOptions{InitializeManagedSection: true},
			want:     "# Mine\n\n" + managed,
		},
		{
			name:     "empty file is treated as new",
			existing: []byte{},
			want:     managed,
		},
		{
			name:     "explicit overwrite",
			existing: []byte("# Mine\n"),
			opts:     ApplyOptions{OverwriteExistingFile: true},
			want:     managed,
		},
		{
			name:     "legacy maven whole-file output is migrated",
			existing: []byte(LegacyGeneratedMarker + "\n\n## Architecture Decisions\nold\n"),
			want:     managed,
		},
		{
			name:     "legacy CLI replace-file output is migrated",
			existing: []byte(GeneratedMarker + "\r\n\r\nold\r\n"),
			want:     strings.ReplaceAll(managed, "\n", "\r\n"),
		},
		{
			name:     "missing end marker",
			existing: []byte(StartMarker + "\nx\n"),
			err:      ErrMalformedManagedSection,
		},
		{
			name:     "missing start marker",
			existing: []byte("x\n" + EndMarker + "\n"),
			err:      ErrMalformedManagedSection,
		},
		{
			name:     "reversed markers",
			existing: []byte(EndMarker + "\nx\n" + StartMarker + "\n"),
			err:      ErrMalformedManagedSection,
		},
		{
			name:     "duplicate sections",
			existing: []byte(StartMarker + "\n" + EndMarker + "\n" + StartMarker + "\n" + EndMarker + "\n"),
			err:      ErrMalformedManagedSection,
		},
		{
			name:     "marker embedded in text is ambiguous",
			existing: []byte("see " + StartMarker + " here\n" + StartMarker + "\n" + EndMarker + "\n"),
			err:      ErrMalformedManagedSection,
		},
		{
			name:     "malformed markers are rejected even with initialization",
			existing: []byte(StartMarker + "\n"),
			opts:     ApplyOptions{InitializeManagedSection: true, OverwriteExistingFile: true},
			err:      ErrMalformedManagedSection,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.opts.Mode = ManagedSection
			got, err := Apply(tt.existing, body, tt.opts)
			if tt.err != nil {
				if !errors.Is(err, tt.err) {
					t.Fatalf("err = %v, want %v", err, tt.err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tt.want {
				t.Errorf("got\n%q\nwant\n%q", got, tt.want)
			}
		})
	}
}

func TestApplyIsIdempotent(t *testing.T) {
	inputs := [][]byte{
		nil,
		[]byte("# Mine\r\n\r\n" + StartMarker + "\r\nold\r\n" + EndMarker + "\r\nafter"),
		[]byte("pre\n" + StartMarker + "\n" + EndMarker + "\npost\n"),
	}
	for _, in := range inputs {
		first, err := Apply(in, body, ApplyOptions{Mode: ManagedSection})
		if err != nil {
			t.Fatal(err)
		}
		second, err := Apply(first, body, ApplyOptions{Mode: ManagedSection})
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(first, second) {
			t.Errorf("not idempotent:\n%q\n%q", first, second)
		}
		if r := Check(first, body, ApplyOptions{Mode: ManagedSection}); r.State != Current {
			t.Errorf("check after apply = %v", r.State)
		}
	}
}

func TestApplyReplaceFile(t *testing.T) {
	want := GeneratedContent(body, StyleDefault)
	got, err := Apply(nil, body, ApplyOptions{Mode: ReplaceFile})
	if err != nil || string(got) != want {
		t.Fatalf("new file: %q, %v", got, err)
	}
	if got, err := Apply([]byte{}, body, ApplyOptions{Mode: ReplaceFile}); err != nil || string(got) != want {
		t.Errorf("empty file: %q, %v", got, err)
	}
	if _, err := Apply([]byte("# Mine\n"), body, ApplyOptions{Mode: ReplaceFile}); !errors.Is(err, ErrUnmanagedFile) {
		t.Errorf("manual file not protected: %v", err)
	}
	got, err = Apply([]byte("# Mine\n"), body, ApplyOptions{Mode: ReplaceFile, OverwriteExistingFile: true})
	if err != nil || string(got) != want {
		t.Errorf("overwrite: %q, %v", got, err)
	}
	got, err = Apply([]byte(LegacyGeneratedMarker+"\r\nold\r\n"), body, ApplyOptions{Mode: ReplaceFile})
	if err != nil || string(got) != strings.ReplaceAll(want, "\n", "\r\n") {
		t.Errorf("legacy: %q, %v", got, err)
	}
}

func TestCheck(t *testing.T) {
	managedOpts := ApplyOptions{Mode: ManagedSection}
	current, _ := Apply([]byte("# Mine\n"), body, ApplyOptions{Mode: ManagedSection, InitializeManagedSection: true})
	crlf, _ := Apply(bytes.ReplaceAll(current, []byte("\n"), []byte("\r\n")), body, managedOpts)
	tests := []struct {
		name     string
		existing []byte
		opts     ApplyOptions
		want     CheckState
	}{
		{"missing", nil, managedOpts, Missing},
		{"current", current, managedOpts, Current},
		{"edits outside the managed section are ignored", append([]byte("# Edited\n"), current...), managedOpts, Current},
		{"CRLF file generated with CRLF is current", crlf, managedOpts, Current},
		{"trailing whitespace inside the section is drift", bytes.Replace(current, []byte("Body."), []byte("Body. "), 1), managedOpts, Stale},
		{"mixed line endings inside the section are drift", bytes.Replace(current, []byte("Body.\n"), []byte("Body.\r\n"), 1), managedOpts, Stale},
		{"stale", bytes.Replace(current, []byte("Body."), []byte("Old."), 1), managedOpts, Stale},
		{"empty file is drift", []byte{}, managedOpts, Stale},
		{"malformed", []byte(StartMarker + "\n"), managedOpts, Malformed},
		{"uninitialized", []byte("# Mine\n"), managedOpts, Uninitialized},
		{"uninitialized is drift when initialization is configured", []byte("# Mine\n"), ApplyOptions{Mode: ManagedSection, InitializeManagedSection: true}, Stale},
		{"legacy output is stale", []byte(LegacyGeneratedMarker + "\n" + body), managedOpts, Stale},
		{"replace-file current", []byte(GeneratedContent(body, StyleDefault)), ApplyOptions{Mode: ReplaceFile}, Current},
		{"replace-file stale", []byte(GeneratedMarker + "\nold\n"), ApplyOptions{Mode: ReplaceFile}, Stale},
		{"replace-file manual file", []byte("# Mine\n"), ApplyOptions{Mode: ReplaceFile}, Uninitialized},
	}
	for _, tt := range tests {
		got := Check(tt.existing, body, tt.opts)
		if got.State != tt.want {
			t.Errorf("%s: state = %v, want %v (%v)", tt.name, got.State, tt.want, got.Err)
		}
		if got.State == Current || got.State == Stale {
			if again, _ := Apply(tt.existing, body, tt.opts); !bytes.Equal(again, got.Expected) {
				t.Errorf("%s: Expected differs from Apply", tt.name)
			}
		}
	}
}

func TestDriftDiffShowsOnlyManagedSections(t *testing.T) {
	existing := []byte("# Manual notes\n\n" + StartMarker + "\nold body\n" + EndMarker + "\nMore manual text.\n")
	expected, err := Apply(existing, body, ApplyOptions{Mode: ManagedSection})
	if err != nil {
		t.Fatal(err)
	}
	d := DriftDiff(existing, expected, "CLAUDE.md", 0)
	if !strings.HasPrefix(d, "--- CLAUDE.md (committed)\n+++ CLAUDE.md (expected)\n") || !strings.Contains(d, "-old body") {
		t.Errorf("diff:\n%s", d)
	}
	if strings.Contains(d, "Manual notes") || strings.Contains(d, "More manual text") {
		t.Errorf("diff contains text outside the managed section:\n%s", d)
	}
	whole := DriftDiff([]byte(LegacyGeneratedMarker+"\nold\n"), expected, "x", 0)
	if !strings.Contains(whole, "-old") {
		t.Errorf("legacy diff:\n%s", whole)
	}
}

func TestApplyNewFilePrefixAndStyle(t *testing.T) {
	prefix := "---\nalwaysApply: true\n---\n\n"
	opts := ApplyOptions{Mode: ManagedSection, NewFilePrefix: prefix, Style: StyleMaven}
	got, err := Apply(nil, body, opts)
	if err != nil {
		t.Fatal(err)
	}
	if want := prefix + ManagedBlock(body, StyleMaven); string(got) != want {
		t.Errorf("new file:\n%q\nwant\n%q", got, want)
	}
	if !strings.Contains(string(got), LegacyGeneratedMarker) || strings.Contains(string(got), GeneratedMarker) {
		t.Errorf("maven style uses the wrong marker:\n%s", got)
	}
	// An existing section is replaced without inserting the prefix again.
	again, err := Apply(got, body, opts)
	if err != nil || !bytes.Equal(again, got) {
		t.Errorf("prefix inserted twice:\n%s", again)
	}
	// Overwrite and migration produce the whole file including the prefix.
	over, _ := Apply([]byte("# Manual\n"), body, ApplyOptions{Mode: ManagedSection, NewFilePrefix: prefix, OverwriteExistingFile: true})
	if !strings.HasPrefix(string(over), prefix+StartMarker) {
		t.Errorf("overwrite without prefix:\n%s", over)
	}
	repl, _ := Apply(nil, body, ApplyOptions{Mode: ReplaceFile, NewFilePrefix: prefix})
	if string(repl) != prefix+GeneratedContent(body, StyleDefault) {
		t.Errorf("replace-file:\n%s", repl)
	}
	// Initialization appends to existing content without a prefix.
	init, _ := Apply([]byte("# Manual\n"), body, ApplyOptions{Mode: ManagedSection, NewFilePrefix: prefix, InitializeManagedSection: true})
	if strings.Contains(string(init), "alwaysApply") {
		t.Errorf("prefix inserted into existing file:\n%s", init)
	}
}

func TestCheckContentRejectsMarkers(t *testing.T) {
	adr := madr.ADR{Title: "T", Source: "a.md", Decision: "```\n" + EndMarker + "\n```"}
	if d := CheckContent(adr); len(d) != 1 || d[0].Code != "managed-marker-in-content" {
		t.Errorf("got %v", d)
	}
	adr.Decision = "<!-- other comment -->"
	if d := CheckContent(adr); d != nil {
		t.Errorf("got %v", d)
	}
}

func TestParseWriteMode(t *testing.T) {
	if m, err := ParseWriteMode("Replace-File"); err != nil || m != ReplaceFile {
		t.Errorf("got %v, %v", m, err)
	}
	if _, err := ParseWriteMode("append"); err == nil {
		t.Error("expected error")
	}
}

func FuzzApply(f *testing.F) {
	f.Add([]byte("# Mine\n"+StartMarker+"\nold\n"+EndMarker+"\nafter"), false)
	f.Add([]byte(EndMarker+"\r\n"+StartMarker), true)
	f.Add([]byte("x "+StartMarker), true)
	f.Add([]byte("mine\n"+GeneratedMarker+"\n"), false)
	f.Fuzz(func(t *testing.T, existing []byte, initialize bool) {
		out, err := Apply(existing, body, ApplyOptions{Mode: ManagedSection, InitializeManagedSection: initialize})
		if err != nil {
			return
		}
		// The new content always contains exactly one well-formed section
		// with the expected body, and every byte outside the section is
		// unchanged.
		region, found, err := Locate(out)
		if err != nil || !found {
			t.Fatalf("output has no valid section: %v", err)
		}
		if Check(out, body, ApplyOptions{Mode: ManagedSection, InitializeManagedSection: initialize}).State != Current {
			t.Fatalf("output is not current")
		}
		if old, oldFound, _ := Locate(existing); oldFound {
			if !bytes.Equal(out[:region.Start], existing[:old.Start]) || !bytes.Equal(out[region.End:], existing[old.End:]) {
				t.Fatalf("content outside the managed section changed")
			}
		} else if !bytes.HasPrefix(out, existing) && !generatedAsWhole(existing, "") {
			t.Fatalf("initialization did not preserve existing content")
		}
	})
}
