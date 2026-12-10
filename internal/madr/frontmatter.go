package madr

import (
	"fmt"
	"strings"

	"go.yaml.in/yaml/v3"
)

// frontmatter is the result of splitting a document into YAML frontmatter and
// Markdown body.
type frontmatter struct {
	status string
	// bodyLine is the 0-based line index of the first body line within the
	// whole (normalised) document.
	bodyLine int
	body     string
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
			status, err := frontmatterStatus(strings.Join(yamlLines, "\n"))
			if err != nil {
				return frontmatter{}, err
			}
			return frontmatter{
				status:   status,
				bodyLine: i + 2,
				body:     strings.Join(lines[i+1:], "\n"),
			}, nil
		}
		yamlLines = append(yamlLines, line)
	}
	return frontmatter{}, fmt.Errorf("frontmatter is opened with '---' but never closed")
}

// frontmatterStatus parses the YAML and returns the status value. Additional
// properties are allowed and ignored. Parsing into a yaml.Node never expands
// aliases into Go values.
func frontmatterStatus(src string) (string, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(src), &doc); err != nil {
		return "", fmt.Errorf("invalid YAML frontmatter: %w", err)
	}
	if doc.Kind == 0 || len(doc.Content) == 0 {
		return "", nil // empty frontmatter
	}
	root := doc.Content[0]
	if root.Kind == yaml.ScalarNode && root.Tag == "!!null" {
		return "", nil
	}
	if root.Kind != yaml.MappingNode {
		return "", fmt.Errorf("YAML frontmatter must be a mapping")
	}

	var status *yaml.Node
	for i := 0; i+1 < len(root.Content); i += 2 {
		key := root.Content[i]
		if key.Kind != yaml.ScalarNode || !strings.EqualFold(key.Value, "status") {
			continue
		}
		if status != nil {
			return "", fmt.Errorf("YAML frontmatter defines 'status' more than once")
		}
		status = root.Content[i+1]
	}
	if status == nil {
		return "", nil
	}
	if status.Kind != yaml.ScalarNode {
		return "", fmt.Errorf("YAML frontmatter 'status' must be a scalar value")
	}
	if status.Tag == "!!null" {
		return "", nil
	}
	return strings.TrimSpace(status.Value), nil
}
