package madr

import (
	"bytes"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

var utf8BOM = []byte{0xEF, 0xBB, 0xBF}

// heading is a document-level heading located in the body.
type heading struct {
	level int
	// raw is the heading's inline Markdown source, trimmed; setext headings
	// spanning several lines are joined with single spaces.
	raw string
	// plain is the heading's text content with inline markup removed.
	plain string
	// first and last are 0-based body line indices of the heading, including
	// the underline of a setext heading.
	first, last int
}

// block is a top-level block of the body with its first line.
type block struct {
	node ast.Node
	line int
}

// Parse parses one MADR document. source identifies the document in the
// result and in diagnostics; it is metadata only. opts selects the accepted
// section names; the zero value uses the English MADR names.
//
// The returned diagnostics contain errors when the document cannot be
// projected safely (invalid UTF-8, malformed frontmatter, missing or empty H1,
// missing or duplicated Decision Outcome, duplicated subsections). Callers
// must not use the ADR when HasErrors reports true.
//
// Processing rules:
//   - A leading UTF-8 BOM is removed; CRLF and lone CR are converted to LF.
//   - Only top-level headings found by the CommonMark parser are section
//     boundaries, so headings in code blocks, block quotes, lists or HTML
//     blocks are content, not structure.
//   - Heading names match case-insensitively after trimming and collapsing
//     internal whitespace; inline markup is ignored for matching.
//   - The title is the first H1. Decision Outcome is the H2 of that name. Its
//     lead text ends at the next heading of level 1-3. Consequences and
//     Confirmation are H3s inside Decision Outcome and end at the next heading
//     of level 1-3. Headings of level 4-6 are kept as nested content.
//   - Consequence parts (MADR 2.x "Positive Consequences", "Negative
//     Consequences"; Options.ConsequenceParts) are H3s inside Decision
//     Outcome that are joined into Consequences in document order, each
//     under a generated level-5 heading with its original text (except a
//     leading Consequences subsection).
//   - Other H3s inside Decision Outcome are unknown subsections. They are
//     reported as unknown-subsection warnings, or appended to the decision
//     under generated level-5 headings with Options.Subsections.
//   - Selected content is sliced from the source by line range, with leading
//     and trailing blank lines removed. It is never re-rendered.
//   - Relative links and level-4 headings in selected content are recorded in
//     ADR.Findings as warnings, as are Consequences and Confirmation headings
//     that are not H3s inside Decision Outcome (misplaced-subsection). A
//     Decision Outcome whose lead does not start with a chosen-option prefix
//     is recorded as info (missing-chosen-option). Findings are ordered by
//     line.
//   - A status outside the frontmatter is never used, but recorded as a
//     warning (misplaced-frontmatter, status-outside-frontmatter), as are
//     reference links without their definition (unresolved-reference).
func Parse(source string, content []byte, opts Options) (ADR, []Diagnostic) {
	doc, diags := ParseDocument(source, content, opts)
	return doc.ADR, diags
}

// ParseDocument parses one MADR document into its canonical model: the
// legacy projection returned by Parse plus the additional H2 sections (see
// AdditionalSectionIDs). The errors are those of Parse; the additional
// sections never cause parse errors.
//
// An additional section is an H2 whose name matches the section's names
// (Options.Additional); its content extends to the next heading of level 1 or
// 2 and is processed like the legacy sections. An H2 that matches the Decision
// Outcome names is never an additional section, and a default additional name
// that equals a name of Consequences or Confirmation is ignored. A section
// that occurs more than once is recorded and reported by CheckSelection only
// when it is selected. Unknown H2 sections with content are left out and
// recorded as info (unknown-section).
func ParseDocument(source string, content []byte, opts Options) (Document, []Diagnostic) {
	doc := Document{ADR: ADR{Source: source}}
	adr := &doc.ADR
	fail := func(code string, line int, msg string) (Document, []Diagnostic) {
		return doc, []Diagnostic{{Code: code, Severity: Error, Source: source, Line: line, Message: msg}}
	}
	decisionNames, consequencesNames, confirmationNames := opts.names()

	content = bytes.TrimPrefix(content, utf8BOM)
	if !utf8.Valid(content) {
		return fail("invalid-utf8", 0, "document is not valid UTF-8")
	}
	normalized := normalizeNewlines(string(content))

	fm, err := splitFrontmatter(normalized)
	if err != nil {
		return fail("malformed-frontmatter", 1, err.Error())
	}
	adr.Status = ParseStatus(fm.meta.status)
	adr.Date = fm.meta.date
	adr.DecisionMakers = fm.meta.decisionMakers

	body := []byte(fm.body)
	lines := strings.Split(fm.body, "\n")
	headings, blocks := parseBody(body)
	docLine := func(bodyIndex int) int { return fm.bodyLine + bodyIndex + 1 }

	titleIndex := indexOf(headings, 0, len(headings), func(h heading) bool { return h.level == 1 })
	if titleIndex < 0 {
		return fail("missing-h1", 0, "document has no H1 title")
	}
	title := headings[titleIndex]
	if title.raw == "" {
		return fail("empty-h1", docLine(title.first), "H1 title is empty")
	}
	adr.Title = title.raw
	if t := strings.TrimSpace(title.plain); strings.HasPrefix(t, "{") && strings.HasSuffix(t, "}") {
		doc.structural = append(doc.structural, Diagnostic{Code: "placeholder-title", Severity: Warning, Source: source,
			Line:    docLine(title.first),
			Message: fmt.Sprintf("H1 title %q is a template placeholder; is this file a MADR template rather than an ADR? (exclude it or write a title)", title.raw)})
	}

	var outcomes []int
	for i, h := range headings {
		if h.level == 2 && matchesName(h.plain, decisionNames) {
			outcomes = append(outcomes, i)
		}
	}
	switch {
	case len(outcomes) == 0:
		return fail("missing-decision-outcome", 0, fmt.Sprintf("document has no '## %s' section", decisionNames[0]))
	case len(outcomes) > 1:
		return fail("duplicate-decision-outcome", docLine(headings[outcomes[1]].first),
			fmt.Sprintf("document has more than one '## %s' section", decisionNames[0]))
	}
	di := outcomes[0]

	// The Decision Outcome section ends at the next heading of level 1 or 2.
	spanEnd := len(headings)
	if i := indexOf(headings, di+1, len(headings), func(h heading) bool { return h.level <= 2 }); i >= 0 {
		spanEnd = i
	}
	sectionEnd := func(from int) int {
		if i := indexOf(headings, from+1, spanEnd, func(h heading) bool { return h.level <= 3 }); i >= 0 {
			return headings[i].first
		}
		if spanEnd < len(headings) {
			return headings[spanEnd].first
		}
		return len(lines)
	}

	type lineRange struct {
		id         SectionID
		start, end int
	}
	ranges := []lineRange{{SectionDecision, headings[di].last + 1, sectionEnd(di)}}
	decision := []string{slice(lines, ranges[0].start, ranges[0].end)}

	// Classify the H3 subsections of Decision Outcome: Consequences and its
	// parts (MADR 2.x), Confirmation, and unknown subsections.
	partNames := opts.consequenceParts()
	var consequences, confirmation, unknown []int
	mainCount := 0
	partSeen := map[string]bool{}
	for i := di + 1; i < spanEnd; i++ {
		h := headings[i]
		if h.level != 3 {
			continue
		}
		switch {
		case matchesName(h.plain, consequencesNames):
			if mainCount++; mainCount > 1 {
				return fail("duplicate-subsection", docLine(h.first),
					fmt.Sprintf("'## %s' contains more than one '### %s' subsection", decisionNames[0], consequencesNames[0]))
			}
			consequences = append(consequences, i)
		case matchesName(h.plain, confirmationNames):
			if len(confirmation) > 0 {
				return fail("duplicate-subsection", docLine(h.first),
					fmt.Sprintf("'## %s' contains more than one '### %s' subsection", decisionNames[0], confirmationNames[0]))
			}
			confirmation = append(confirmation, i)
		case matchesName(h.plain, partNames):
			key := normalizeHeading(h.plain)
			if partSeen[key] {
				return fail("duplicate-subsection", docLine(h.first),
					fmt.Sprintf("'## %s' contains more than one '### %s' subsection", decisionNames[0], h.raw))
			}
			partSeen[key] = true
			consequences = append(consequences, i)
		default:
			unknown = append(unknown, i)
		}
	}

	// subsection returns the content of an H3 subsection; titled prefixes it
	// with a generated level-5 heading carrying the original heading text,
	// so that it stays distinguishable inside the generated section.
	subsection := func(id SectionID, i int, titled bool) string {
		r := lineRange{id, headings[i].last + 1, sectionEnd(i)}
		ranges = append(ranges, r)
		content := slice(lines, r.start, r.end)
		if !titled || content == "" {
			return content
		}
		return "##### " + headings[i].raw + "\n\n" + content
	}

	// Consequences: the subsection itself, or its parts in document order.
	// Every piece except a leading Consequences subsection keeps its title.
	var pieces []string
	for k, i := range consequences {
		main := matchesName(headings[i].plain, consequencesNames)
		if c := subsection(SectionConsequences, i, !(k == 0 && main)); c != "" {
			pieces = append(pieces, c)
		}
	}
	adr.Consequences = strings.Join(pieces, "\n\n")
	if len(confirmation) == 1 {
		adr.Confirmation = subsection(SectionConfirmation, confirmation[0], false)
	}

	for _, i := range unknown {
		if opts.Subsections == SubsectionsInclude {
			decision = append(decision, subsection(SectionDecision, i, true))
			continue
		}
		doc.structural = append(doc.structural, Diagnostic{Code: "unknown-subsection", Severity: Warning, Source: source,
			Line: docLine(headings[i].first),
			Message: fmt.Sprintf("'### %s' is not a recognised subsection of '## %s'; its content is not included in the instructions (set sections.decisionOutcomeSubsections to include to add it to the decision)",
				headings[i].raw, decisionNames[0])})
	}
	var nonEmpty []string
	for _, d := range decision {
		if d != "" {
			nonEmpty = append(nonEmpty, d)
		}
	}
	adr.Decision = strings.Join(nonEmpty, "\n\n")

	// Additional H2 sections end at the next heading of level 1 or 2.
	coreNames := append(append(append([]string(nil), decisionNames...), consequencesNames...), confirmationNames...)
	for i, h := range headings {
		if h.level != 2 || matchesName(h.plain, decisionNames) {
			continue
		}
		end := len(lines)
		if j := indexOf(headings, i+1, len(headings), func(h heading) bool { return h.level <= 2 }); j >= 0 {
			end = headings[j].first
		}
		// Core names are reported as misplaced-subsection, and a Status section
		// before Decision Outcome is handled by ignoredStatus.
		known := matchesName(h.plain, coreNames) || matchesName(h.plain, partNames) ||
			i > titleIndex && i < di && normalizeHeading(h.plain) == "status"
		for _, id := range AdditionalSectionIDs() {
			names, explicit := opts.additionalNames(id)
			if !matchesName(h.plain, names) || (!explicit && matchesName(h.plain, coreNames)) {
				continue
			}
			known = true
			if _, dup := doc.Sections[id]; dup {
				if _, recorded := doc.duplicates[id]; !recorded {
					if doc.duplicates == nil {
						doc.duplicates = map[SectionID]int{}
					}
					doc.duplicates[id] = docLine(h.first)
				}
				break
			}
			r := lineRange{id, h.last + 1, end}
			ranges = append(ranges, r)
			if doc.Sections == nil {
				doc.Sections = map[SectionID]string{}
			}
			doc.Sections[id] = slice(lines, r.start, r.end)
			break
		}
		if !known && slice(lines, h.last+1, end) != "" {
			doc.structural = append(doc.structural, Diagnostic{Code: "unknown-section", Severity: Info, Source: source,
				Line: docLine(h.first),
				Message: fmt.Sprintf("'## %s' is not a recognised section; its content is not included in any view (correct the heading or its level, or add the name to a section under sections in the configuration)",
					h.raw)})
		}
	}

	for _, b := range blocks {
		for _, r := range ranges {
			if b.line >= r.start && b.line < r.end {
				if doc.content == nil {
					doc.content = map[SectionID][]Diagnostic{}
				}
				doc.content[r.id] = append(doc.content[r.id], contentFindings(b, body, source, docLine(b.line), IsCore(r.id))...)
				doc.addReferences(r.id, b, docLine(b.line))
			}
		}
	}
	for id, diags := range doc.content {
		doc.content[id] = bundleHeadingConflicts(id, diags, true)
	}

	// A block that is still open at the end of a section would continue in the
	// generated content after it. Only a section that ends with the document
	// can have one: any other section ends at a top-level heading.
	for _, r := range ranges {
		if r.end == len(lines) && leavesBlockOpen(slice(lines, r.start, r.end)) {
			if doc.unclosed == nil {
				doc.unclosed = map[SectionID]int{}
			}
			doc.unclosed[r.id] = docLine(blocks[len(blocks)-1].line)
		}
	}

	if adr.Status.Class == StatusMissing {
		if code, line, msg := ignoredStatus(fm.body, lines, headings, blocks, titleIndex, di); code != "" {
			doc.structural = append(doc.structural, Diagnostic{Code: code, Severity: Warning, Source: source, Line: docLine(line), Message: msg})
		}
	}

	// Consequences, consequence-part and Confirmation headings that are not
	// H3s inside Decision Outcome are not selected as such. The message names
	// the core section that receives their content, if any.
	expected := []struct {
		kind, name string
		names      []string
	}{{"Consequences", consequencesNames[0], consequencesNames}, {"Confirmation", confirmationNames[0], confirmationNames}}
	for _, p := range partNames {
		expected = append(expected, struct {
			kind, name string
			names      []string
		}{"Consequences", p, []string{p}})
	}
	for i, h := range headings {
		if h.level == 3 && i > di && i < spanEnd {
			continue
		}
		for _, sub := range expected {
			if !matchesName(h.plain, sub.names) {
				continue
			}
			effect := "its content is not included in the instructions"
			for _, r := range ranges {
				if IsCore(r.id) && h.first >= r.start && h.first < r.end {
					part := "the decision"
					if r.id == SectionConsequences {
						part = "Consequences"
					}
					if r.id == SectionConfirmation {
						part = "Confirmation"
					}
					effect = fmt.Sprintf("its content is included as part of %s, not as %s", part, sub.kind)
					break
				}
			}
			doc.structural = append(doc.structural, Diagnostic{Code: "misplaced-subsection", Severity: Warning, Source: source,
				Line: docLine(h.first),
				Message: fmt.Sprintf("'%s %s' is not a '### %s' subsection of '## %s'; %s",
					strings.Repeat("#", h.level), h.raw, sub.name, decisionNames[0], effect)})
			break
		}
	}

	if prefixes := opts.chosenOptionPrefixes(); len(prefixes) > 0 &&
		(adr.Decision != "" || adr.Consequences != "" || adr.Confirmation != "") &&
		!startsWithChosenOption(blocks, ranges[0].start, ranges[0].end, body, prefixes) {
		doc.structural = append(doc.structural, Diagnostic{Code: "missing-chosen-option", Severity: Info, Source: source,
			Line: docLine(headings[di].first),
			Message: fmt.Sprintf("'## %s' does not start with %q; state the chosen option first so that agents see the decision itself",
				decisionNames[0], prefixes[0]+": …")})
	}

	adr.Findings = doc.Findings(LegacySelection)
	adr.References = doc.References(LegacySelection)
	return doc, nil
}

// leavesBlockOpen reports whether text leaves a code fence or HTML block open,
// so that Markdown written after it would become part of that block.
func leavesBlockOpen(text string) bool {
	const sentinel = "end"
	headings, _ := parseBody([]byte(text + "\n\n# " + sentinel))
	return len(headings) == 0 || headings[len(headings)-1].raw != sentinel
}

// startsWithChosenOption reports whether the first top-level block in the
// body line range [start, end) is a paragraph whose text starts with one of
// prefixes, compared case-insensitively with collapsed whitespace and inline
// markup ignored. The prefix must end at a word boundary.
func startsWithChosenOption(blocks []block, start, end int, body []byte, prefixes []string) bool {
	for _, b := range blocks {
		if b.line < start || b.line >= end {
			continue
		}
		p, ok := b.node.(*ast.Paragraph)
		if !ok {
			return false
		}
		text := normalizeHeading(plainText(p, body))
		for _, prefix := range prefixes {
			n := normalizeHeading(prefix)
			if rest, found := strings.CutPrefix(text, n); found {
				if r, _ := utf8.DecodeRuneInString(rest); rest == "" || !unicode.IsLetter(r) && !unicode.IsDigit(r) {
					return true
				}
			}
		}
		return false
	}
	return false
}

// contentFindings reports conflicting headings and relative link
// destinations in one top-level block of a section. Generated instructions
// render each ADR as an H3 and each section as an H4, so level-4 headings in
// any section and level-3 headings in additional sections (core sections
// cannot contain them) conflict with the generated structure.
func contentFindings(b block, body []byte, source string, line int, core bool) []Diagnostic {
	var diags []Diagnostic
	if h, ok := b.node.(*ast.Heading); ok {
		switch {
		case h.Level == 4:
			diags = append(diags, Diagnostic{Code: "heading-level-conflict", Severity: Warning, Source: source, Line: line,
				Message: "selected content contains a level-4 heading, which appears at the same level as the generated '#### Decision' headings"})
		case h.Level == 3 && !core:
			diags = append(diags, Diagnostic{Code: "heading-level-conflict", Severity: Warning, Source: source, Line: line,
				Message: "selected content contains a level-3 heading, which appears at the same level as the generated ADR title headings"})
		case h.Level <= 2 && !core:
			// Cannot occur in MADR, where these headings end a section.
			diags = append(diags, Diagnostic{Code: "heading-level-conflict", Severity: Warning, Source: source, Line: line,
				Message: fmt.Sprintf("selected content contains a level-%d heading, which appears above the generated ADR title headings", h.Level)})
		}
	}
	if h, ok := b.node.(*ast.HTMLBlock); ok {
		var text strings.Builder
		for i := 0; i < h.Lines().Len(); i++ {
			seg := h.Lines().At(i)
			text.Write(seg.Value(body))
		}
		if h.HasClosure() {
			text.Write(h.ClosureLine.Value(body))
		}
		if m := toolDirective.FindStringSubmatch(text.String()); m != nil {
			diags = append(diags, Diagnostic{Code: "tool-directive-in-content", Severity: Warning, Source: source, Line: line,
				Message: fmt.Sprintf("selected content contains the tool directive %q, which is copied unchanged and then applies to the rest of the generated instruction file; move it out of the section, for example to the top of the ADR", m[1])})
		}
	}
	_ = ast.Walk(b.node, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		var dest string
		switch l := n.(type) {
		case *ast.Link:
			dest = string(l.Destination)
		case *ast.Image:
			dest = string(l.Destination)
		default:
			return ast.WalkContinue, nil
		}
		if isRelativeDestination(dest) {
			diags = append(diags, Diagnostic{Code: "relative-link", Severity: Warning, Source: source, Line: line,
				Message: fmt.Sprintf("selected content links to the relative path %q, which is copied unchanged and may not resolve from generated instruction files", dest)})
		}
		return ast.WalkContinue, nil
	})
	return diags
}

// bundleHeadingConflicts reduces the heading-level-conflict findings of one
// section to one finding per heading level, at the first such heading, with
// the number of headings in the message. In Considered Options and Pros and
// Cons of the Options, MADR puts one level-3 heading per option, so these
// are reported as info rather than as a warning when optionHeadings is set
// (YADR has structured fields for the options instead).
func bundleHeadingConflicts(id SectionID, diags []Diagnostic, optionHeadings bool) []Diagnostic {
	counts := map[string]int{}
	for _, d := range diags {
		if d.Code == "heading-level-conflict" {
			counts[d.Message]++
		}
	}
	var out []Diagnostic
	for _, d := range diags {
		if d.Code != "heading-level-conflict" {
			out = append(out, d)
			continue
		}
		n := counts[d.Message]
		if n == 0 {
			continue
		}
		counts[d.Message] = 0 // report each level once
		level3 := strings.Contains(d.Message, "level-3")
		if optionHeadings && level3 && (id == SectionProsAndCons || id == SectionConsideredOptions) {
			d.Severity = Info
			d.Message += "; MADR uses one '###' heading per option in this section"
		}
		if n > 1 {
			d.Message += fmt.Sprintf(" (%d such headings in %s; the first is at this line)", n, id)
		}
		out = append(out, d)
	}
	return out
}

// toolDirective matches HTML-comment directives of Markdown tools whose
// effect extends beyond the comment: markdownlint's disable, enable,
// capture, restore and configure-file (not the -line and -next-line forms)
// and prettier's ignore ranges.
var toolDirective = regexp.MustCompile(`(?i)<!--\s*(markdownlint-(?:disable|enable)(?:-file)?|markdownlint-(?:capture|restore|configure-file)|prettier-ignore-(?:start|end))(?:\s|-->|$)`)

// isRelativeDestination reports whether a link destination is a relative
// path: it has no URL scheme and does not start with '#' or '/'.
func isRelativeDestination(dest string) bool {
	if dest == "" || strings.HasPrefix(dest, "#") || strings.HasPrefix(dest, "/") {
		return false
	}
	u, err := url.Parse(dest)
	return err != nil || u.Scheme == ""
}

// parseBody returns the document-level headings and top-level blocks of body
// in order.
func parseBody(body []byte) ([]heading, []block) {
	doc := goldmark.DefaultParser().Parse(text.NewReader(body))
	lineStarts := []int{0}
	for i, b := range body {
		if b == '\n' {
			lineStarts = append(lineStarts, i+1)
		}
	}
	lineOf := func(offset int) int {
		return sort.Search(len(lineStarts), func(i int) bool { return lineStarts[i] > offset }) - 1
	}

	var headings []heading
	var blocks []block
	for n := doc.FirstChild(); n != nil; n = n.NextSibling() {
		segs := n.Lines()
		start := n.Pos()
		if start < 0 {
			if segs == nil || segs.Len() == 0 {
				continue // no position information; cannot happen for parsed blocks
			}
			start = segs.At(0).Start
		}
		first := lineOf(start)
		blocks = append(blocks, block{node: n, line: first})

		h, ok := n.(*ast.Heading)
		if !ok {
			continue
		}
		last := first
		if !isATXHeadingLine(lineText(body, lineStarts, first)) && segs.Len() > 0 {
			// Setext heading: the underline follows the last text line.
			last = lineOf(segs.At(segs.Len()-1).Start) + 1
		}
		var raw []string
		for i := 0; i < segs.Len(); i++ {
			seg := segs.At(i)
			if v := strings.TrimSpace(string(seg.Value(body))); v != "" {
				raw = append(raw, v)
			}
		}
		headings = append(headings, heading{
			level: h.Level,
			raw:   strings.Join(raw, " "),
			plain: plainText(h, body),
			first: first,
			last:  last,
		})
	}
	return headings, blocks
}

func lineText(body []byte, lineStarts []int, line int) string {
	start := lineStarts[line]
	end := len(body)
	if line+1 < len(lineStarts) {
		end = lineStarts[line+1] - 1
	}
	return string(body[start:end])
}

// isATXHeadingLine reports whether line opens an ATX heading: up to three
// spaces of indentation, one to six '#' characters, then whitespace or end of
// line.
func isATXHeadingLine(line string) bool {
	indent := len(line) - len(strings.TrimLeft(line, " "))
	if indent > 3 {
		return false
	}
	rest := line[indent:]
	hashes := len(rest) - len(strings.TrimLeft(rest, "#"))
	if hashes == 0 || hashes > 6 {
		return false
	}
	return hashes == len(rest) || rest[hashes] == ' ' || rest[hashes] == '\t'
}

// plainText returns the text content of a node, ignoring inline markup.
func plainText(n ast.Node, source []byte) string {
	var b strings.Builder
	var walk func(ast.Node)
	walk = func(n ast.Node) {
		for c := n.FirstChild(); c != nil; c = c.NextSibling() {
			switch t := c.(type) {
			case *ast.Text:
				b.Write(t.Segment.Value(source))
				if t.SoftLineBreak() || t.HardLineBreak() {
					b.WriteByte(' ')
				}
			case *ast.String:
				b.Write(t.Value)
			default:
				walk(c)
			}
		}
	}
	walk(n)
	return b.String()
}

func indexOf(headings []heading, from, to int, match func(heading) bool) int {
	for i := from; i < to && i < len(headings); i++ {
		if match(headings[i]) {
			return i
		}
	}
	return -1
}

// slice joins lines[start:end] with LF after removing leading and trailing
// blank lines.
func slice(lines []string, start, end int) string {
	start = max(start, 0)
	end = min(end, len(lines))
	for start < end && strings.TrimSpace(lines[start]) == "" {
		start++
	}
	for end > start && strings.TrimSpace(lines[end-1]) == "" {
		end--
	}
	if start >= end {
		return ""
	}
	return strings.Join(lines[start:end], "\n")
}

func matchesName(text string, names []string) bool {
	n := normalizeHeading(text)
	for _, name := range names {
		if normalizeHeading(name) == n {
			return true
		}
	}
	return false
}

func normalizeHeading(s string) string {
	return strings.Join(strings.Fields(strings.ToLower(s)), " ")
}

func normalizeNewlines(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\r", "\n")
}
