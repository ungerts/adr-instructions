package cli

import (
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ungerts/adr-instructions/internal/config"
	"github.com/ungerts/adr-instructions/internal/instructions"
	"github.com/ungerts/adr-instructions/internal/madr"
	"github.com/ungerts/adr-instructions/internal/repository"
)

// input is one ADR document to process.
type input struct {
	source  string
	format  madr.Format
	content []byte
}

// inputs is the result of reading ADR sources.
type inputs struct {
	docs []input
	// scope is set for directory sources; it is used to keep output files
	// away from ADR sources.
	scope *repository.Scope
	// paths are the absolute paths of the discovered ADR files.
	paths []string
	diags []madr.Diagnostic
}

// formatOf returns the format of a file: the only enabled format, or, when
// both are enabled, YADR for .yaml and .yml files and MADR otherwise.
func formatOf(path string, enabled []madr.Format) madr.Format {
	if len(enabled) == 1 {
		return enabled[0]
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".yaml", ".yml":
		return madr.FormatYADR
	}
	return madr.FormatMADR
}

// checkInputCompatibility rejects YADR input with the Maven output format:
// the plugin reads only MADR, so there is nothing to be compatible with.
func checkInputCompatibility(s config.Settings, formats ...madr.Format) error {
	if s.Style == instructions.StyleMaven && slices.Contains(formats, madr.FormatYADR) {
		return usageError("input format yadr is not supported with Maven compatibility (--compat maven or compatibility: maven)")
	}
	return nil
}

// readStdin reads one ADR document from standard input. Its format is the
// only enabled one; it is never guessed from the content or the source name.
func readStdin(r io.Reader, s config.Settings, sourceName string) (inputs, error) {
	if len(s.InputFormats) != 1 {
		return inputs{}, usageError("the format of standard input is ambiguous because several input formats are enabled; select one with --input-format madr or --input-format yadr")
	}
	format := s.InputFormats[0]
	if err := checkInputCompatibility(s, format); err != nil {
		return inputs{}, err
	}
	data, err := repository.ReadAll(r)
	if err != nil {
		return inputs{}, fmt.Errorf("reading standard input: %w", err)
	}
	return inputs{docs: []input{{source: sourceName, format: format, content: data}}}, nil
}

// readFileInput reads one explicitly named ADR file. The source identifier is
// the path relative to the root when the file is inside it, otherwise the
// path as given, with forward slashes. The extension selects the format
// unless --input-format was given (explicitFormat); inputFormats in the
// configuration concerns directories and standard input only.
func readFileInput(root, path string, s config.Settings, explicitFormat bool) (inputs, error) {
	enabled := madr.Formats
	if explicitFormat {
		enabled = s.InputFormats
	}
	format := formatOf(path, enabled)
	if err := checkInputCompatibility(s, format); err != nil {
		return inputs{}, err
	}
	data, err := repository.ReadRegularFile(path)
	if err != nil {
		return inputs{}, err
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return inputs{}, err
	}
	source := filepath.ToSlash(filepath.Clean(path))
	if rel, ok := repository.Within(root, abs); ok {
		source = rel
	}
	return inputs{docs: []input{{source: source, format: format, content: data}}}, nil
}

// readRepository discovers and reads the ADRs of the configured source
// directory.
func readRepository(root string, s config.Settings) (inputs, error) {
	if err := checkInputCompatibility(s, s.InputFormats...); err != nil {
		return inputs{}, err
	}
	dir, err := repository.ResolvePath(root, s.Source)
	if err != nil {
		return inputs{}, err
	}
	scope := repository.Scope{Root: root, SourceDir: dir, Include: s.Include, Exclude: s.Exclude}
	docs, diags, err := scope.Discover()
	if err != nil {
		return inputs{}, err
	}
	in := inputs{scope: &scope, diags: diags}
	for _, d := range docs {
		data, err := repository.ReadRegularFile(d.Path)
		if err != nil {
			return inputs{}, fmt.Errorf("reading ADR: %w", err)
		}
		in.docs = append(in.docs, input{source: d.Source, format: formatOf(d.Path, s.InputFormats), content: data})
		in.paths = append(in.paths, d.Path)
	}
	if len(in.docs) == 0 {
		msg := fmt.Sprintf("no ADR files found in %q (include %q, exclude %q)",
			repository.RelativePath(root, dir), s.Include, s.Exclude)
		if !s.AllowEmpty {
			return inputs{}, fmt.Errorf("%s; use --allow-empty to permit an empty collection", msg)
		}
		in.diags = append(in.diags, madr.Diagnostic{Code: "no-adrs-found", Severity: madr.Info, Message: msg})
	}
	return in, nil
}

// readSources reads standard input when the source is "-", otherwise the
// configured source directory.
func readSources(root string, s config.Settings, stdin io.Reader, sourceName string) (inputs, error) {
	if s.Source == "-" {
		return readStdin(stdin, s, sourceName)
	}
	return readRepository(root, s)
}

// analysis is the result of parsing, validating and selecting ADRs.
type analysis struct {
	all      []madr.Document
	included []madr.Document
	diags    []madr.Diagnostic
}

// analyze parses every document once, validates the projections of the
// given views (the legacy view when none is given) and selects the included
// ADRs. Every command uses this function, so extraction rules and validation
// are identical across commands.
//
// Diagnostics are, in order: discovery findings; per document the parse
// errors or the projection errors of any view (duplicate-section,
// managed-marker-in-content); then, per view, the status, content and
// collection findings of madr.Validate for that view's selection. A
// diagnostic already reported for an earlier view is not repeated. With the
// legacy view alone the result is that of the original single projection.
func analyze(in inputs, s config.Settings, views ...instructions.View) analysis {
	if len(views) == 0 {
		views = []instructions.View{instructions.LegacyView()}
	}
	p := policy(s)
	opts := parseOptions(s)
	var a analysis
	a.diags = append(a.diags, in.diags...)
	for _, doc := range in.docs {
		var d madr.Document
		var diags []madr.Diagnostic
		if doc.format == madr.FormatYADR {
			d, diags = madr.ParseYADR(doc.source, doc.content)
		} else {
			d, diags = madr.ParseDocument(doc.source, doc.content, opts)
		}
		if !madr.HasErrors(diags) {
			var checks [][]madr.Diagnostic
			for _, v := range views {
				checks = append(checks, instructions.CheckProjection(d, v))
			}
			diags = append(diags, union(checks)...)
		}
		a.diags = append(a.diags, diags...)
		if !madr.HasErrors(diags) {
			a.all = append(a.all, d)
		}
	}
	var validations [][]madr.Diagnostic
	for _, v := range views {
		adrs := make([]madr.ADR, len(a.all))
		for i, d := range a.all {
			adrs[i] = instructions.ProjectedADR(d, v)
		}
		validations = append(validations, madr.Validate(adrs, p))
	}
	a.diags = append(a.diags, union(validations)...)
	for _, d := range a.all {
		if p.Includes(d.Status) {
			a.included = append(a.included, d)
		}
	}
	return a
}

// parseOptions returns the parse options for the settings. In the Maven
// plugin's format, MADR 2.x consequence parts are not recognised unless they
// are configured explicitly, so the projection stays that of the plugin.
func parseOptions(s config.Settings) madr.Options {
	opts := s.Sections
	if s.Style == instructions.StyleMaven && opts.ConsequenceParts == nil {
		opts.ConsequenceParts = []string{}
	}
	return opts
}

// union concatenates diagnostic lists, dropping entries of a later list that
// already occur in an earlier one. Repetitions within one list are kept.
func union(lists [][]madr.Diagnostic) []madr.Diagnostic {
	var out []madr.Diagnostic
	seen := map[madr.Diagnostic]bool{}
	for _, list := range lists {
		var fresh []madr.Diagnostic
		for _, d := range list {
			if !seen[d] {
				fresh = append(fresh, d)
			}
		}
		for _, d := range fresh {
			seen[d] = true
		}
		out = append(out, fresh...)
	}
	return out
}

// gate fails when diagnostics contain errors, or warnings with
// failOnWarnings. Diagnostics must already have been reported.
func gate(diags []madr.Diagnostic, failOnWarnings bool) error {
	errs, warns := madr.Counts(diags)
	switch {
	case errs > 0:
		return &exitError{code: ExitError, err: fmt.Errorf("validation failed with %d error(s) and %d warning(s)", errs, warns)}
	case warns > 0 && failOnWarnings:
		return &exitError{code: ExitError, err: fmt.Errorf("validation failed: %d warning(s) and --fail-on-warnings is set", warns)}
	}
	return nil
}

// writeOutput writes a complete result to w.
func writeOutput(w io.Writer, data []byte) error {
	if _, err := w.Write(data); err != nil {
		return fmt.Errorf("writing output: %w", err)
	}
	return nil
}
