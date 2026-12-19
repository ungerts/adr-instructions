package instructions

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/ungerts/adr-instructions/internal/madr"
)

// LegacyViewID identifies the built-in view that reproduces the original
// projection (Decision Outcome, Consequences and Confirmation) byte for byte.
// It is reserved and cannot be redefined.
const LegacyViewID = "legacy"

// View is a named, declarative projection of ADRs: it selects which
// recognised sections are delivered. Views are independent of targets, which
// decide where the instructions are written.
//
// The zero value is the legacy view.
type View struct {
	ID          string
	Description string
	// Include lists the configured sections in the configured order. The
	// mandatory sections need not be listed (see Selection).
	Include []madr.SectionID
}

// LegacyView returns the built-in legacy view.
func LegacyView() View {
	return View{ID: LegacyViewID, Description: "Decision Outcome, Consequences and Confirmation (built-in default)"}
}

// IsLegacy reports whether v is the legacy view.
func (v View) IsLegacy() bool { return v.ID == "" || v.ID == LegacyViewID }

// Name returns the view identifier, "legacy" for the zero value.
func (v View) Name() string {
	if v.IsLegacy() {
		return LegacyViewID
	}
	return v.ID
}

// mandatory lists the sections that every named view selects, in order.
var mandatory = []madr.SectionID{madr.SectionDecision, madr.SectionConsequences, madr.SectionConstraints}

// Selection returns the effective, ordered section selection: for the legacy
// view decision, consequences and confirmation; for a named view decision,
// consequences and constraints, followed by the configured sections in their
// configured order without duplicates. Mandatory sections are selected even
// when a document does not contain them.
func (v View) Selection() []madr.SectionID {
	if v.IsLegacy() {
		return slices.Clone(madr.LegacySelection)
	}
	sel := slices.Clone(mandatory)
	for _, id := range v.Include {
		if !slices.Contains(sel, id) {
			sel = append(sel, id)
		}
	}
	return sel
}

var viewIDPattern = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

// ValidateViewID checks a view identifier: a lower-case letter followed by
// lower-case letters, digits and hyphens.
func ValidateViewID(id string) error {
	if !viewIDPattern.MatchString(id) {
		return fmt.Errorf("view id %q must start with a lower-case letter and consist of lower-case letters, digits and hyphens", id)
	}
	return nil
}

// LookupView resolves a view identifier: "legacy" or one of views.
func LookupView(id string, views map[string]View) (View, error) {
	if id == LegacyViewID {
		return LegacyView(), nil
	}
	if v, ok := views[id]; ok {
		return v, nil
	}
	return View{}, fmt.Errorf("unknown view %q (available: %s)", id, strings.Join(ViewIDs(views), ", "))
}

// ViewIDs returns "legacy" followed by the identifiers of views, sorted.
func ViewIDs(views map[string]View) []string {
	ids := make([]string, 0, len(views))
	for id := range views {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return append([]string{LegacyViewID}, ids...)
}

// Projection is the content of one ADR selected by a view: the metadata of
// the ADR and the selected sections in selection order. Sections that are
// absent or empty in the source have empty content. Markdown and JSON are
// rendered from the same projection.
type Projection struct {
	ADR      madr.ADR
	View     View
	Sections []ProjectedSection
}

// ProjectedSection is one selected section.
type ProjectedSection struct {
	ID      madr.SectionID
	Content string
}

// Project selects the sections of a view from a parsed document. Content is
// copied verbatim; unselected sections are not part of the result.
func Project(d madr.Document, v View) Projection {
	p := Projection{ADR: d.ADR, View: v}
	for _, id := range v.Selection() {
		p.Sections = append(p.Sections, ProjectedSection{ID: id, Content: d.Section(id)})
	}
	return p
}

// Content returns the content of a selected section, or "" when the section
// is not selected or empty.
func (p Projection) Content(id madr.SectionID) string {
	for _, s := range p.Sections {
		if s.ID == id {
			return s.Content
		}
	}
	return ""
}

// ProjectedADR returns the ADR of a document for validating a view: the
// parsed ADR with the parse findings of the sections the view selects, so
// that content findings refer only to delivered content. For the legacy view
// it equals the parsed ADR. It is not meant for rendering.
func ProjectedADR(d madr.Document, v View) madr.ADR {
	a := d.ADR
	a.Findings = d.Findings(v.Selection())
	a.References = d.References(v.Selection())
	return a
}

// CheckProjection reports errors that make a document unsafe to project
// with a view: selected additional sections that occur more than once
// (duplicate-section), selected sections that leave a block open
// (unclosed-block), and metadata or selected content that contains a
// managed-section marker (managed-marker-in-content).
func CheckProjection(d madr.Document, v View) []madr.Diagnostic {
	sel := v.Selection()
	if diags := d.CheckSelection(sel); len(diags) > 0 {
		return diags
	}
	fields := metadataFields(d.ADR)
	for _, id := range sel {
		fields = append(fields, d.Section(id))
	}
	return markerCheck(d.Source, fields)
}

// sectionHeading returns the generated heading of a section in a named view.
// Explanatory sections are marked as background; evaluated alternatives are
// marked as not approved.
func sectionHeading(id madr.SectionID) string {
	switch id {
	case madr.SectionDecision:
		return "Decision"
	case madr.SectionContext, madr.SectionDecisionDrivers, madr.SectionMoreInformation:
		return madr.DefaultHeading(id) + " (background)"
	case madr.SectionConsideredOptions, madr.SectionProsAndCons:
		return madr.DefaultHeading(id) + " (background, not approved)"
	}
	return madr.DefaultHeading(id)
}
