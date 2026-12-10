// Package madr parses Markdown Architecture Decision Records (MADR 4.x) and
// validates them. It is independent of the filesystem, the CLI and output
// targets: callers hand in document bytes together with a source identifier.
package madr

import (
	"fmt"
	"strings"
)

// ADR is the agent-relevant projection of one MADR document.
//
// Decision, Consequences and Confirmation hold the original Markdown of the
// corresponding sections, sliced from the source document by line range with
// leading and trailing blank lines removed and line endings normalised to LF.
// An empty string means the section is absent or has no content.
type ADR struct {
	Title        string
	Status       Status
	Source       string
	Decision     string
	Consequences string
	Confirmation string
}

// Severity classifies a diagnostic.
type Severity int

// Severities, ordered from least to most severe.
const (
	Info Severity = iota
	Warning
	Error
)

// String returns the lower-case name used in diagnostic output.
func (s Severity) String() string {
	switch s {
	case Info:
		return "info"
	case Warning:
		return "warning"
	case Error:
		return "error"
	default:
		return fmt.Sprintf("severity(%d)", int(s))
	}
}

// Diagnostic is a structured validation finding.
type Diagnostic struct {
	// Code is a stable, machine-readable identifier such as "missing-h1".
	Code     string
	Severity Severity
	// Source identifies the affected document; empty for findings that are
	// not tied to a single document.
	Source string
	// Line is the 1-based line in the source document, or 0 when unknown.
	Line    int
	Message string
}

// String formats the diagnostic as a single human-readable entry.
func (d Diagnostic) String() string {
	var b strings.Builder
	b.WriteString(d.Severity.String())
	b.WriteString(": ")
	if d.Source != "" {
		b.WriteString(d.Source)
		if d.Line > 0 {
			fmt.Fprintf(&b, ":%d", d.Line)
		}
		b.WriteString(": ")
	}
	b.WriteString(d.Message)
	b.WriteString(" [")
	b.WriteString(d.Code)
	b.WriteString("]")
	return b.String()
}

// Counts returns the number of error and warning diagnostics.
func Counts(diags []Diagnostic) (errors, warnings int) {
	for _, d := range diags {
		switch d.Severity {
		case Error:
			errors++
		case Warning:
			warnings++
		}
	}
	return errors, warnings
}

// HasErrors reports whether diags contains at least one error.
func HasErrors(diags []Diagnostic) bool {
	errs, _ := Counts(diags)
	return errs > 0
}
