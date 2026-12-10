package instructions

import (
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

const nonAcceptedNote = `
Decisions with a status other than accepted are shown with their status. They
are not in force and must not be treated as accepted architecture decisions.
`

const emptyNote = `
No architecture decisions are currently included.
`

// RenderOptions controls Markdown rendering.
type RenderOptions struct {
	// ShowAllStatuses renders a Status line for every ADR. It is set when
	// non-accepted ADRs are explicitly included. Independently of this
	// option, a Status line is always rendered for an ADR whose status is
	// present and not "accepted".
	ShowAllStatuses bool
}

// Markdown renders the canonical instruction body for the given ADRs, which
// must already be selected and ordered. The output uses LF line endings,
// ends with exactly one newline and depends on nothing but its arguments.
func Markdown(adrs []madr.ADR, opts RenderOptions) string {
	var b strings.Builder
	b.WriteString(bodyHeader)
	if opts.ShowAllStatuses {
		b.WriteString(nonAcceptedNote)
	}
	if len(adrs) == 0 {
		b.WriteString(emptyNote)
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
	b.WriteString("### ")
	b.WriteString(a.Title)
	b.WriteString("\n\nSource: ")
	b.WriteString(codeSpan(a.Source))
	b.WriteString("\n")
	if showStatus(a.Status, opts) {
		b.WriteString("Status: ")
		b.WriteString(codeSpan(a.Status.Label()))
		b.WriteString("\n")
	}
	for _, s := range []struct{ name, body string }{
		{"Decision", a.Decision},
		{"Consequences", a.Consequences},
		{"Confirmation", a.Confirmation},
	} {
		if s.body == "" {
			continue
		}
		b.WriteString("\n#### ")
		b.WriteString(s.name)
		b.WriteString("\n\n")
		b.WriteString(s.body)
		b.WriteString("\n")
	}
}

func showStatus(s madr.Status, opts RenderOptions) bool {
	if opts.ShowAllStatuses {
		return true
	}
	return s.Class != madr.StatusAccepted && s.Class != madr.StatusMissing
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
