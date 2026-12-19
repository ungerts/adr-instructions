package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"unicode"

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
//   - text: "<severity>: <source>[:<line>]: <message> [<code>]", with control
//     characters escaped
//   - json: one JSON object per line (JSON Lines)
//   - github: GitHub Actions workflow commands (::error, ::warning, ::notice),
//     which show up as annotations on pull requests
func reportDiagnostics(cmd *cobra.Command, diags []madr.Diagnostic) {
	format, _ := cmd.Flags().GetString("diagnostics-format")
	writeDiagnostics(cmd.ErrOrStderr(), format, diags)
}

func writeDiagnostics(w io.Writer, format string, diags []madr.Diagnostic) {
	if format != diagJSON {
		diags = summarizeNoStatus(diags)
	}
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
			fmt.Fprintln(w, escapeControl(d.String()))
		}
	}
}

// escapeControl escapes control characters other than line breaks and tabs, so
// that ADR content quoted in a message cannot control the terminal.
func escapeControl(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case !unicode.IsControl(r) || r == '\n' || r == '\t':
			b.WriteRune(r)
		case r < 0x80:
			fmt.Fprintf(&b, `\x%02x`, r)
		default:
			fmt.Fprintf(&b, `\u%04x`, r)
		}
	}
	return b.String()
}

// noStatusSummaryThreshold is the number of no-status diagnostics above which
// the text and github formats report a single summary instead.
const noStatusSummaryThreshold = 5

// summarizeNoStatus replaces more than noStatusSummaryThreshold no-status
// diagnostics by one summary at the position of the first. A repository
// that does not use statuses at all would otherwise report one line per ADR
// and hide the findings that matter. The json format keeps every entry.
func summarizeNoStatus(diags []madr.Diagnostic) []madr.Diagnostic {
	var sources []string
	for _, d := range diags {
		if d.Code == "no-status" {
			sources = append(sources, d.Source)
		}
	}
	if len(sources) <= noStatusSummaryThreshold {
		return diags
	}
	summary := madr.Diagnostic{Code: "no-status", Severity: madr.Info, Message: fmt.Sprintf(
		"%d ADRs have no status in their frontmatter and are included by default (first: %s); "+
			"set missingStatus: exclude to exclude them, or use --diagnostics-format json to list every file",
		len(sources), strings.Join(sources[:3], ", "))}
	out := make([]madr.Diagnostic, 0, len(diags)-len(sources)+1)
	summarized := false
	for _, d := range diags {
		switch {
		case d.Code != "no-status":
			out = append(out, d)
		case !summarized:
			out = append(out, summary)
			summarized = true
		}
	}
	return out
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
