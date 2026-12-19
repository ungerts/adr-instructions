package madr

import "fmt"

// Format is the concrete syntax of an ADR document.
type Format string

// Input formats.
const (
	// FormatMADR is Markdown with optional YAML frontmatter (ParseDocument).
	FormatMADR Format = "madr"
	// FormatYADR is the YAML port of MADR (ParseYADR).
	FormatYADR Format = "yadr"
)

// Formats lists the supported input formats in canonical order.
var Formats = []Format{FormatMADR, FormatYADR}

// ParseFormat validates an input format identifier.
func ParseFormat(s string) (Format, error) {
	for _, f := range Formats {
		if string(f) == s {
			return f, nil
		}
	}
	return "", fmt.Errorf("unknown input format %q (supported: madr, yadr)", s)
}
