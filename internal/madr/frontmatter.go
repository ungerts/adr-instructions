package madr

import (
	"fmt"
	"strings"

	"go.yaml.in/yaml/v3"
)

// frontmatter is the result of splitting a document into YAML frontmatter and
// Markdown body.
type frontmatter struct {
	meta metadata
	// bodyLine is the 0-based line index of the first body line within the
	// whole (normalised) document.
	bodyLine int
	body     string
}

// metadata holds the frontmatter properties the tool uses. Other properties
// are allowed and ignored.
type metadata struct {
	status         string
	date           string
	decisionMakers []string
}

// splitFrontmatter separates optional YAML frontmatter from the body.
//
// Frontmatter is recognised only when the very first line is "---" (trailing
// whitespace allowed). It ends at the next line that is "---" or "...". A
// document that opens frontmatter but never closes it is rejected rather than
// guessed at. The text must already be LF-normalised.
func splitFrontmatter(text string) (frontmatter, error) {
	first, rest, found := strings.Cut(text, "\n")
	if strings.TrimRight(first, " \t") != "---" {
		return frontmatter{body: text}, nil
	}
	if !found {
		return frontmatter{}, fmt.Errorf("frontmatter is opened with '---' but never closed")
	}

	var yamlLines []string
	lines := strings.Split(rest, "\n")
	for i, line := range lines {
		trimmed := strings.TrimRight(line, " \t")
		if trimmed == "---" || trimmed == "..." {
			meta, err := parseMetadata(strings.Join(yamlLines, "\n"))
			if err != nil {
				return frontmatter{}, err
			}
			return frontmatter{
				meta:     meta,
				bodyLine: i + 2,
				body:     strings.Join(lines[i+1:], "\n"),
			}, nil
		}
		yamlLines = append(yamlLines, line)
	}
	return frontmatter{}, fmt.Errorf("frontmatter is opened with '---' but never closed")
}

// parseMetadata parses the YAML frontmatter. Keys are matched
// case-insensitively. Parsing into a yaml.Node never expands aliases into Go
// values; alias nodes are rejected for the properties read here.
//
//   - status: a scalar.
//   - date: a scalar, kept as written (not reformatted).
//   - decision-makers: a scalar (one entry) or a sequence of scalars, kept as
//     written; a comma-separated scalar is not split.
//
// The source must be a single YAML document.
func parseMetadata(src string) (metadata, error) {
	doc, extraLine, err := decodeYAML(src)
	if err != nil {
		return metadata{}, fmt.Errorf("invalid YAML frontmatter: %w", err)
	}
	if extraLine > 0 {
		return metadata{}, fmt.Errorf("YAML frontmatter contains more than one YAML document")
	}
	if doc.Kind == 0 || len(doc.Content) == 0 {
		return metadata{}, nil // empty frontmatter
	}
	root := doc.Content[0]
	if root.Kind == yaml.ScalarNode && root.Tag == "!!null" {
		return metadata{}, nil
	}
	if root.Kind != yaml.MappingNode {
		return metadata{}, fmt.Errorf("YAML frontmatter must be a mapping")
	}

	values := map[string]*yaml.Node{}
	for i := 0; i+1 < len(root.Content); i += 2 {
		key := root.Content[i]
		if key.Kind != yaml.ScalarNode {
			continue
		}
		name := strings.ToLower(key.Value)
		if name != "status" && name != "date" && name != "decision-makers" {
			continue
		}
		if values[name] != nil {
			return metadata{}, fmt.Errorf("YAML frontmatter defines %q more than once", name)
		}
		values[name] = root.Content[i+1]
	}

	var m metadata
	if m.status, err = scalar(values["status"], "status"); err != nil {
		return metadata{}, err
	}
	if m.date, err = scalar(values["date"], "date"); err != nil {
		return metadata{}, err
	}
	if n := values["decision-makers"]; n != nil && n.Kind == yaml.SequenceNode {
		for _, item := range n.Content {
			v, err := scalar(item, "decision-makers")
			if err != nil {
				return metadata{}, err
			}
			if v != "" {
				m.decisionMakers = append(m.decisionMakers, v)
			}
		}
	} else {
		v, err := scalar(n, "decision-makers")
		if err != nil {
			return metadata{}, fmt.Errorf("%w or a list of scalar values", err)
		}
		if v != "" {
			m.decisionMakers = []string{v}
		}
	}
	return m, nil
}

// scalar returns the trimmed value of a scalar node; nil and null are "". The
// values are rendered on one line, so line breaks and other control characters
// are rejected.
func scalar(n *yaml.Node, name string) (string, error) {
	if n == nil {
		return "", nil
	}
	if n.Kind != yaml.ScalarNode {
		return "", fmt.Errorf("YAML frontmatter %q must be a scalar value", name)
	}
	if n.Tag == "!!null" {
		return "", nil
	}
	value := strings.TrimSpace(n.Value)
	if hasControl(value, "") {
		return "", fmt.Errorf("YAML frontmatter %q must be a single line without control characters", name)
	}
	return value, nil
}
