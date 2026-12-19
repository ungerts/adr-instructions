package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/ungerts/adr-instructions/internal/instructions"
	"github.com/ungerts/adr-instructions/internal/madr"
)

func newExtractCommand() *cobra.Command {
	var o options
	cmd := &cobra.Command{
		Use:   "extract <file | ->",
		Short: "Print the agent-relevant projection of one ADR",
		Long: `Extract reads one ADR and prints its projection (title, source, Decision
Outcome, Consequences and Confirmation) to standard output.
Diagnostics go to standard error. Files are never modified.

Use "-" to read the document from standard input; --source-name then sets the
source identifier (default "stdin"). An ADR excluded by its status produces
empty Markdown output or JSON/YAML null, an informational diagnostic and exit
code 0.

A .yaml or .yml file is read as YADR, any other file as MADR; standard input
is MADR unless configured otherwise. --input-format overrides this. --format
selects the output format only: YAML output has the same fields as JSON and is
not a YADR document.

--view selects the sections to print (default: defaultView from the
configuration, else legacy). Request a compact view first and a more
comprehensive one when more rationale is needed; both come from the same ADR.`,
		Example: `  adr-instructions extract docs/decisions/0001-use-postgresql.md
  adr-instructions extract docs/decisions/0001.md --format json | jq '.decision'
  adr-instructions extract docs/decisions/0002.yaml --format yaml
  cat docs/decisions/0002.yaml | adr-instructions extract - --input-format yadr
  adr-instructions extract docs/decisions/0001.md --view implementation
  adr-instructions extract docs/decisions/0001.md --view review --format json
  git show HEAD:docs/decisions/0001.md | adr-instructions extract - --view review --source-name docs/decisions/0001.md
  cat docs/decisions/0001.md | adr-instructions extract -
  git show HEAD:docs/decisions/0001.md | adr-instructions extract - --source-name docs/decisions/0001.md`,
		Args: args(cobra.ExactArgs(1)),
		RunE: func(cmd *cobra.Command, a []string) error {
			return runExtract(cmd, &o, a[0])
		},
	}
	o.addRootFlags(cmd)
	o.addSourceNameFlag(cmd)
	o.addStatusFlags(cmd)
	o.addInputFormatFlag(cmd)
	o.addFormatFlag(cmd)
	o.addRenderFlags(cmd)
	o.addViewFlag(cmd)
	cmd.Flags().StringVar(&o.output, "output", "-", `output destination; only "-" (standard output) is supported`)
	return cmd
}

func runExtract(cmd *cobra.Command, o *options, arg string) error {
	if o.output != "-" {
		return usageError(`extract writes only to standard output (--output -); use shell redirection to save the result`)
	}
	if err := o.checkFormat(); err != nil {
		return err
	}
	readsStdin := arg == "-"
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
	if readsStdin {
		in, err = readStdin(cmd.InOrStdin(), s, sourceName)
	} else {
		in, err = readFileInput(root, arg, s, cmd.Flags().Changed("input-format"))
	}
	if err != nil {
		return err
	}

	result := analyze(in, s, view)
	var adr *madr.Document
	if len(result.included) == 1 {
		adr = &result.included[0]
	} else if len(result.all) == 1 {
		excluded := result.all[0]
		msg := fmt.Sprintf("ADR with status %q is excluded; use --include-non-accepted or --accepted-status to include it", excluded.Status.Label())
		if excluded.Status.Class == madr.StatusMissing {
			msg = "ADR without status is excluded; use --missing-status include or --include-non-accepted to include it"
		}
		result.diags = append(result.diags, madr.Diagnostic{
			Code: "status-excluded", Severity: madr.Info, Source: excluded.Source, Message: msg,
		})
	}
	reportDiagnostics(cmd, result.diags)
	if err := gate(result.diags, false); err != nil {
		return err
	}

	var out []byte
	if o.format != "markdown" {
		out, err = o.structuredOutput(instructions.ViewDecisionJSONBytes(adr, view))
		if err != nil {
			return err
		}
	} else if adr != nil {
		out = []byte(instructions.ViewADRMarkdown(*adr, view, renderOptions(s)))
	}
	return writeOutput(cmd.OutOrStdout(), out)
}
