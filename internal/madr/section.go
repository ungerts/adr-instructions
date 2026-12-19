package madr

import (
	"fmt"
	"slices"
	"sort"
	"strings"
)

// SectionID is the stable, language-independent identifier of a recognised
// ADR section. Section identifiers are used by views to select content; the
// heading names that identify a section in a document are configured
// separately (Options).
type SectionID string

// Section identifiers of the standard MADR sections.
const (
	SectionContext           SectionID = "context"
	SectionDecisionDrivers   SectionID = "decisionDrivers"
	SectionConsideredOptions SectionID = "consideredOptions"
	SectionDecision          SectionID = "decision"
	SectionConsequences      SectionID = "consequences"
	SectionConfirmation      SectionID = "confirmation"
	SectionProsAndCons       SectionID = "prosAndCons"
	SectionMoreInformation   SectionID = "moreInformation"
)

// Section identifiers of the optional, project-specific extensions. They are
// not part of the MADR specification; documents without them stay valid.
const (
	SectionPatterns                 SectionID = "patterns"
	SectionAntiPatterns             SectionID = "antiPatterns"
	SectionConstraints              SectionID = "constraints"
	SectionAgentGuidance            SectionID = "agentGuidance"
	SectionImplementationReferences SectionID = "implementationReferences"
)

// sectionInfo describes a section identifier.
type sectionInfo struct {
	id SectionID
	// heading is the default (English) heading name.
	heading string
	// core marks the sections of the legacy projection, which are parsed
	// with the Decision Outcome rules; all other sections are H2 sections.
	core bool
}

// sections lists every section identifier in canonical order.
var sections = []sectionInfo{
	{SectionContext, "Context and Problem Statement", false},
	{SectionDecisionDrivers, "Decision Drivers", false},
	{SectionConsideredOptions, "Considered Options", false},
	{SectionDecision, DefaultDecisionOutcome, true},
	{SectionConsequences, DefaultConsequences, true},
	{SectionConfirmation, DefaultConfirmation, true},
	{SectionProsAndCons, "Pros and Cons of the Options", false},
	{SectionMoreInformation, "More Information", false},
	{SectionPatterns, "Patterns", false},
	{SectionAntiPatterns, "Anti-Patterns", false},
	{SectionConstraints, "Constraints", false},
	{SectionAgentGuidance, "Agent Guidance", false},
	{SectionImplementationReferences, "Implementation References", false},
}

// SectionIDs returns every supported section identifier in canonical order.
func SectionIDs() []SectionID {
	ids := make([]SectionID, len(sections))
	for i, s := range sections {
		ids[i] = s.id
	}
	return ids
}

// AdditionalSectionIDs returns the identifiers of the sections that are not
// part of the legacy projection (everything except decision, consequences and
// confirmation), in canonical order.
func AdditionalSectionIDs() []SectionID {
	var ids []SectionID
	for _, s := range sections {
		if !s.core {
			ids = append(ids, s.id)
		}
	}
	return ids
}

// ParseSectionID validates a section identifier. Identifiers are
// case-sensitive.
func ParseSectionID(s string) (SectionID, error) {
	for _, info := range sections {
		if string(info.id) == s {
			return info.id, nil
		}
	}
	names := make([]string, len(sections))
	for i, info := range sections {
		names[i] = string(info.id)
	}
	return "", fmt.Errorf("unknown section %q (supported: %s)", s, strings.Join(names, ", "))
}

// DefaultHeading returns the default heading name of a section, or "" for an
// unknown identifier.
func DefaultHeading(id SectionID) string {
	for _, s := range sections {
		if s.id == id {
			return s.heading
		}
	}
	return ""
}

// IsCore reports whether id is one of the sections of the legacy projection.
func IsCore(id SectionID) bool {
	return id == SectionDecision || id == SectionConsequences || id == SectionConfirmation
}

// LegacySelection is the selection of the legacy projection.
var LegacySelection = []SectionID{SectionDecision, SectionConsequences, SectionConfirmation}

// Document is the canonical, view-independent model of one parsed ADR
// document (MADR or YADR). The embedded ADR is the legacy projection, exactly as returned by
// Parse; Document adds the additional H2 sections and the information needed
// to validate any selection of sections.
type Document struct {
	ADR

	// Sections holds the content of the additional H2 sections that are
	// present in the document (see AdditionalSectionIDs), processed like the
	// legacy sections. Absent sections have no entry; a present but empty
	// section maps to "".
	Sections map[SectionID]string

	// structural holds findings that concern the document structure rather
	// than the content of a section (misplaced-subsection,
	// missing-chosen-option).
	structural []Diagnostic
	// content holds the content findings of each section (relative-link,
	// heading-level-conflict).
	content map[SectionID][]Diagnostic
	// duplicates holds, for additional sections that occur more than once,
	// the document line of the second heading.
	duplicates map[SectionID]int
	// unclosed holds, for sections that leave a code fence or HTML block
	// open, the document line of that block.
	unclosed map[SectionID]int
	// references holds the reference links and definitions of each section.
	references map[SectionID]sectionReferences
}

// Section returns the content of the section id, or "" when it is absent or
// empty.
func (d Document) Section(id SectionID) string {
	switch id {
	case SectionDecision:
		return d.Decision
	case SectionConsequences:
		return d.Consequences
	case SectionConfirmation:
		return d.Confirmation
	}
	return d.Sections[id]
}

// Findings returns the parse findings relevant for a projection of the given
// sections: the content findings of the selected sections and the structural
// findings, ordered by line. For LegacySelection the result equals
// ADR.Findings.
func (d Document) Findings(selection []SectionID) []Diagnostic {
	var diags []Diagnostic
	for _, id := range SectionIDs() { // canonical order keeps the result stable
		if slices.Contains(selection, id) {
			diags = append(diags, d.content[id]...)
		}
	}
	diags = append(diags, d.unresolvedReferences(selection)...)
	diags = append(diags, d.structural...)
	sortByLine(diags)
	return diags
}

// CheckSelection reports errors that make a projection of the selected
// sections ambiguous or unsafe: an additional section that occurs more than
// once, and a section that leaves a code fence or HTML block open, which would
// hide the generated content after it. Sections that are not selected are
// ignored.
func (d Document) CheckSelection(selection []SectionID) []Diagnostic {
	var diags []Diagnostic
	for _, id := range SectionIDs() {
		if !slices.Contains(selection, id) {
			continue
		}
		if line, open := d.unclosed[id]; open {
			diags = append(diags, Diagnostic{Code: "unclosed-block", Severity: Error, Source: d.Source, Line: line,
				Message: fmt.Sprintf("'%s' leaves a code fence or HTML block open, which would hide the generated content after it", DefaultHeading(id))})
		}
		line, dup := d.duplicates[id]
		if !dup {
			continue
		}
		diags = append(diags, Diagnostic{Code: "duplicate-section", Severity: Error, Source: d.Source, Line: line,
			Message: fmt.Sprintf("document has more than one section recognised as %s ('## %s'); the selected content is ambiguous",
				id, DefaultHeading(id))})
	}
	sortByLine(diags)
	return diags
}

func sortByLine(diags []Diagnostic) {
	sort.SliceStable(diags, func(i, j int) bool { return diags[i].Line < diags[j].Line })
}
