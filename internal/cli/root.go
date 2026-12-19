// Package cli implements the adr-instructions command-line interface: Cobra
// commands, flag and configuration resolution, standard streams and exit
// codes. Domain logic lives in the madr and instructions packages.
package cli

import (
	"errors"
	"fmt"
	"io"
	"runtime/debug"
	"strings"

	"github.com/spf13/cobra"
)

// version is set at build time with
// -ldflags "-X github.com/ungerts/adr-instructions/internal/cli.version=v1.2.3".
var version = "dev"

// Exit codes.
const (
	ExitOK    = 0
	ExitError = 1
	ExitDrift = 2
)

// Version returns the version reported by --version. A release build reports
// the injected version; a binary installed with "go install module@version"
// reports the module version; a local build reports "dev".
func Version() string {
	if version != "dev" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return version
}

// NewRootCommand creates a fresh command tree.
func NewRootCommand() *cobra.Command {
	root := &cobra.Command{
		Use:   "adr-instructions",
		Short: "Turn architecture decision records (MADR, YADR) into agent instructions",
		Long: `adr-instructions projects Architecture Decision Records in Markdown (MADR) or
YAML (YADR) into concise, deterministic architecture instructions for AI
coding agents.

ADRs are the single source of truth. The generated instructions are a
structural projection of each decision's title, status, Decision Outcome,
Consequences and Confirmation, copied verbatim. Nothing is summarised,
paraphrased or inferred, and no network access or language model is used.

Views select which ADR sections are delivered, for example more rationale for
a planning agent or patterns and anti-patterns for an implementation agent.
They are defined in the configuration file and chosen with --view or per
target; the built-in "legacy" view is the default projection above. "views list"
shows the available views.

Use "-" as a file argument to read a single ADR from standard input.`,
		Example: `  adr-instructions extract docs/decisions/0001-use-postgresql.md
  cat docs/decisions/0001.md | adr-instructions extract - --format json
  adr-instructions generate --target agents-md --target claude-code
  adr-instructions generate --output -
  adr-instructions generate --output - --view implementation
  adr-instructions views list --format json
  adr-instructions check
  adr-instructions validate --fail-on-warnings`,
		Version:       Version(),
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.PersistentFlags().String("diagnostics-format", diagText, "diagnostics format on standard error: text, json (JSON Lines) or github (GitHub Actions annotations)")
	root.PersistentPreRunE = func(cmd *cobra.Command, _ []string) error {
		format, _ := cmd.Flags().GetString("diagnostics-format")
		return validateDiagnosticsFormat(format)
	}
	root.SetVersionTemplate("adr-instructions {{.Version}}\n")
	root.SetFlagErrorFunc(func(_ *cobra.Command, err error) error {
		return usageError("%v", err)
	})
	root.AddCommand(newExtractCommand(), newGenerateCommand(), newCheckCommand(), newValidateCommand(), newViewsCommand())
	return root
}

// Execute runs the CLI with the given arguments and streams and returns the
// process exit code. Errors are reported once, on stderr.
func Execute(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	root := NewRootCommand()
	root.SetArgs(args)
	root.SetIn(stdin)
	root.SetOut(stdout)
	root.SetErr(stderr)

	cmd, err := root.ExecuteC()
	if err == nil {
		return ExitOK
	}

	var exit *exitError
	if !errors.As(err, &exit) {
		exit = &exitError{code: ExitError, err: err, usage: strings.HasPrefix(err.Error(), "unknown command")}
	}
	if exit.err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", exit.err)
	}
	if exit.usage {
		fmt.Fprintf(stderr, "Run '%s --help' for usage.\n", cmd.CommandPath())
	}
	return exit.code
}

// exitError carries the exit code of a failed command. A nil err means the
// failure has already been reported.
type exitError struct {
	code  int
	err   error
	usage bool
}

func (e *exitError) Error() string {
	if e.err == nil {
		return fmt.Sprintf("exit status %d", e.code)
	}
	return e.err.Error()
}

func (e *exitError) Unwrap() error { return e.err }

// usageError reports invalid arguments or flag combinations.
func usageError(format string, args ...any) error {
	return &exitError{code: ExitError, err: fmt.Errorf(format, args...), usage: true}
}

// args wraps a Cobra argument validator so that violations are usage errors.
func args(validate cobra.PositionalArgs) cobra.PositionalArgs {
	return func(cmd *cobra.Command, a []string) error {
		if err := validate(cmd, a); err != nil {
			return usageError("%v", err)
		}
		return nil
	}
}
