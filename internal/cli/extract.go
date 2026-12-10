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
		Long: `Extract reads one MADR document and prints its projection (title, source,
Decision Outcome, Consequences and Confirmation) to standard output.
Diagnostics go to standard error. Files are never modified.

Use "-" to read the document from standard input; --source-name then sets the
source identifier (default "stdin"). An ADR excluded by its status produces
empty Markdown output or JSON null, an informational diagnostic and exit
code 0.`,
		Example: `  adr-instructions extract docs/decisions/0001-use-postgresql.md
  adr-instructions extract docs/decisions/0001.md --format json | jq '.decision'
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
	o.addFormatFlag(cmd)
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

	var in inputs
	if readsStdin {
		in, err = readStdin(cmd.InOrStdin(), sourceName)
	} else {
		in, err = readFileInput(root, arg)
	}
	if err != nil {
		return err
	}

	p := policy(s)
	result := analyze(in, p)
	var adr *madr.ADR
	if len(result.included) == 1 {
		adr = &result.included[0]
	} else if len(result.all) == 1 {
		excluded := result.all[0]
		result.diags = append(result.diags, madr.Diagnostic{
			Code: "status-excluded", Severity: madr.Info, Source: excluded.Source,
			Message: fmt.Sprintf("ADR with status %q is excluded; use --include-non-accepted or --accepted-status to include it", excluded.Status.Label()),
		})
	}
	reportDiagnostics(cmd.ErrOrStderr(), result.diags)
	if err := gate(result.diags, false); err != nil {
		return err
	}

	var out []byte
	if o.format == "json" {
		out, err = instructions.DecisionJSONBytes(adr)
		if err != nil {
			return err
		}
	} else if adr != nil {
		out = []byte(instructions.ADRMarkdown(*adr, instructions.RenderOptions{ShowAllStatuses: s.IncludeNonAccepted}))
	}
	return writeOutput(cmd.OutOrStdout(), out)
}
