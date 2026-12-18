package madr

import (
	"bytes"
	"fmt"
	"net/url"
	"sort"
	"strings"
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
//   - Selected content is sliced from the source by line range, with leading
//     and trailing blank lines removed. It is never re-rendered.
//   - Relative links and level-4 headings in selected content are recorded in
//     ADR.Findings as warnings.
func Parse(source string, content []byte, opts Options) (ADR, []Diagnostic) {
	adr := ADR{Source: source}
	fail := func(code string, line int, msg string) (ADR, []Diagnostic) {
		return adr, []Diagnostic{{Code: code, Severity: Error, Source: source, Line: line, Message: msg}}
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

	type lineRange struct{ start, end int }
	ranges := []lineRange{{headings[di].last + 1, sectionEnd(di)}}
	adr.Decision = slice(lines, ranges[0].start, ranges[0].end)

	for _, sub := range []struct {
		names []string
		dst   *string
	}{
		{consequencesNames, &adr.Consequences},
		{confirmationNames, &adr.Confirmation},
	} {
		var found []int
		for i := di + 1; i < spanEnd; i++ {
			if headings[i].level == 3 && matchesName(headings[i].plain, sub.names) {
				found = append(found, i)
			}
		}
		if len(found) > 1 {
			return fail("duplicate-subsection", docLine(headings[found[1]].first),
				fmt.Sprintf("'## %s' contains more than one '### %s' subsection", decisionNames[0], sub.names[0]))
		}
		if len(found) == 1 {
			r := lineRange{headings[found[0]].last + 1, sectionEnd(found[0])}
			ranges = append(ranges, r)
			*sub.dst = slice(lines, r.start, r.end)
		}
	}

	for _, b := range blocks {
		for _, r := range ranges {
			if b.line >= r.start && b.line < r.end {
				adr.Findings = append(adr.Findings, contentFindings(b, body, source, docLine(b.line))...)
			}
		}
	}

	return adr, nil
}

// contentFindings reports level-4 headings and relative link destinations in
// one selected top-level block.
func contentFindings(b block, body []byte, source string, line int) []Diagnostic {
	var diags []Diagnostic
	if h, ok := b.node.(*ast.Heading); ok && h.Level == 4 {
		diags = append(diags, Diagnostic{Code: "heading-level-conflict", Severity: Warning, Source: source, Line: line,
			Message: "selected content contains a level-4 heading, which appears at the same level as the generated '#### Decision' headings"})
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
