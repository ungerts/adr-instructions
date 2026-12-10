package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/ungerts/adr-instructions/internal/instructions"
	"github.com/ungerts/adr-instructions/internal/repository"
)

// maxDiffLines caps each diff printed by check --show-diff.
const maxDiffLines = 200

func newCheckCommand() *cobra.Command {
	var o options
	cmd := &cobra.Command{
		Use:   "check",
		Short: "Verify that instruction files match the current ADRs",
		Long: `Check runs the generation pipeline in memory and compares the result with the
instruction files on disk. Nothing is modified.

Only the managed section is compared (the whole file in replace-file mode);
edits outside the managed section are ignored, as are line-ending style and
surrounding whitespace.

Exit codes: 0 when every target is up to date, 2 when a target is missing or
stale (instruction drift), 1 for validation errors, malformed managed
sections, files without a managed section and other failures.`,
		Example: `  adr-instructions check
  adr-instructions check --target agents-md
  adr-instructions check --show-diff`,
		Args: args(cobra.NoArgs),
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runCheck(cmd, &o)
		},
	}
	o.addRootFlags(cmd)
	o.addSourceFlags(cmd, false)
	o.addTargetFlags(cmd)
	cmd.Flags().StringVar(&o.output, "output", "", "instruction file to check for a single target")
	o.addStatusFlags(cmd)
	o.addFailOnWarningsFlag(cmd)
	o.addWriteModeFlag(cmd)
	cmd.Flags().BoolVar(&o.showDiff, "show-diff", false, "print a unified diff for stale targets (capped at 200 lines each)")
	return cmd
}

func runCheck(cmd *cobra.Command, o *options) error {
	if o.output == "-" {
		return usageError("check compares instruction files; --output - is not supported")
	}
	root, s, err := o.settings(cmd)
	if err != nil {
		return err
	}
	if s.Source == "-" {
		return usageError("check does not read standard input")
	}
	in, err := readRepository(root, s)
	if err != nil {
		return err
	}
	files, err := planTargets(root, s, o.output, in)
	if err != nil {
		return err
	}

	result := analyze(in, policy(s))
	body := instructions.Markdown(result.included, instructions.RenderOptions{ShowAllStatuses: s.IncludeNonAccepted})
	result.diags = append(result.diags, targetDiagnostics(files, body, s.WriteMode)...)
	stderr := cmd.ErrOrStderr()
	reportDiagnostics(stderr, result.diags)
	if err := gate(result.diags, s.FailOnWarnings); err != nil {
		return err
	}

	var drift, failures int
	for _, f := range files {
		existing, err := repository.ReadExisting(f.path)
		if err != nil {
			fmt.Fprintf(stderr, "%s: error: %v\n", f.display, err)
			failures++
			continue
		}
		r := instructions.Check(existing, body, s.WriteMode)
		switch r.State {
		case instructions.Current:
			fmt.Fprintf(stderr, "%s: up to date\n", f.display)
		case instructions.Missing:
			fmt.Fprintf(stderr, "%s: missing\n", f.display)
			drift++
		case instructions.Stale:
			fmt.Fprintf(stderr, "%s: stale\n", f.display)
			drift++
			if o.showDiff {
				fmt.Fprint(stderr, instructions.UnifiedDiff(r.Actual+"\n", r.Expected+"\n",
					f.display+" (current)", f.display+" (expected)", maxDiffLines))
			}
		case instructions.Malformed:
			fmt.Fprintf(stderr, "%s: error: %v\n", f.display, r.Err)
			failures++
		case instructions.Uninitialized:
			fmt.Fprintf(stderr, "%s: error: file has no adr-instructions managed section\n", f.display)
			failures++
		}
	}

	switch {
	case failures > 0:
		return &exitError{code: ExitError, err: fmt.Errorf("%d target(s) cannot be checked", failures)}
	case drift > 0:
		return &exitError{code: ExitDrift, err: fmt.Errorf("%d target(s) out of date; run 'adr-instructions generate'", drift)}
	}
	return nil
}
