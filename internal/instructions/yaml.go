package instructions

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"go.yaml.in/yaml/v3"
)

// JSONToYAML converts the JSON encoding of a projection to YAML. Deriving the
// YAML from the JSON bytes guarantees that both formats have the same fields,
// values and order.
//
// The style is fixed: two-space block style, keys in JSON order, one-line
// strings double-quoted (so that no YAML version reads them as another type)
// and multi-line strings as literal blocks where that represents the value
// exactly. The output ends with a newline.
func JSONToYAML(data []byte) ([]byte, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	node, err := yamlNode(dec)
	if err != nil {
		return nil, err
	}
	return encodeYAML(node)
}

func encodeYAML(node *yaml.Node) ([]byte, error) {
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(node); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// yamlNode reads the next JSON value from dec.
func yamlNode(dec *json.Decoder) (*yaml.Node, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	switch v := tok.(type) {
	case nil:
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!null", Value: "null"}, nil
	case string:
		return yamlString(v), nil
	case json.Delim:
		n := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		if v == '{' {
			n = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		}
		for dec.More() {
			if n.Kind == yaml.MappingNode {
				key, err := dec.Token()
				if err != nil {
					return nil, err
				}
				n.Content = append(n.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key.(string)})
			}
			child, err := yamlNode(dec)
			if err != nil {
				return nil, err
			}
			n.Content = append(n.Content, child)
		}
		_, err := dec.Token() // closing delimiter
		return n, err
	}
	return nil, fmt.Errorf("unsupported JSON value %v in a projection", tok)
}

// yamlString returns a string node: a literal block for multi-line text if it
// survives a round trip, otherwise a double-quoted scalar.
func yamlString(s string) *yaml.Node {
	n := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: s, Style: yaml.DoubleQuotedStyle}
	// YAML 1.1 parsers read U+0085, U+2028 and U+2029 as line breaks, YAML 1.2
	// parsers do not; only the escaped form is the same for both.
	if !strings.Contains(s, "\n") || strings.ContainsAny(s, "\u0085\u2028\u2029") {
		return n
	}
	literal := *n
	literal.Style = yaml.LiteralStyle
	// The value is checked as a nested mapping value, its position in a
	// projection, because block indentation is relative to the parent.
	probe := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Content: []*yaml.Node{
		{Kind: yaml.ScalarNode, Tag: "!!str", Value: "k"}, &literal}}
	if data, err := encodeYAML(probe); err == nil {
		var got struct {
			K string `yaml:"k"`
		}
		if yaml.Unmarshal(data, &got) == nil && got.K == s {
			return &literal
		}
	}
	return n
}
