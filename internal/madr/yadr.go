package madr

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"
)

// Limits for YAML aliases in YADR documents. Aliases may refer to scalars
// only, so they cannot nest; the limits bound the remaining expansion.
const (
	maxYADRAliases    = 1000
	maxYADRAliasBytes = 1 << 20
)

// extensionKey is the top-level YADR mapping that holds the extension
// sections of this tool. It is not part of the YADR specification.
const extensionKey = "x-adr-instructions"

// yadrExtensions maps the keys of extensionKey to sections.
var yadrExtensions = []struct {
	key string
	id  SectionID
}{
	{"patterns", SectionPatterns},
	{"anti-patterns", SectionAntiPatterns},
	{"constraints", SectionConstraints},
	{"agent-guidance", SectionAgentGuidance},
	{"implementation-references", SectionImplementationReferences},
}

// ParseYADR parses one YADR document (a YAML Architecture Decision Record)
// into the same canonical model as ParseDocument.
//
// Scalars are source content: after YAML decoding only line endings are
// normalised and surrounding blank lines removed. Structured values become
// Markdown through fixed structure only: list entries get a "- " marker and
// indented continuation lines, the chosen option is introduced by
// "Chosen option: ", and the parts of Consequences and the options of Pros
// and Cons get generated level-5 and level-6 headings.
//
// Callers must not use the document when HasErrors reports true.
func ParseYADR(source string, content []byte) (Document, []Diagnostic) {
	p := &yadrParser{doc: Document{ADR: ADR{Source: source, format: FormatYADR}}}
	if root := p.load(content); root != nil {
		p.document(root)
	}
	if HasErrors(p.errs) {
		sortByLine(p.errs)
		return p.doc, p.errs
	}
	for id, diags := range p.doc.content {
		p.doc.content[id] = bundleHeadingConflicts(id, diags, false)
	}
	p.doc.ADR.Findings = p.doc.Findings(LegacySelection)
	return p.doc, nil
}

type yadrParser struct {
	doc  Document
	errs []Diagnostic
}

func (p *yadrParser) fail(code string, line int, format string, args ...any) {
	p.errs = append(p.errs, Diagnostic{Code: code, Severity: Error, Source: p.doc.Source, Line: line, Message: fmt.Sprintf(format, args...)})
}

func (p *yadrParser) structural(code string, sev Severity, line int, format string, args ...any) {
	p.doc.structural = append(p.doc.structural, Diagnostic{Code: code, Severity: sev, Source: p.doc.Source, Line: line, Message: fmt.Sprintf(format, args...)})
}

var yamlErrorLine = regexp.MustCompile(`^yaml: line (\d+): `)

// load decodes the single YAML document of content and checks its general
// structure. It returns the root mapping, or nil after reporting errors.
func (p *yadrParser) load(content []byte) *yaml.Node {
	content = bytes.TrimPrefix(content, utf8BOM)
	if !utf8.Valid(content) {
		p.fail("invalid-utf8", 0, "document is not valid UTF-8")
		return nil
	}
	malformed := func(err error) {
		line, msg := 0, strings.TrimPrefix(err.Error(), "yaml: ")
		if m := yamlErrorLine.FindStringSubmatch(err.Error()); m != nil {
			line, _ = strconv.Atoi(m[1])
			msg = strings.TrimPrefix(err.Error(), m[0])
		}
		p.fail("malformed-yadr", line, "invalid YAML: %s", msg)
	}
	dec := yaml.NewDecoder(strings.NewReader(normalizeNewlines(string(content))))
	var doc, extra yaml.Node
	if err := dec.Decode(&doc); err != nil && !errors.Is(err, io.EOF) {
		malformed(err)
		return nil
	}
	if len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		p.fail("malformed-yadr", 0, "a YADR document must be a YAML mapping")
		return nil
	}
	switch err := dec.Decode(&extra); {
	case err == nil:
		p.fail("malformed-yadr", extra.Line, "input contains more than one YAML document; store one ADR per file")
		return nil
	case !errors.Is(err, io.EOF):
		malformed(err)
		return nil
	}
	aliases, size := 0, 0
	if !p.checkStructure(doc.Content[0], &aliases, &size) {
		return nil
	}
	return doc.Content[0]
}

// checkStructure rejects, in the whole document, duplicate and non-scalar
// keys, merge keys, aliases that do not refer to a scalar, and excessive
// alias use. It never follows an alias into a collection.
func (p *yadrParser) checkStructure(n *yaml.Node, aliases, size *int) bool {
	bad := func(line int, format string, args ...any) bool {
		p.fail("malformed-yadr", line, format, args...)
		return false
	}
	if n.Kind == yaml.AliasNode {
		if n.Alias == nil || n.Alias.Kind != yaml.ScalarNode {
			return bad(n.Line, "alias *%s does not refer to a scalar value; only scalar aliases are supported", n.Value)
		}
		*aliases++
		*size += len(n.Alias.Value)
		if *aliases > maxYADRAliases || *size > maxYADRAliasBytes {
			return bad(n.Line, "document uses too many aliases (limit: %d aliases, %d bytes of referenced text)", maxYADRAliases, maxYADRAliasBytes)
		}
		return true
	}
	if n.Kind != yaml.MappingNode {
		for _, c := range n.Content {
			if !p.checkStructure(c, aliases, size) {
				return false
			}
		}
		return true
	}
	seen := make(map[string]bool, len(n.Content)/2)
	for i := 0; i+1 < len(n.Content); i += 2 {
		key := n.Content[i]
		switch {
		case key.Kind != yaml.ScalarNode:
			return bad(key.Line, "mapping keys must be plain scalar values")
		case key.ShortTag() == "!!merge":
			return bad(key.Line, "merge keys (<<) are not supported")
		case seen[key.Value]:
			return bad(key.Line, "key %q is defined more than once", key.Value)
		}
		seen[key.Value] = true
		if !p.checkStructure(n.Content[i+1], aliases, size) {
			return false
		}
	}
	return true
}

// yadrMap is a mapping with its path for messages and the keys read so far.
type yadrMap struct {
	path string
	node *yaml.Node
	used map[string]bool
}

// mapping returns n as a mapping; absent, null and invalid values yield an
// empty one.
func (p *yadrParser) mapping(n *yaml.Node, path string) yadrMap {
	m := yadrMap{path: path, used: map[string]bool{}}
	if !isNull(n) {
		if n.Kind == yaml.MappingNode {
			m.node = n
		} else {
			p.fail("invalid-field", n.Line, "%q must be a mapping", path)
		}
	}
	return m
}

func (m yadrMap) join(key string) string {
	if m.path == "" {
		return key
	}
	return m.path + "." + key
}

// get returns the value of key, or nil when it is absent.
func (m yadrMap) get(key string) *yaml.Node {
	m.used[key] = true
	if m.node != nil {
		for i := 0; i+1 < len(m.node.Content); i += 2 {
			if m.node.Content[i].Value == key {
				return m.node.Content[i+1]
			}
		}
	}
	return nil
}

// reportUnknown warns about keys that were never read, so that misspelled
// fields do not disappear silently.
func (p *yadrParser) reportUnknown(m yadrMap) {
	if m.node == nil {
		return
	}
	for i := 0; i+1 < len(m.node.Content); i += 2 {
		if key := m.node.Content[i]; !m.used[key.Value] {
			p.structural("unknown-field", Warning, key.Line, "%q is not a recognised YADR field; its content is not included in the instructions", m.join(key.Value))
		}
	}
}

// either returns the value of one of two alternative spellings of a field.
func (p *yadrParser) either(a, b *yaml.Node, pathA, pathB string) (*yaml.Node, string) {
	if a != nil && b != nil {
		p.fail("conflicting-fields", max(a.Line, b.Line), "%q and %q are alternative names of the same field; use only one", pathA, pathB)
	}
	if a == nil && b != nil {
		return b, pathB
	}
	return a, pathA
}

func isNull(n *yaml.Node) bool {
	return n == nil || n.Kind == yaml.ScalarNode && n.ShortTag() == "!!null"
}

// fragment is decoded scalar text. line is the document line of its first
// text line; literal reports whether further text lines map to document
// lines one to one.
type fragment struct {
	text    string
	line    int
	literal bool
}

// text returns the decoded text of a scalar or scalar alias with surrounding
// blank lines removed.
func (p *yadrParser) text(n *yaml.Node, path string) fragment {
	if isNull(n) {
		return fragment{}
	}
	value := n
	if n.Kind == yaml.AliasNode {
		if value = n.Alias; isNull(value) {
			return fragment{}
		}
	}
	if value.Kind != yaml.ScalarNode {
		p.fail("invalid-field", n.Line, "%q must be a text value", path)
		return fragment{}
	}
	switch value.ShortTag() {
	case "!!str", "!!int", "!!float", "!!bool", "!!timestamp":
	default:
		p.fail("invalid-field", n.Line, "%q has the unsupported YAML tag %s", path, value.ShortTag())
		return fragment{}
	}
	lines := strings.Split(normalizeNewlines(value.Value), "\n")
	f := fragment{text: slice(lines, 0, len(lines)), line: n.Line}
	if strings.IndexFunc(f.text, func(r rune) bool { return unicode.IsControl(r) && r != '\n' && r != '\t' }) >= 0 {
		p.fail("invalid-field", n.Line, "%q contains control characters", path)
		return fragment{}
	}
	if n.Kind == yaml.ScalarNode && n.Style&yaml.LiteralStyle != 0 {
		f.literal = true
		f.line++
		for i := 0; i < len(lines) && strings.TrimSpace(lines[i]) == ""; i++ {
			f.line++
		}
	}
	return f
}

// line returns a trimmed single-line text value.
func (p *yadrParser) line(n *yaml.Node, path string) string {
	f := p.text(n, path)
	if strings.Contains(f.text, "\n") {
		p.fail("invalid-field", n.Line, "%q must be a single line", path)
		return ""
	}
	return strings.TrimSpace(f.text)
}

// prose returns free text that is copied into section id as it is.
func (p *yadrParser) prose(id SectionID, n *yaml.Node, path string) string {
	f := p.text(n, path)
	if f.text == "" {
		return ""
	}
	const sentinel = "end"
	headings, _ := parseBody([]byte(f.text + "\n\n# " + sentinel))
	if len(headings) == 0 || headings[len(headings)-1].raw != sentinel {
		p.fail("unclosed-block", n.Line, "%q leaves a code fence or HTML block open, which would hide the generated content after it", path)
		return ""
	}
	p.findings(id, f)
	return f.text
}

// list returns a sequence of text values as a Markdown bullet list.
func (p *yadrParser) list(id SectionID, n *yaml.Node, path string) string {
	if isNull(n) {
		return ""
	}
	if n.Kind != yaml.SequenceNode {
		p.fail("invalid-field", n.Line, "%q must be a list", path)
		return ""
	}
	var items []string
	for i, item := range n.Content {
		f := p.text(item, fmt.Sprintf("%s[%d]", path, i))
		if f.text == "" {
			continue
		}
		lines := strings.Split(f.text, "\n")
		for j := 1; j < len(lines); j++ {
			if strings.TrimSpace(lines[j]) != "" {
				lines[j] = "  " + lines[j]
			}
		}
		f.text = "- " + strings.Join(lines, "\n")
		p.findings(id, f)
		items = append(items, f.text)
	}
	return strings.Join(items, "\n")
}

// findings records the content findings of a fragment of section id.
func (p *yadrParser) findings(id SectionID, f fragment) {
	body := []byte(f.text)
	_, blocks := parseBody(body)
	for _, b := range blocks {
		line := f.line
		if f.literal {
			line += b.line
		}
		if diags := contentFindings(b, body, p.doc.Source, line, false); len(diags) > 0 {
			if p.doc.content == nil {
				p.doc.content = map[SectionID][]Diagnostic{}
			}
			p.doc.content[id] = append(p.doc.content[id], diags...)
		}
	}
}

func (p *yadrParser) setSection(id SectionID, n *yaml.Node, content string) {
	if n == nil {
		return
	}
	if p.doc.Sections == nil {
		p.doc.Sections = map[SectionID]string{}
	}
	p.doc.Sections[id] = content
}

// document maps the root mapping to the canonical model.
func (p *yadrParser) document(rootNode *yaml.Node) {
	root := p.mapping(rootNode, "")
	p.metadata(p.mapping(root.get("metadata"), "metadata"))
	p.title(root.get("title"))

	n := root.get("context-and-problem-statement")
	p.setSection(SectionContext, n, p.prose(SectionContext, n, "context-and-problem-statement"))
	n = root.get("decision-drivers")
	p.setSection(SectionDecisionDrivers, n, p.list(SectionDecisionDrivers, n, "decision-drivers"))
	options := root.get("considered-options")
	p.setSection(SectionConsideredOptions, options, p.list(SectionConsideredOptions, options, "considered-options"))

	p.prosAndCons(root.get("pros-and-cons-of-the-options"), options)
	p.outcome(root)

	n = root.get("more-information")
	p.setSection(SectionMoreInformation, n, p.prose(SectionMoreInformation, n, "more-information"))

	ext := p.mapping(root.get(extensionKey), extensionKey)
	for _, e := range yadrExtensions {
		n, path := ext.get(e.key), ext.join(e.key)
		if n != nil && n.Kind == yaml.SequenceNode {
			p.setSection(e.id, n, p.list(e.id, n, path))
		} else {
			p.setSection(e.id, n, p.prose(e.id, n, path))
		}
	}
	p.reportUnknown(ext)
	p.reportUnknown(root)
}

// metadata reads the properties that MADR frontmatter has too. As there,
// other properties are allowed and ignored.
func (p *yadrParser) metadata(m yadrMap) {
	p.doc.Status = ParseStatus(p.line(m.get("status"), "metadata.status"))
	p.doc.Date = p.line(m.get("date"), "metadata.date")
	makers := m.get("decision-makers")
	nodes := []*yaml.Node{makers}
	if makers != nil && makers.Kind == yaml.SequenceNode {
		nodes = makers.Content
	}
	for _, n := range nodes {
		if v := p.line(n, "metadata.decision-makers"); v != "" {
			p.doc.DecisionMakers = append(p.doc.DecisionMakers, v)
		}
	}
}

func (p *yadrParser) title(n *yaml.Node) {
	if n == nil {
		p.fail("missing-h1", 0, "document has no 'title'")
		return
	}
	before := len(p.errs)
	p.doc.Title = p.line(n, "title")
	switch t := p.doc.Title; {
	case t == "" && len(p.errs) == before:
		p.fail("empty-h1", n.Line, "'title' is empty")
	case strings.HasPrefix(t, "{") && strings.HasSuffix(t, "}"):
		p.structural("placeholder-title", Warning, n.Line, "title %q is a template placeholder; is this file a YADR template rather than an ADR? (exclude it or write a title)", t)
	}
}

// outcome reads decision-outcome, and confirmation from either of the two
// places where upstream templates put it.
func (p *yadrParser) outcome(root yadrMap) {
	node := root.get("decision-outcome")
	topConfirmation := root.get("confirmation")
	if node == nil {
		p.fail("missing-decision-outcome", 0, "document has no 'decision-outcome'")
		return
	}
	outcome := p.mapping(node, "decision-outcome")

	chosen := p.mapping(outcome.get("chosen-option"), outcome.join("chosen-option"))
	link := p.line(chosen.get("link"), chosen.join("link"))
	var parts []string
	if link != "" {
		text := "Chosen option: " + link
		p.findings(SectionDecision, fragment{text: text, line: chosen.get("link").Line})
		parts = append(parts, text)
	}
	if j := p.prose(SectionDecision, chosen.get("justification"), chosen.join("justification")); j != "" {
		parts = append(parts, j)
	}
	p.doc.Decision = strings.Join(parts, "\n\n")
	p.reportUnknown(chosen)

	cons := p.mapping(outcome.get("consequences"), outcome.join("consequences"))
	var pieces []string
	for _, part := range []struct{ heading, key, alt string }{
		{"Positive Consequences", "positive", "good"},
		{"Neutral Consequences", "neutral", ""},
		{"Negative Consequences", "negative", "bad"},
	} {
		n, path := cons.get(part.key), cons.join(part.key)
		if part.alt != "" {
			n, path = p.either(n, cons.get(part.alt), path, cons.join(part.alt))
		}
		if c := p.list(SectionConsequences, n, path); c != "" {
			pieces = append(pieces, "##### "+part.heading+"\n\n"+c)
		}
	}
	p.doc.Consequences = strings.Join(pieces, "\n\n")
	p.reportUnknown(cons)

	confirmation, path := p.either(outcome.get("confirmation"), topConfirmation, outcome.join("confirmation"), "confirmation")
	p.doc.Confirmation = p.prose(SectionConfirmation, confirmation, path)
	p.reportUnknown(outcome)

	if link == "" && (p.doc.Decision != "" || p.doc.Consequences != "" || p.doc.Confirmation != "") {
		p.structural("missing-chosen-option", Info, node.Line, "'decision-outcome.chosen-option.link' is missing or empty; state the chosen option so that agents see the decision itself")
	}
}

// prosAndCons renders each option as a generated level-5 heading followed by
// its description and arguments, in source order.
func (p *yadrParser) prosAndCons(node, options *yaml.Node) {
	const path = "pros-and-cons-of-the-options"
	m := p.mapping(node, path)
	var pieces []string
	if m.node != nil {
		titles := optionTitles(options)
		for i := 0; i+1 < len(m.node.Content); i += 2 {
			key := m.node.Content[i]
			title, ok := titles[key.Value]
			if !ok {
				title = p.line(key, path+" key")
			}
			opt := p.mapping(m.node.Content[i+1], m.join(key.Value))
			var parts []string
			if d := p.prose(SectionProsAndCons, opt.get("description"), opt.join("description")); d != "" {
				parts = append(parts, d)
			}
			for _, arg := range []struct{ heading, key string }{{"Pros", "pros"}, {"Neutral", "neutral"}, {"Cons", "cons"}} {
				if l := p.list(SectionProsAndCons, opt.get(arg.key), opt.join(arg.key)); l != "" {
					parts = append(parts, "###### "+arg.heading+"\n\n"+l)
				}
			}
			p.reportUnknown(opt)
			if len(parts) > 0 {
				pieces = append(pieces, "##### "+title+"\n\n"+strings.Join(parts, "\n\n"))
			}
		}
	}
	p.setSection(SectionProsAndCons, node, strings.Join(pieces, "\n\n"))
}

// optionTitles maps the anchor names of considered-options to the option
// titles. Anchors that are ambiguous or whose title is not a single line are
// left out, so the key itself is shown.
func optionTitles(options *yaml.Node) map[string]string {
	titles := map[string]string{}
	if options == nil || options.Kind != yaml.SequenceNode {
		return titles
	}
	seen := map[string]bool{}
	for _, n := range options.Content {
		if n.Kind != yaml.ScalarNode || n.Anchor == "" {
			continue
		}
		title := strings.TrimSpace(n.Value)
		if seen[n.Anchor] || title == "" || strings.ContainsAny(title, "\r\n") {
			delete(titles, n.Anchor)
		} else {
			titles[n.Anchor] = title
		}
		seen[n.Anchor] = true
	}
	return titles
}
