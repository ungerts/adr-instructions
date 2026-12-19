package cli

import (
	"encoding/json"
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

The comparison is exact: a target is up to date if and only if generate, with
the same settings, would leave the file unchanged. Edits outside the managed
section never cause drift, because generate preserves them. Views are
resolved exactly as by generate, so each target is compared with the content
of its own view.

With --format json, a report is written to standard output:
  {"upToDate": bool, "targets": [{"target", "path", "state", "message", "diff"}]}
where state is up-to-date, missing, stale, malformed, uninitialized or error,
and diff is set only with --show-diff.

Exit codes: 0 when every target is up to date, 2 when a target is missing or
stale (instruction drift), 1 for validation errors, malformed managed
sections, files without a managed section and other failures.`,
		Example: `  adr-instructions check
  adr-instructions check --target agents-md
  adr-instructions check --target review-context
  adr-instructions check --show-diff
  adr-instructions check --format json`,
		Args: args(cobra.NoArgs),
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runCheck(cmd, &o)
		},
	}
	o.addRootFlags(cmd)
	o.addSourceFlags(cmd, false)
	o.addInputFormatFlag(cmd)
	o.addTargetFlags(cmd)
	cmd.Flags().StringVar(&o.output, "output", "", "instruction file to check for a single target")
	cmd.Flags().StringVar(&o.format, "format", "text", "report format: text (standard error) or json (standard output)")
	o.addRenderFlags(cmd)
	o.addStatusFlags(cmd)
	o.addFailOnWarningsFlag(cmd)
	o.addViewFlag(cmd)
	cmd.Flags().BoolVar(&o.initialize, "initialize-managed-section", false, "expect generate to append a managed section to files that have none")
	o.addWriteModeFlag(cmd)
	cmd.Flags().BoolVar(&o.overwrite, "overwrite-existing-file", false, "expect generate to replace files that are not managed by adr-instructions")
	cmd.Flags().BoolVar(&o.showDiff, "show-diff", false, "include a unified diff for stale targets (capped at 200 lines each)")
	return cmd
}

// checkReport is the --format json output of check.
type checkReport struct {
	UpToDate bool          `json:"upToDate"`
	Targets  []targetCheck `json:"targets"`
}

type targetCheck struct {
	Target  string `json:"target"`
	Path    string `json:"path"`
	State   string `json:"state"`
	Message string `json:"message"`
	Diff    string `json:"diff,omitempty"`
}

func runCheck(cmd *cobra.Command, o *options) error {
	if o.format != "text" && o.format != "json" {
		return usageError("--format must be text or json, not %q", o.format)
	}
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
	views, err := assignViews(cmd, o, s, files)
	if err != nil {
		return err
	}

	result := analyze(in, s, views...)
	bodies := renderBodies(result.included, views, s)
	result.diags = append(result.diags, targetDiagnostics(files, bodies, s)...)
	reportDiagnostics(cmd, result.diags)
	if err := gate(result.diags, s.FailOnWarnings); err != nil {
		return err
	}

	report := checkReport{Targets: []targetCheck{}}
	var drift, failures int
	for _, f := range files {
		tc := targetCheck{Target: f.target.ID, Path: f.display}
		existing, err := repository.ReadExisting(f.path)
		if err != nil {
			tc.State, tc.Message = "error", err.Error()
			failures++
			report.Targets = append(report.Targets, tc)
			continue
		}
		r := instructions.Check(existing, bodies[f.view.Name()], applyOptions(s, f.target))
		tc.State = r.State.String()
		switch r.State {
		case instructions.Current:
			tc.Message = "up to date"
		case instructions.Missing:
			tc.Message = "file does not exist"
			drift++
		case instructions.Stale:
			tc.Message = "generated content differs; run 'adr-instructions generate'"
			drift++
			if o.showDiff {
				tc.Diff = instructions.DriftDiff(existing, r.Expected, f.display, maxDiffLines)
			}
		default:
			tc.Message = r.Err.Error()
			failures++
		}
		report.Targets = append(report.Targets, tc)
	}
	report.UpToDate = drift == 0 && failures == 0

	if o.format == "json" {
		data, err := json.MarshalIndent(report, "", "  ")
		if err != nil {
			return err
		}
		if err := writeOutput(cmd.OutOrStdout(), append(data, '\n')); err != nil {
			return err
		}
	} else {
		stderr := cmd.ErrOrStderr()
		for _, tc := range report.Targets {
			switch tc.State {
			case "up-to-date":
				fmt.Fprintf(stderr, "%s: up to date\n", tc.Path)
			case "missing", "stale":
				fmt.Fprintf(stderr, "%s: %s\n", tc.Path, tc.State)
			default:
				fmt.Fprintf(stderr, "%s: error: %s\n", tc.Path, tc.Message)
			}
			fmt.Fprint(stderr, tc.Diff)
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
