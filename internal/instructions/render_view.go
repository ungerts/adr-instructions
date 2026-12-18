package instructions

import (
	"bytes"
	"encoding/json"
	"strings"

	"github.com/ungerts/adr-instructions/internal/madr"
)

// viewNote explains a named view in the generated body. %s is the view id.
const viewNote = `
View: %s

Decision, Consequences and Constraints state what was decided and must be
followed. Sections marked as background explain a decision; considered options
and their pros and cons are evaluated alternatives, not approved decisions.
`

// ViewMarkdown renders the instruction body for a view. For the legacy view
// it returns exactly Markdown of the documents' ADRs. A named view renders
// the default header with a note naming the view, and for each ADR the title,
// source, status and optional metadata followed by the selected, non-empty
// sections in selection order under canonical headings. Named views always
// use the default style; StyleMaven applies to the legacy view only.
func ViewMarkdown(docs []madr.Document, v View, opts RenderOptions) string {
	if v.IsLegacy() {
		return Markdown(adrsOf(docs), opts)
	}
	opts.Style = StyleDefault
	var b strings.Builder
	b.WriteString(bodyHeader)
	b.WriteString(strings.Replace(viewNote, "%s", codeSpan(v.ID), 1))
	if opts.ShowAllStatuses {
		b.WriteString(nonAcceptedNote)
	}
	if len(docs) == 0 {
		b.WriteString(emptyNote)
	}
	for i, d := range docs {
		if i > 0 {
			b.WriteString("\n---\n")
		}
		b.WriteString("\n")
		writeProjection(&b, Project(d, v), opts)
	}
	return b.String()
}

// ViewADRMarkdown renders the projection of a single ADR for a view, as it
// appears inside the body. For the legacy view it equals ADRMarkdown.
func ViewADRMarkdown(d madr.Document, v View, opts RenderOptions) string {
	if v.IsLegacy() {
		return ADRMarkdown(d.ADR, opts)
	}
	opts.Style = StyleDefault
	var b strings.Builder
	writeProjection(&b, Project(d, v), opts)
	return b.String()
}

func writeProjection(b *strings.Builder, p Projection, opts RenderOptions) {
	writeADRHeader(b, p.ADR, opts)
	for _, s := range p.Sections {
		writeSection(b, sectionHeading(s.ID), s.Content)
	}
}

func adrsOf(docs []madr.Document) []madr.ADR {
	adrs := make([]madr.ADR, len(docs))
	for i, d := range docs {
		adrs[i] = d.ADR
	}
	return adrs
}

// ViewDecisionJSON is the JSON representation of one ADR projected by a named
// view. It extends DecisionJSON: view and selectedSections are added, the
// decision, consequences and confirmation fields keep their meaning (an
// unselected confirmation is ""), and sections holds the selected additional
// sections in selection order ("" when absent in the source).
type ViewDecisionJSON struct {
	Title            string          `json:"title"`
	Status           string          `json:"status"`
	Source           string          `json:"source"`
	Date             string          `json:"date"`
	DecisionMakers   []string        `json:"decisionMakers"`
	View             string          `json:"view"`
	SelectedSections []string        `json:"selectedSections"`
	Decision         string          `json:"decision"`
	Consequences     string          `json:"consequences"`
	Confirmation     string          `json:"confirmation"`
	Sections         orderedSections `json:"sections"`
}

// orderedSections encodes sections as a JSON object whose keys keep the
// selection order.
type orderedSections []ProjectedSection

func (o orderedSections) MarshalJSON() ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteByte('{')
	for i, s := range o {
		if i > 0 {
			buf.WriteByte(',')
		}
		key, err := encodeCompact(string(s.ID))
		if err != nil {
			return nil, err
		}
		value, err := encodeCompact(s.Content)
		if err != nil {
			return nil, err
		}
		buf.Write(key)
		buf.WriteByte(':')
		buf.Write(value)
	}
	buf.WriteByte('}')
	return buf.Bytes(), nil
}

func encodeCompact(v string) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n")), nil
}

// ToViewJSON converts a projection to its JSON representation. Only selected
// content is copied.
func ToViewJSON(p Projection) ViewDecisionJSON {
	j := ViewDecisionJSON{
		Title:            p.ADR.Title,
		Status:           p.ADR.Status.Raw,
		Source:           p.ADR.Source,
		Date:             p.ADR.Date,
		DecisionMakers:   append([]string{}, p.ADR.DecisionMakers...),
		View:             p.View.Name(),
		SelectedSections: []string{},
		Decision:         p.Content(madr.SectionDecision),
		Consequences:     p.Content(madr.SectionConsequences),
		Confirmation:     p.Content(madr.SectionConfirmation),
		Sections:         orderedSections{},
	}
	for _, s := range p.Sections {
		j.SelectedSections = append(j.SelectedSections, string(s.ID))
		if !madr.IsCore(s.ID) {
			j.Sections = append(j.Sections, s)
		}
	}
	return j
}

func viewJSON(d madr.Document, v View) any {
	if v.IsLegacy() {
		return ToJSON(d.ADR)
	}
	return ToViewJSON(Project(d, v))
}

// ViewDecisionJSONBytes encodes a single ADR for a view, or JSON null when d
// is nil. For the legacy view the output equals DecisionJSONBytes.
func ViewDecisionJSONBytes(d *madr.Document, v View) ([]byte, error) {
	if d == nil {
		return encode(nil)
	}
	return encode(viewJSON(*d, v))
}

// ViewCollectionJSONBytes encodes the selected ADRs for a view in the
// collection envelope {"decisions": [...]}. For the legacy view the output
// equals CollectionJSONBytes.
func ViewCollectionJSONBytes(docs []madr.Document, v View) ([]byte, error) {
	if v.IsLegacy() {
		return CollectionJSONBytes(adrsOf(docs))
	}
	c := struct {
		Decisions []any `json:"decisions"`
	}{Decisions: make([]any, 0, len(docs))}
	for _, d := range docs {
		c.Decisions = append(c.Decisions, viewJSON(d, v))
	}
	return encode(c)
}
