package madr

import (
	"fmt"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/util"
)

// Reference is a Markdown link reference definition, "[label]: destination",
// in projected content.
type Reference struct {
	// Label is normalised as CommonMark compares labels.
	Label       string
	Destination string
}

// referenceUse is a link or image that refers to a definition by label.
type referenceUse struct {
	label, text string
	line        int
}

// sectionReferences holds the reference links and definitions of a section.
type sectionReferences struct {
	uses []referenceUse
	defs []Reference
}

// addReferences records the reference links and definitions of a top-level
// block of section id. line is the document line of the block.
func (d *Document) addReferences(id SectionID, b block, line int) {
	refs := d.references[id]
	_ = ast.Walk(b.node, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		var ref *ast.ReferenceLink
		switch n := n.(type) {
		case *ast.LinkReferenceDefinition:
			refs.defs = append(refs.defs, Reference{util.ToLinkReference(n.Label), string(n.Destination)})
		case *ast.Link:
			ref = n.Reference
		case *ast.Image:
			ref = n.Reference
		}
		if ref != nil {
			refs.uses = append(refs.uses, referenceUse{util.ToLinkReference(ref.Value), string(ref.Value), line})
		}
		return ast.WalkContinue, nil
	})
	if refs.uses == nil && refs.defs == nil {
		return
	}
	if d.references == nil {
		d.references = map[SectionID]sectionReferences{}
	}
	d.references[id] = refs
}

// References returns the link definitions in the selected sections, the
// first one for each label, or nil.
func (d Document) References(selection []SectionID) []Reference {
	var out []Reference
	seen := map[string]bool{}
	for _, id := range selection {
		for _, def := range d.references[id].defs {
			if !seen[def.Label] {
				seen[def.Label] = true
				out = append(out, def)
			}
		}
	}
	return out
}

// unresolvedReferences reports, once per label, reference links in the
// selected sections whose definition is elsewhere in the document.
func (d Document) unresolvedReferences(selection []SectionID) []Diagnostic {
	seen := map[string]bool{}
	for _, def := range d.References(selection) {
		seen[def.Label] = true
	}
	var diags []Diagnostic
	for _, id := range selection {
		for _, use := range d.references[id].uses {
			if seen[use.label] {
				continue
			}
			seen[use.label] = true
			diags = append(diags, Diagnostic{Code: "unresolved-reference", Severity: Warning, Source: d.Source, Line: use.line,
				Message: fmt.Sprintf("selected content uses the link reference %q, whose definition is outside the selected sections and is not included; use an inline link or move the definition", use.text)})
		}
	}
	return diags
}

// conflictingReferences reports labels that included ADRs define with
// different destinations: in one generated file, the first definition
// applies to all of them.
func conflictingReferences(adrs []ADR, p Policy) []Diagnostic {
	type definition struct{ source, dest string }
	var order []string
	defs := map[string][]definition{}
	for _, a := range adrs {
		if !p.Includes(a.Status) {
			continue
		}
		for _, r := range a.References {
			if len(defs[r.Label]) == 0 {
				order = append(order, r.Label)
			}
			defs[r.Label] = append(defs[r.Label], definition{a.Source, r.Destination})
		}
	}
	var diags []Diagnostic
	for _, label := range order {
		conflict := false
		list := ""
		for _, d := range defs[label] {
			conflict = conflict || d.dest != defs[label][0].dest
			list += "\n  - " + d.source + ": " + d.dest
		}
		if conflict {
			diags = append(diags, Diagnostic{Code: "conflicting-reference", Severity: Warning,
				Message: fmt.Sprintf("link reference %q has different destinations; in a combined instruction file the first one applies to every ADR:%s", label, list)})
		}
	}
	return diags
}
