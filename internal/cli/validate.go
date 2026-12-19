package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/ungerts/adr-instructions/internal/madr"
)

func newValidateCommand() *cobra.Command {
	var o options
	cmd := &cobra.Command{
		Use:   "validate [file | -]",
		Short: "Validate ADRs without generating instructions",
		Long: `Validate parses and validates ADRs and reports diagnostics on standard error.
Nothing is written to standard output and no file is modified.

Without an argument, every ADR in the source directory is validated. With a
file argument, or "-" for standard input, only that document is validated.

Directories and standard input are read as MADR unless inputFormats or
--input-format says otherwise; a file argument ending in .yaml or .yml is YADR.

Content diagnostics refer to the sections selected by the view: --view, else
defaultView, else legacy. Target bindings and instruction files are not read.

Target-dependent diagnostics (line-threshold-exceeded,
overlapping-copilot-instructions) are reported only by generate and check.`,
		Example: `  adr-instructions validate
  adr-instructions validate --source docs/decisions --fail-on-warnings
  adr-instructions validate docs/decisions/0001.md
  adr-instructions validate --input-format madr --input-format yadr
  adr-instructions validate --view architecture
  cat docs/decisions/0001.md | adr-instructions validate - --source-name docs/decisions/0001.md`,
		Args: args(cobra.MaximumNArgs(1)),
		RunE: func(cmd *cobra.Command, a []string) error {
			return runValidate(cmd, &o, a)
		},
	}
	o.addRootFlags(cmd)
	o.addSourceFlags(cmd, true)
	o.addInputFormatFlag(cmd)
	o.addSourceNameFlag(cmd)
	o.addStatusFlags(cmd)
	o.addFailOnWarningsFlag(cmd)
	o.addViewFlag(cmd)
	return cmd
}

func runValidate(cmd *cobra.Command, o *options, a []string) error {
	if len(a) == 1 {
		for _, flag := range []string{"source", "include", "exclude", "allow-empty"} {
			if cmd.Flags().Changed(flag) {
				return usageError("--%s cannot be combined with a file argument", flag)
			}
		}
	}
	readsStdin := (len(a) == 1 && a[0] == "-") || (len(a) == 0 && o.source == "-")
	sourceName, err := o.stdinSourceName(cmd, readsStdin)
	if err != nil {
		return err
	}
	root, s, err := o.settings(cmd)
	if err != nil {
		return err
	}
	view, err := o.commandView(cmd, s)
	if err != nil {
		return err
	}
	if err := checkCompatibility(s, view, ""); err != nil {
		return err
	}

	var in inputs
	switch {
	case readsStdin:
		in, err = readStdin(cmd.InOrStdin(), s, sourceName)
	case len(a) == 1:
		in, err = readFileInput(root, a[0], s, cmd.Flags().Changed("input-format"))
	default:
		in, err = readRepository(root, s)
	}
	if err != nil {
		return err
	}

	result := analyze(in, s, view)
	stderr := cmd.ErrOrStderr()
	reportDiagnostics(cmd, result.diags)
	errs, warns := madr.Counts(result.diags)
	fmt.Fprintf(stderr, "Validated %d ADR file(s): %d error(s), %d warning(s).\n", len(in.docs), errs, warns)
	return gate(result.diags, s.FailOnWarnings)
}
