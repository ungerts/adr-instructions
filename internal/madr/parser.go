package madr

import (
	"bytes"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

// Section names, compared after normalisation (see normalizeHeading).
const (
	decisionOutcomeHeading = "decision outcome"
	consequencesHeading    = "consequences"
	confirmationHeading    = "confirmation"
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

// Parse parses one MADR document. source identifies the document in the
// result and in diagnostics; it is metadata only.
//
// The returned diagnostics contain errors when the document cannot be
// projected safely (invalid UTF-8, malformed frontmatter, missing or empty H1,
// missing or duplicated "Decision Outcome", duplicated subsections). Callers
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
func Parse(source string, content []byte) (ADR, []Diagnostic) {
	adr := ADR{Source: source}
	fail := func(code string, line int, msg string) (ADR, []Diagnostic) {
		return adr, []Diagnostic{{Code: code, Severity: Error, Source: source, Line: line, Message: msg}}
	}

	content = bytes.TrimPrefix(content, utf8BOM)
	if !utf8.Valid(content) {
		return fail("invalid-utf8", 0, "document is not valid UTF-8")
	}
	normalized := normalizeNewlines(string(content))

	fm, err := splitFrontmatter(normalized)
	if err != nil {
		return fail("malformed-frontmatter", 1, err.Error())
	}
	adr.Status = ParseStatus(fm.status)

	lines := strings.Split(fm.body, "\n")
	headings := findHeadings([]byte(fm.body))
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
		if h.level == 2 && normalizeHeading(h.plain) == decisionOutcomeHeading {
			outcomes = append(outcomes, i)
		}
	}
	switch {
	case len(outcomes) == 0:
		return fail("missing-decision-outcome", 0, "document has no '## Decision Outcome' section")
	case len(outcomes) > 1:
		return fail("duplicate-decision-outcome", docLine(headings[outcomes[1]].first),
			"document has more than one '## Decision Outcome' section")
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

	adr.Decision = slice(lines, headings[di].last+1, sectionEnd(di))

	for _, sub := range []struct {
		name string
		dst  *string
	}{
		{consequencesHeading, &adr.Consequences},
		{confirmationHeading, &adr.Confirmation},
	} {
		var found []int
		for i := di + 1; i < spanEnd; i++ {
			if headings[i].level == 3 && normalizeHeading(headings[i].plain) == sub.name {
				found = append(found, i)
			}
		}
		if len(found) > 1 {
			return fail("duplicate-subsection", docLine(headings[found[1]].first),
				"'## Decision Outcome' contains more than one '### "+headingDisplayName(sub.name)+"' subsection")
		}
		if len(found) == 1 {
			*sub.dst = slice(lines, headings[found[0]].last+1, sectionEnd(found[0]))
		}
	}

	return adr, nil
}

// findHeadings returns the document-level headings of body in order.
func findHeadings(body []byte) []heading {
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

	var result []heading
	for n := doc.FirstChild(); n != nil; n = n.NextSibling() {
		h, ok := n.(*ast.Heading)
		if !ok {
			continue
		}
		segs := h.Lines()
		start := h.Pos()
		if start < 0 {
			if segs.Len() == 0 {
				continue // no position information; cannot happen for parsed blocks
			}
			start = segs.At(0).Start
		}
		first := lineOf(start)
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
		result = append(result, heading{
			level: h.Level,
			raw:   strings.Join(raw, " "),
			plain: plainText(h, body),
			first: first,
			last:  last,
		})
	}
	return result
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

func normalizeHeading(s string) string {
	return strings.Join(strings.Fields(strings.ToLower(s)), " ")
}

func headingDisplayName(name string) string {
	return strings.ToUpper(name[:1]) + name[1:]
}

func normalizeNewlines(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\r", "\n")
}
