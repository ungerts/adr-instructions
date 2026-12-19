// Package madr parses Architecture Decision Records in Markdown (MADR 4.x) or
// YAML (YADR) into one canonical model and validates them. It is independent of the filesystem, the CLI and output
// targets: callers hand in document bytes together with a source identifier.
package madr

import (
	"fmt"
	"strings"
)

// ADR is the agent-relevant projection of one ADR document.
//
// Decision, Consequences and Confirmation hold the original Markdown of the
// corresponding sections, sliced from the source document by line range with
// leading and trailing blank lines removed and line endings normalised to LF.
// An empty string means the section is absent or has no content. For YADR they
// hold the Markdown composed from the decoded values (see ParseYADR).
type ADR struct {
	Title        string
	Status       Status
	Source       string
	Decision     string
	Consequences string
	Confirmation string

	// Date and DecisionMakers are the frontmatter values "date" and
	// "decision-makers", as written; empty when absent.
	Date           string
	DecisionMakers []string

	// Findings are content warnings about the selected sections (for example
	// relative links). They are reported by Validate for included ADRs only.
	Findings []Diagnostic

	// References are the link definitions in the selected sections; nil when
	// there are none. Validate compares them across included ADRs.
	References []Reference

	// format is the concrete syntax of the source, "" for MADR. It only
	// selects the wording of diagnostics.
	format Format
}

// Options configures parsing. The zero value uses the English MADR section
// names.
type Options struct {
	// DecisionOutcome, Consequences and Confirmation list the accepted names
	// of the respective sections. An empty list means the MADR default.
	DecisionOutcome []string
	Consequences    []string
	Confirmation    []string

	// Additional lists the accepted names of the additional H2 sections (see
	// AdditionalSectionIDs) by identifier. A missing or empty entry means the
	// default heading name (DefaultHeading).
	Additional map[SectionID][]string

	// ChosenOption lists the prefixes with which the lead text of Decision
	// Outcome is expected to start (MADR: `Chosen option: "…", because …`).
	// nil means DefaultChosenOptionPrefixes; an empty, non-nil list disables
	// the missing-chosen-option check.
	ChosenOption []string

	// ConsequenceParts lists the names of H3 subsections of Decision Outcome
	// that hold a part of the consequences, as in MADR 2.x ("Positive
	// Consequences", "Negative Consequences"). nil means
	// DefaultConsequenceParts; an empty, non-nil list disables them.
	ConsequenceParts []string

	// Subsections decides what happens with H3 subsections of Decision
	// Outcome that are neither Consequences, a consequence part nor
	// Confirmation. The zero value ignores them and reports each one as an
	// unknown-subsection warning.
	Subsections SubsectionMode
}

// SubsectionMode decides how unknown H3 subsections of Decision Outcome are
// handled.
type SubsectionMode int

// Subsection modes.
const (
	// SubsectionsIgnore leaves unknown subsections out of the projection and
	// reports them (unknown-subsection).
	SubsectionsIgnore SubsectionMode = iota
	// SubsectionsInclude appends unknown subsections to the decision, each
	// under a generated level-5 heading with the original heading text.
	SubsectionsInclude
)

// ParseSubsectionMode parses "ignore" or "include".
func ParseSubsectionMode(s string) (SubsectionMode, error) {
	switch s {
	case "ignore":
		return SubsectionsIgnore, nil
	case "include":
		return SubsectionsInclude, nil
	}
	return SubsectionsIgnore, fmt.Errorf("must be ignore or include, not %q", s)
}

// DefaultConsequenceParts are the consequence part names used when
// Options.ConsequenceParts is nil.
var DefaultConsequenceParts = []string{"Positive Consequences", "Negative Consequences"}

// consequenceParts returns the effective consequence part names. A default
// name that is also configured for Decision Outcome, Consequences or
// Confirmation is dropped, so configurations written before consequence
// parts existed keep their meaning.
func (o Options) consequenceParts() []string {
	if o.ConsequenceParts != nil {
		return o.ConsequenceParts
	}
	d, c, f := o.names()
	var parts []string
	for _, p := range DefaultConsequenceParts {
		if !matchesName(p, d) && !matchesName(p, c) && !matchesName(p, f) {
			parts = append(parts, p)
		}
	}
	return parts
}

// Default section names.
const (
	DefaultDecisionOutcome = "Decision Outcome"
	DefaultConsequences    = "Consequences"
	DefaultConfirmation    = "Confirmation"
)

// DefaultChosenOptionPrefixes are the prefixes accepted for the chosen option
// when Options.ChosenOption is nil.
var DefaultChosenOptionPrefixes = []string{"Chosen option", "Chosen alternative", "Selected option"}

func (o Options) chosenOptionPrefixes() []string {
	if o.ChosenOption == nil {
		return DefaultChosenOptionPrefixes
	}
	return o.ChosenOption
}

func (o Options) names() (decision, consequences, confirmation []string) {
	pick := func(names []string, def string) []string {
		if len(names) == 0 {
			return []string{def}
		}
		return names
	}
	return pick(o.DecisionOutcome, DefaultDecisionOutcome),
		pick(o.Consequences, DefaultConsequences),
		pick(o.Confirmation, DefaultConfirmation)
}

// additionalNames returns the accepted names of an additional section and
// whether they were configured explicitly.
func (o Options) additionalNames(id SectionID) (names []string, explicit bool) {
	if names := o.Additional[id]; len(names) > 0 {
		return names, true
	}
	return []string{DefaultHeading(id)}, false
}

// Validate reports empty names, names used for more than one section and
// unknown additional section identifiers.
//
// A default name of an additional section that equals a configured name of
// Decision Outcome, Consequences or Confirmation is not a conflict: the
// legacy section takes precedence, so existing configurations stay valid.
func (o Options) Validate() error {
	seen := map[string]string{}
	d, c, f := o.names()
	for _, group := range []struct {
		section string
		names   []string
	}{{"decisionOutcome", d}, {"consequences", c}, {"confirmation", f}, {"consequenceParts", o.consequenceParts()}} {
		for _, name := range group.names {
			n := normalizeHeading(name)
			if n == "" {
				return fmt.Errorf("%s: section names must not be empty", group.section)
			}
			if other, ok := seen[n]; ok {
				if other == group.section && group.section == "consequenceParts" {
					return fmt.Errorf("consequenceParts: name %q is listed more than once", name)
				}
				if other != group.section {
					return fmt.Errorf("section name %q is used for both %s and %s", name, other, group.section)
				}
			}
			seen[n] = group.section
		}
	}
	for id := range o.Additional {
		if IsCore(id) || DefaultHeading(id) == "" {
			return fmt.Errorf("unknown additional section %q", id)
		}
	}
	for _, id := range AdditionalSectionIDs() {
		names, explicit := o.additionalNames(id)
		for _, name := range names {
			n := normalizeHeading(name)
			if n == "" {
				return fmt.Errorf("%s: section names must not be empty", id)
			}
			other, ok := seen[n]
			if ok && other != string(id) && (explicit || !isLegacyGroup(other)) {
				return fmt.Errorf("section name %q is used for both %s and %s", name, other, id)
			}
			if !ok {
				seen[n] = string(id)
			}
		}
	}
	for _, prefix := range o.ChosenOption {
		if normalizeHeading(prefix) == "" {
			return fmt.Errorf("chosenOption: prefixes must not be empty")
		}
	}
	return nil
}

func isLegacyGroup(section string) bool {
	return section == "decisionOutcome" || section == "consequences" || section == "confirmation" || section == "consequenceParts"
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
