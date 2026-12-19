package madr

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/yuin/goldmark/ast"
)

var (
	frontmatterStatus = regexp.MustCompile(`(?i)^\s*status\s*:`)
	bodyStatus        = regexp.MustCompile(`(?i)^\s*(?:[-*+]\s+)?[*_]*status[*_]*\s*:(.*)$`)
	inlineMarkup      = strings.NewReplacer("*", "", "_", "", "`", "", "[", "", "]", "")
)

// misplacedFrontmatter returns the 0-based line in body, the text after any
// recognised frontmatter, of a block that looks like
// frontmatter with a status but follows blank lines or HTML comments, so that
// it is not read as frontmatter. It returns -1 when there is none.
func misplacedFrontmatter(body string) int {
	rest := strings.TrimLeft(body, " \t\n")
	for strings.HasPrefix(rest, "<!--") {
		end := strings.Index(rest, "-->")
		if end < 0 {
			return -1
		}
		rest = strings.TrimLeft(rest[end+len("-->"):], " \t\n")
	}
	lines := strings.Split(rest, "\n")
	if strings.TrimSpace(lines[0]) != "---" {
		return -1
	}
	found := false
	for _, line := range lines[1:] {
		switch trimmed := strings.TrimSpace(line); {
		case trimmed == "---" || trimmed == "...":
			if !found {
				return -1
			}
			return strings.Count(body[:len(body)-len(rest)], "\n")
		case frontmatterStatus.MatchString(line):
			found = true
		}
	}
	return -1
}

// ignoredStatus reports a status that the document states outside its
// frontmatter, where it has no effect. Such an ADR is treated as one without
// status and therefore included by default. A status that says "accepted" is
// not reported, because ignoring it does not change the result.
//
// Recognised are frontmatter that does not start on the first line, and a
// "Status: ..." line (also as a list item, as in MADR 2.x) between the title
// and the next section, or a "## Status" section before Decision Outcome.
func ignoredStatus(body string, lines []string, headings []heading, blocks []block, title, outcome int) (code string, line int, message string) {
	if at := misplacedFrontmatter(body); at >= 0 {
		return "misplaced-frontmatter", at, "the frontmatter does not start on the first line and is ignored, including its status; move '---' to the first line"
	}
	report := func(at int, value string) (string, int, string) {
		value = strings.TrimSpace(inlineMarkup.Replace(value))
		if class := ParseStatus(value).Class; class == StatusMissing || class == StatusAccepted {
			return "", 0, ""
		}
		return "status-outside-frontmatter", at, fmt.Sprintf("the status %q is outside the frontmatter and is ignored; move it to the 'status' property of the frontmatter", value)
	}

	end := len(lines)
	if i := indexOf(headings, title+1, len(headings), func(h heading) bool { return h.level <= 2 }); i >= 0 {
		end = headings[i].first
	}
	for i, b := range blocks {
		switch b.node.(type) {
		case *ast.Paragraph, *ast.List:
		default:
			continue
		}
		if b.line <= headings[title].last || b.line >= end {
			continue
		}
		last := end
		if i+1 < len(blocks) {
			last = min(last, blocks[i+1].line)
		}
		for at := b.line; at < last; at++ {
			if m := bodyStatus.FindStringSubmatch(lines[at]); m != nil {
				return report(at, m[1])
			}
		}
	}
	for i := title + 1; i < outcome; i++ {
		if h := headings[i]; h.level == 2 && normalizeHeading(h.plain) == "status" {
			for at := h.last + 1; at < headings[i+1].first; at++ {
				if strings.TrimSpace(lines[at]) != "" {
					return report(at, lines[at])
				}
			}
		}
	}
	return "", 0, ""
}
