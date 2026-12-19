package instructions

import (
	"bytes"
	"encoding/json"

	"github.com/ungerts/adr-instructions/internal/madr"
)

// DecisionJSON is the JSON representation of one projected ADR. Every field
// is always present; absent sections, a missing status and a missing date are
// empty strings, and missing decision makers are an empty list.
type DecisionJSON struct {
	Title          string   `json:"title"`
	Status         string   `json:"status"`
	Source         string   `json:"source"`
	Date           string   `json:"date"`
	DecisionMakers []string `json:"decisionMakers"`
	Decision       string   `json:"decision"`
	Consequences   string   `json:"consequences"`
	Confirmation   string   `json:"confirmation"`
}

// CollectionJSON is the JSON representation of generated instructions.
type CollectionJSON struct {
	Decisions []DecisionJSON `json:"decisions"`
}

// ToJSON converts an ADR to its JSON representation.
func ToJSON(a madr.ADR) DecisionJSON {
	makers := append([]string{}, a.DecisionMakers...)
	return DecisionJSON{
		Title:          a.Title,
		Status:         a.Status.Raw,
		Source:         a.Source,
		Date:           a.Date,
		DecisionMakers: makers,
		Decision:       a.Decision,
		Consequences:   a.Consequences,
		Confirmation:   a.Confirmation,
	}
}

// DecisionJSONBytes encodes a single ADR, or JSON null when a is nil (an ADR
// excluded by its status). The output is indented and ends with a newline.
func DecisionJSONBytes(a *madr.ADR) ([]byte, error) {
	if a == nil {
		return encode(nil)
	}
	return encode(ToJSON(*a))
}

// CollectionJSONBytes encodes the selected ADRs as a collection. An empty
// collection encodes as {"decisions": []}.
func CollectionJSONBytes(adrs []madr.ADR) ([]byte, error) {
	c := CollectionJSON{Decisions: make([]DecisionJSON, 0, len(adrs))}
	for _, a := range adrs {
		c.Decisions = append(c.Decisions, ToJSON(a))
	}
	return encode(c)
}

// ViewJSON describes one available view: its description ("" when it has
// none) and its effective section selection in projection order.
type ViewJSON struct {
	ID          string           `json:"id"`
	Description string           `json:"description"`
	Sections    []madr.SectionID `json:"sections"`
}

// ViewListJSON is the JSON representation of the available views.
type ViewListJSON struct {
	DefaultView string     `json:"defaultView"`
	Views       []ViewJSON `json:"views"`
}

// ViewListJSONBytes encodes the available views in the given order.
func ViewListJSONBytes(defaultView View, views []View) ([]byte, error) {
	l := ViewListJSON{DefaultView: defaultView.Name(), Views: make([]ViewJSON, 0, len(views))}
	for _, v := range views {
		l.Views = append(l.Views, ViewJSON{ID: v.Name(), Description: v.Description, Sections: v.Selection()})
	}
	return encode(l)
}

func encode(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
