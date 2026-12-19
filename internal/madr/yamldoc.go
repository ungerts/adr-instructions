package madr

import (
	"errors"
	"io"
	"strings"
	"unicode"

	"go.yaml.in/yaml/v3"
)

// decodeYAML decodes src, which must hold at most one YAML document; an
// empty source gives an empty node. The whole source is read: decoding only
// the first document would silently drop everything after it. extraLine is
// the line of a second document, or 0.
func decodeYAML(src string) (doc yaml.Node, extraLine int, err error) {
	dec := yaml.NewDecoder(strings.NewReader(src))
	if err := dec.Decode(&doc); err != nil {
		if errors.Is(err, io.EOF) {
			return yaml.Node{}, 0, nil
		}
		return doc, 0, err
	}
	var extra yaml.Node
	switch err := dec.Decode(&extra); {
	case err == nil:
		return doc, max(extra.Line, 1), nil
	case !errors.Is(err, io.EOF):
		return doc, 0, err
	}
	return doc, 0, nil
}

// hasControl reports whether s contains control characters other than tabs
// and the runes in allowed.
func hasControl(s, allowed string) bool {
	return strings.IndexFunc(s, func(r rune) bool {
		return unicode.IsControl(r) && r != '\t' && !strings.ContainsRune(allowed, r)
	}) >= 0
}
