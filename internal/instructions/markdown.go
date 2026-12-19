package instructions

import (
	"fmt"
	"strings"

	"github.com/ungerts/adr-instructions/internal/madr"
)

const bodyHeader = `## Architecture Decisions

Follow the accepted architecture decisions below when modifying this repository.

Do not silently introduce an implementation that contradicts an accepted
architecture decision.

If a task requires changing an architecture decision, update the corresponding
ADR instead of editing these generated instructions. The ADR files are the
source of truth.
`

// mavenBodyHeader is the header written by adr-instructions-maven-plugin.
const mavenBodyHeader = `## Architecture Decisions

Follow the accepted architecture decisions below when modifying this repository.

Do not silently introduce an implementation that contradicts an accepted
architecture decision.

If a task requires changing an architecture decision, update the corresponding
ADR instead of editing this generated section. The ADR files are the source of
truth.
`

const nonAcceptedNote = `
Decisions with a status other than accepted are shown with their status. They
are not in force and must not be treated as accepted architecture decisions.
`

const emptyNote = `
No architecture decisions are currently included.
`

// Style selects the output format family.
type Style int

// Styles.
const (
	// StyleDefault is the format of this tool.
	StyleDefault Style = iota
	// StyleMaven reproduces the format of adr-instructions-maven-plugin: its
	// generated marker and header text, a plain "Status:" line only when
	// non-accepted ADRs are included, and no explanatory notes.
	StyleMaven
)

// ParseStyle validates a compatibility identifier: "default" or "maven".
func ParseStyle(s string) (Style, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "default":
		return StyleDefault, nil
	case "maven":
		return StyleMaven, nil
	}
	return StyleDefault, fmt.Errorf("unsupported compatibility mode %q (supported: default, maven)", s)
}

// RenderOptions controls Markdown rendering.
type RenderOptions struct {
	// ShowAllStatuses renders a Status line for every ADR. It is set when
	// non-accepted ADRs are explicitly included. In the default style, a
	// Status line is also rendered for every ADR whose status is present and
	// not "accepted", or contradictory (madr.Status.Contradictory).
	ShowAllStatuses bool
	// ShowMetadata renders Date and Decision makers lines when present.
	ShowMetadata bool
	Style        Style
}

// Markdown renders the canonical instruction body for the given ADRs, which
// must already be selected and ordered. The output uses LF line endings,
// ends with exactly one newline and depends on nothing but its arguments.
func Markdown(adrs []madr.ADR, opts RenderOptions) string {
	var b strings.Builder
	if opts.Style == StyleMaven {
		b.WriteString(mavenBodyHeader)
	} else {
		b.WriteString(bodyHeader)
		if opts.ShowAllStatuses {
			b.WriteString(nonAcceptedNote)
		}
		if len(adrs) == 0 {
			b.WriteString(emptyNote)
		}
	}
	for i, a := range adrs {
		if i > 0 {
			b.WriteString("\n---\n")
		}
		b.WriteString("\n")
		writeADR(&b, a, opts)
	}
	return b.String()
}

// ADRMarkdown renders the projection of a single ADR, as it appears inside
// the canonical body.
func ADRMarkdown(a madr.ADR, opts RenderOptions) string {
	var b strings.Builder
	writeADR(&b, a, opts)
	return b.String()
}

func writeADR(b *strings.Builder, a madr.ADR, opts RenderOptions) {
	writeADRHeader(b, a, opts)
	for _, s := range []struct{ name, body string }{
		{"Decision", a.Decision},
		{"Consequences", a.Consequences},
		{"Confirmation", a.Confirmation},
	} {
		writeSection(b, s.name, s.body)
	}
}

// writeSection writes one generated section; empty sections are omitted.
func writeSection(b *strings.Builder, name, body string) {
	if body == "" {
		return
	}
	b.WriteString("\n#### ")
	b.WriteString(name)
	b.WriteString("\n\n")
	b.WriteString(body)
	b.WriteString("\n")
}

// writeADRHeader writes the title, source, status and optional metadata of
// an ADR.
func writeADRHeader(b *strings.Builder, a madr.ADR, opts RenderOptions) {
	b.WriteString("### ")
	b.WriteString(a.Title)
	b.WriteString("\n\nSource: ")
	b.WriteString(codeSpan(a.Source))
	b.WriteString("\n")
	switch {
	case opts.Style == StyleMaven && opts.ShowAllStatuses:
		b.WriteString("Status: ")
		b.WriteString(a.Status.Label())
		b.WriteString("\n")
	case opts.Style != StyleMaven && showStatus(a.Status, opts):
		b.WriteString("Status: ")
		b.WriteString(codeSpan(a.Status.Label()))
		b.WriteString("\n")
	}
	if opts.ShowMetadata {
		if a.Date != "" {
			b.WriteString("Date: ")
			b.WriteString(codeSpan(a.Date))
			b.WriteString("\n")
		}
		if len(a.DecisionMakers) > 0 {
			spans := make([]string, len(a.DecisionMakers))
			for i, m := range a.DecisionMakers {
				spans[i] = codeSpan(m)
			}
			b.WriteString("Decision makers: ")
			b.WriteString(strings.Join(spans, ", "))
			b.WriteString("\n")
		}
	}
}

func showStatus(s madr.Status, opts RenderOptions) bool {
	if opts.ShowAllStatuses {
		return true
	}
	return s.Class != madr.StatusAccepted && s.Class != madr.StatusMissing || s.Contradictory()
}

// codeSpan renders s as an inline code span that is valid for any content:
// the backtick fence is longer than any backtick run in s, and padding is
// added when s starts or ends with a backtick (CommonMark 6.1).
func codeSpan(s string) string {
	longest, run := 0, 0
	for _, r := range s {
		if r == '`' {
			run++
			longest = max(longest, run)
		} else {
			run = 0
		}
	}
	fence := strings.Repeat("`", longest+1)
	if strings.HasPrefix(s, "`") || strings.HasSuffix(s, "`") {
		s = " " + s + " "
	}
	return fence + s + fence
}
