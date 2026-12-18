package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/ungerts/adr-instructions/internal/madr"
)

// Diagnostics formats.
const (
	diagText   = "text"
	diagJSON   = "json"
	diagGitHub = "github"
)

func validateDiagnosticsFormat(format string) error {
	switch format {
	case diagText, diagJSON, diagGitHub:
		return nil
	}
	return usageError("--diagnostics-format must be text, json or github, not %q", format)
}

// diagnosticJSON is one line of --diagnostics-format json output.
type diagnosticJSON struct {
	Severity string `json:"severity"`
	Code     string `json:"code"`
	Source   string `json:"source"`
	Line     int    `json:"line"`
	Message  string `json:"message"`
}

// reportDiagnostics writes diagnostics to the command's stderr in the format
// selected with --diagnostics-format:
//
//   - text: "<severity>: <source>[:<line>]: <message> [<code>]"
//   - json: one JSON object per line (JSON Lines)
//   - github: GitHub Actions workflow commands (::error, ::warning, ::notice),
//     which show up as annotations on pull requests
func reportDiagnostics(cmd *cobra.Command, diags []madr.Diagnostic) {
	format, _ := cmd.Flags().GetString("diagnostics-format")
	writeDiagnostics(cmd.ErrOrStderr(), format, diags)
}

func writeDiagnostics(w io.Writer, format string, diags []madr.Diagnostic) {
	for _, d := range diags {
		switch format {
		case diagJSON:
			data, _ := json.Marshal(diagnosticJSON{
				Severity: d.Severity.String(), Code: d.Code, Source: d.Source, Line: d.Line, Message: d.Message,
			})
			fmt.Fprintf(w, "%s\n", data)
		case diagGitHub:
			fmt.Fprintln(w, githubAnnotation(d))
		default:
			fmt.Fprintln(w, d.String())
		}
	}
}

// githubAnnotation formats d as a GitHub Actions workflow command.
func githubAnnotation(d madr.Diagnostic) string {
	command := "notice"
	switch d.Severity {
	case madr.Error:
		command = "error"
	case madr.Warning:
		command = "warning"
	}
	var props []string
	if d.Source != "" {
		props = append(props, "file="+escapeProperty(d.Source))
		if d.Line > 0 {
			props = append(props, fmt.Sprintf("line=%d", d.Line))
		}
	}
	props = append(props, "title="+escapeProperty(d.Code))
	return "::" + command + " " + strings.Join(props, ",") + "::" + escapeData(d.Message)
}

func escapeData(s string) string {
	return strings.NewReplacer("%", "%25", "\r", "%0D", "\n", "%0A").Replace(s)
}

func escapeProperty(s string) string {
	return strings.NewReplacer("%", "%25", "\r", "%0D", "\n", "%0A", ":", "%3A", ",", "%2C").Replace(s)
}
