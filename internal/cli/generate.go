package cli

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/ungerts/adr-instructions/internal/config"
	"github.com/ungerts/adr-instructions/internal/instructions"
	"github.com/ungerts/adr-instructions/internal/repository"
)

func newGenerateCommand() *cobra.Command {
	var o options
	cmd := &cobra.Command{
		Use:   "generate",
		Short: "Generate or update agent instruction files",
		Long: `Generate discovers, parses and validates the ADRs and writes the canonical
architecture instructions into the configured instruction files.

By default only the managed section between
  <!-- adr-instructions:start -->
  <!-- adr-instructions:end -->
is replaced; content outside it is preserved byte for byte. A missing or
empty file is created with a managed section. A file without markers is never
modified unless this tool or the Maven plugin generated it as a whole (the
generated marker is its first line), or --initialize-managed-section or
--overwrite-existing-file is given. Every target is validated before any file
is written, and unchanged files are not rewritten.

--output - prints the canonical instructions (Markdown, JSON or YAML) to
standard output instead. That mode does not read or write instruction files,
emits no markers and ignores configured targets.

ADRs are read as MADR (*.md) unless inputFormats or --input-format enables YADR
(*.yaml, *.yml); both can be enabled for a mixed collection.

--dry-run runs the full pipeline, including reading and validating existing
instruction files, and prints which files would change without touching them.

Each target receives the view selected by --view (for every target), else its
binding in targetViews, else defaultView, else legacy. --output - ignores
target bindings. The ADRs are parsed once; all views are validated before any
file is written.`,
		Example: `  adr-instructions generate
  adr-instructions generate --target agents-md --target claude-code
  adr-instructions generate --target agents-md --output docs/agents.md
  adr-instructions generate --dry-run
  adr-instructions generate --output -
  adr-instructions generate --output - --format json
  adr-instructions generate --output - --format yaml
  adr-instructions generate --input-format madr --input-format yadr
  adr-instructions generate --input-format yadr --source - --output - < decision.yaml
  adr-instructions generate --output - --view planning
  adr-instructions generate --output - --view review --format json | jq '.decisions[]'
  adr-instructions generate --target review-context
  cat docs/decisions/0001.md | adr-instructions generate --source - --output -`,
		Args: args(cobra.NoArgs),
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runGenerate(cmd, &o)
		},
	}
	o.addRootFlags(cmd)
	o.addSourceFlags(cmd, true)
	o.addInputFormatFlag(cmd)
	o.addSourceNameFlag(cmd)
	o.addTargetFlags(cmd)
	cmd.Flags().StringVar(&o.output, "output", "", `output file for a single target, or "-" for standard output`)
	o.addFormatFlag(cmd)
	o.addRenderFlags(cmd)
	o.addStatusFlags(cmd)
	o.addFailOnWarningsFlag(cmd)
	o.addViewFlag(cmd)
	cmd.Flags().BoolVar(&o.initialize, "initialize-managed-section", false, "append a managed section to existing files that have none")
	o.addWriteModeFlag(cmd)
	cmd.Flags().BoolVar(&o.overwrite, "overwrite-existing-file", false, "replace existing files that are not managed by adr-instructions")
	cmd.Flags().BoolVar(&o.dryRun, "dry-run", false, "report which files would change without modifying anything")
	return cmd
}

func runGenerate(cmd *cobra.Command, o *options) error {
	if err := o.checkFormat(); err != nil {
		return err
	}
	stdoutMode := o.output == "-"
	if stdoutMode {
		for _, flag := range []string{"target", "dry-run", "write-mode", "initialize-managed-section", "overwrite-existing-file"} {
			if cmd.Flags().Changed(flag) {
				return usageError("--%s cannot be combined with --output -", flag)
			}
		}
	} else if o.format != "markdown" {
		return usageError("--format %s is only supported with --output -; instruction files are Markdown", o.format)
	}

	root, s, err := o.settings(cmd)
	if err != nil {
		return err
	}
	sourceName, err := o.stdinSourceName(cmd, s.Source == "-")
	if err != nil {
		return err
	}
	in, err := readSources(root, s, cmd.InOrStdin(), sourceName)
	if err != nil {
		return err
	}

	var files []targetFile
	var views []instructions.View
	if stdoutMode {
		v, err := o.commandView(cmd, s)
		if err != nil {
			return err
		}
		if err := checkCompatibility(s, v, ""); err != nil {
			return err
		}
		views = []instructions.View{v}
	} else {
		if files, err = planTargets(root, s, o.output, in); err != nil {
			return err
		}
		if views, err = assignViews(cmd, o, s, files); err != nil {
			return err
		}
	}

	result := analyze(in, s, views...)
	bodies := renderBodies(result.included, views, s)
	if !stdoutMode {
		result.diags = append(result.diags, targetDiagnostics(files, bodies, s)...)
	}
	reportDiagnostics(cmd, result.diags)
	if err := gate(result.diags, s.FailOnWarnings); err != nil {
		return err
	}

	if stdoutMode {
		out := []byte(bodies[views[0].Name()])
		if o.format != "markdown" {
			if out, err = o.structuredOutput(instructions.ViewCollectionJSONBytes(result.included, views[0])); err != nil {
				return err
			}
		}
		return writeOutput(cmd.OutOrStdout(), out)
	}
	return writeTargets(cmd, files, bodies, s, o.dryRun)
}

// pendingWrite is the outcome of preflight for one target.
type pendingWrite struct {
	file     targetFile
	existing []byte // nil when the file does not exist
	content  []byte
}

func (p pendingWrite) action() string {
	switch {
	case p.existing == nil:
		return "create"
	case bytes.Equal(p.existing, p.content):
		return "unchanged"
	default:
		return "update"
	}
}

// writeTargets computes the new content of every target before modifying
// anything, so that a managed-section problem in one target leaves all
// targets untouched. It then writes changed files one by one.
func writeTargets(cmd *cobra.Command, files []targetFile, bodies map[string]string, s config.Settings, dryRun bool) error {
	stderr := cmd.ErrOrStderr()

	var pending []pendingWrite
	var failures int
	for _, f := range files {
		existing, err := repository.ReadExisting(f.path)
		if err == nil {
			var content []byte
			content, err = instructions.Apply(existing, bodies[f.view.Name()], applyOptions(s, f.target))
			pending = append(pending, pendingWrite{file: f, existing: existing, content: content})
		}
		if err != nil {
			fmt.Fprintf(stderr, "error: %s: %v\n", f.display, err)
			failures++
		}
	}
	if failures > 0 {
		return &exitError{code: ExitError, err: fmt.Errorf("%d target(s) cannot be updated; no files were modified", failures)}
	}

	if dryRun {
		var report strings.Builder
		for _, p := range pending {
			if action := p.action(); action == "unchanged" {
				fmt.Fprintf(&report, "%s: unchanged\n", p.file.display)
			} else {
				fmt.Fprintf(&report, "%s: would %s\n", p.file.display, action)
			}
		}
		report.WriteString("Dry run: no files were modified.\n")
		return writeOutput(cmd.OutOrStdout(), []byte(report.String()))
	}

	var written []string
	for _, p := range pending {
		action := p.action()
		if action == "unchanged" {
			fmt.Fprintf(stderr, "%s: unchanged\n", p.file.display)
			continue
		}
		if err := writeTarget(p); err != nil {
			msg := fmt.Errorf("%s: %w", p.file.display, err)
			if len(written) > 0 {
				msg = fmt.Errorf("%w (already written: %s)", msg, strings.Join(written, ", "))
			}
			return &exitError{code: ExitError, err: msg}
		}
		written = append(written, p.file.display)
		fmt.Fprintf(stderr, "%s: %sd\n", p.file.display, action)
	}
	return nil
}

// writeTarget writes one file after verifying that it was not changed since
// preflight read it.
func writeTarget(p pendingWrite) error {
	current, err := repository.ReadExisting(p.file.path)
	if err != nil {
		return err
	}
	if (current == nil) != (p.existing == nil) || !bytes.Equal(current, p.existing) {
		return fmt.Errorf("file changed while generating; re-run generate")
	}
	return repository.WriteFileAtomic(p.file.path, p.content)
}
