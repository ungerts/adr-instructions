package madr

import (
	"fmt"
	"path"
	"strings"
)

// Validate reports findings for successfully parsed ADRs that depend on the
// status policy or on the whole collection. adrs must be in a deterministic
// order (discovery order); the diagnostics follow that order, with
// collection-level findings last.
//
// Per document:
//   - no-status (info): included ADR without status.
//   - custom-status (info): included ADR with an unrecognised status, i.e.
//     one that was listed in the accepted statuses explicitly.
//   - unknown-status (warning): excluded ADR with an unrecognised status.
//   - qualified-status (info): ADR whose status keyword is preceded by a
//     qualifier such as "partially", included or not.
//   - contradictory-status (warning): included ADR whose accepted status also
//     says superseded, deprecated or rejected.
//   - empty-decision-outcome (warning): included ADR whose Decision Outcome,
//     Consequences and Confirmation are all empty.
//   - the findings recorded by Parse (relative-link, heading-level-conflict,
//     misplaced-subsection, unknown-section, missing-chosen-option), for
//     included ADRs.
//
// Collection (all parsed ADRs, regardless of status):
//   - duplicate-identifier (warning): several files share the leading digits
//     of their file name.
//   - duplicate-title (warning): several ADRs share a title, compared
//     case-insensitively.
//   - conflicting-reference (warning): included ADRs define the same link
//     reference with different destinations.
func Validate(adrs []ADR, p Policy) []Diagnostic {
	var diags []Diagnostic
	for _, a := range adrs {
		included := p.Includes(a.Status)
		statusPlace, outcome := "frontmatter", "'## Decision Outcome' section"
		if a.format == FormatYADR {
			statusPlace, outcome = "metadata", "'decision-outcome'"
		}
		switch {
		case included && a.Status.Class == StatusMissing:
			diags = append(diags, Diagnostic{Code: "no-status", Severity: Info, Source: a.Source,
				Message: "ADR has no status in its " + statusPlace + " and is included by default"})
		case included && a.Status.Class == StatusUnrecognized:
			reason := "it is an accepted status"
			if p.IncludeNonAccepted && !p.accepts(a.Status) {
				reason = "non-accepted ADRs are included"
			}
			diags = append(diags, Diagnostic{Code: "custom-status", Severity: Info, Source: a.Source,
				Message: fmt.Sprintf("ADR has non-standard status %q and is included because %s", a.Status.Raw, reason)})
		case !included && a.Status.Class == StatusUnrecognized:
			diags = append(diags, Diagnostic{Code: "unknown-status", Severity: Warning, Source: a.Source,
				Message: fmt.Sprintf("ADR has unknown status %q and is excluded; add it to the accepted statuses to include it", a.Status.Raw)})
		case a.Status.Qualifier != "":
			effect := "excluded; add the full status value to the accepted statuses to include it"
			if included {
				effect = "included"
			}
			diags = append(diags, Diagnostic{Code: "qualified-status", Severity: Info, Source: a.Source,
				Message: fmt.Sprintf("ADR has the qualified status %q, which is treated as %s and %s", a.Status.Raw, a.Status.Class, effect)})
		}
		if included && a.Status.Contradictory() && !p.listsValue(a.Status) {
			diags = append(diags, Diagnostic{Code: "contradictory-status", Severity: Warning, Source: a.Source,
				Message: fmt.Sprintf("ADR has the status %q, which starts with 'accepted' and is therefore included, although it also says that the decision is not in force; state one status", a.Status.Raw)})
		}
		if included && a.Decision == "" && a.Consequences == "" && a.Confirmation == "" {
			diags = append(diags, Diagnostic{Code: "empty-decision-outcome", Severity: Warning, Source: a.Source,
				Message: "ADR has an empty " + outcome})
		}
		if included {
			diags = append(diags, a.Findings...)
		}
	}

	diags = append(diags, duplicates(adrs, "duplicate-identifier", "ADR identifier", identifier)...)
	diags = append(diags, duplicates(adrs, "duplicate-title", "ADR title", func(a ADR) string {
		return strings.ToLower(strings.TrimSpace(a.Title))
	})...)
	diags = append(diags, conflictingReferences(adrs, p)...)
	return diags
}

// identifier returns the leading digits of the file name of a source, or "".
func identifier(a ADR) string {
	name := path.Base(a.Source)
	end := 0
	for end < len(name) && name[end] >= '0' && name[end] <= '9' {
		end++
	}
	return name[:end]
}

func duplicates(adrs []ADR, code, what string, key func(ADR) string) []Diagnostic {
	var order []string
	groups := map[string][]ADR{}
	for _, a := range adrs {
		k := key(a)
		if k == "" {
			continue
		}
		if _, seen := groups[k]; !seen {
			order = append(order, k)
		}
		groups[k] = append(groups[k], a)
	}
	var diags []Diagnostic
	for _, k := range order {
		group := groups[k]
		if len(group) < 2 {
			continue
		}
		label := k
		if code == "duplicate-title" {
			label = group[0].Title
		}
		var b strings.Builder
		fmt.Fprintf(&b, "duplicate %s %q in %d files:", what, label, len(group))
		for _, a := range group {
			b.WriteString("\n  - ")
			b.WriteString(a.Source)
		}
		diags = append(diags, Diagnostic{Code: code, Severity: Warning, Message: b.String()})
	}
	return diags
}
