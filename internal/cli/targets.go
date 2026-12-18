package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/ungerts/adr-instructions/internal/config"
	"github.com/ungerts/adr-instructions/internal/instructions"
	"github.com/ungerts/adr-instructions/internal/madr"
	"github.com/ungerts/adr-instructions/internal/repository"
)

// targetFile is a resolved instruction file.
type targetFile struct {
	target instructions.Target
	// view selects the content delivered to the target.
	view instructions.View
	// path is absolute; display is relative to the root with forward slashes.
	path, display string
}

// planTargets resolves the configured targets to files and rejects unsafe or
// ambiguous destinations: paths outside the root, symbolic links,
// non-regular files and destinations that are, or
// would be discovered as, ADR sources. output overrides the path of a single
// target.
func planTargets(root string, s config.Settings, output string, in inputs) ([]targetFile, error) {
	targets, err := instructions.ResolveTargets(s.Targets, s.CustomTargets)
	if err != nil {
		return nil, usageError("%v", err)
	}
	if output != "" && len(targets) != 1 {
		return nil, usageError("--output requires exactly one target, but %d are configured", len(targets))
	}

	var files []targetFile
	for _, t := range targets {
		p := t.Path
		if output != "" {
			p = output
		}
		abs, err := repository.ResolvePath(root, p)
		if err != nil {
			return nil, fmt.Errorf("target %s: %w", t.ID, err)
		}
		if err := repository.CheckOutputPath(root, abs); err != nil {
			return nil, fmt.Errorf("target %s: %w", t.ID, err)
		}
		display := repository.RelativePath(root, abs)
		// Built-in paths differ, but a custom target may name the path of
		// another target.
		for _, other := range files {
			if repository.SamePath(other.path, abs) {
				return nil, fmt.Errorf("targets %s and %s write the same file %q", other.target.ID, t.ID, display)
			}
		}
		if in.scope != nil && in.scope.Selects(abs) {
			return nil, fmt.Errorf("target %s: output %q would be discovered as an ADR source", t.ID, display)
		}
		for _, src := range in.paths {
			if repository.SamePath(src, abs) {
				return nil, fmt.Errorf("target %s: output %q is an ADR source file", t.ID, display)
			}
		}
		files = append(files, targetFile{target: t, path: abs, display: display})
	}
	return files, nil
}

// assignViews resolves the view of every target and rejects views that the
// output format cannot represent. It returns the distinct views in target
// order.
func assignViews(cmd *cobra.Command, o *options, s config.Settings, files []targetFile) ([]instructions.View, error) {
	var views []instructions.View
	for i := range files {
		v, err := o.targetView(cmd, s, files[i].target.ID)
		if err != nil {
			return nil, err
		}
		if err := checkCompatibility(s, v, files[i].target.ID); err != nil {
			return nil, err
		}
		files[i].view = v
		views = append(views, v)
	}
	return distinctViews(views...), nil
}

// renderBodies renders the instruction body of each view once, keyed by view
// name.
func renderBodies(docs []madr.Document, views []instructions.View, s config.Settings) map[string]string {
	bodies := map[string]string{}
	for _, v := range views {
		bodies[v.Name()] = instructions.ViewMarkdown(docs, v, renderOptions(s))
	}
	return bodies
}

// fileContent returns the generated content owned by the tool for a file in
// the given write mode, as used for line counting.
func fileContent(body string, s config.Settings) string {
	if s.WriteMode == instructions.ReplaceFile {
		return instructions.GeneratedContent(body, s.Style)
	}
	return instructions.ManagedBlock(body, s.Style)
}

// targetDiagnostics reports target-dependent findings. The line count is the
// number of lines of generated content the tool owns in the file (managed
// block including markers, or the whole file in replace-file mode); manually
// maintained content is not counted. Each target is measured with the body
// of its own view.
func targetDiagnostics(files []targetFile, bodies map[string]string, s config.Settings) []madr.Diagnostic {
	var diags []madr.Diagnostic
	ids := map[string]bool{}
	for _, f := range files {
		ids[f.target.ID] = true
		lines := instructions.LineCount(fileContent(bodies[f.view.Name()], s))
		if f.target.LineLimit > 0 && lines > f.target.LineLimit {
			diags = append(diags, madr.Diagnostic{
				Code: "line-threshold-exceeded", Severity: madr.Warning, Source: f.display,
				Message: fmt.Sprintf("generated instructions for target %s have %d lines, above the recommended maximum of %d; keep agent instructions concise (nothing is truncated)",
					f.target.ID, lines, f.target.LineLimit),
			})
		}
	}
	if ids["github-copilot"] && ids["agents-md"] {
		diags = append(diags, madr.Diagnostic{
			Code: "overlapping-copilot-instructions", Severity: madr.Info,
			Message: "both github-copilot and agents-md are configured; GitHub Copilot can read both .github/copilot-instructions.md and AGENTS.md, so it may receive the same instructions twice",
		})
	}
	return diags
}
