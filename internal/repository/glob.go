package repository

import (
	"fmt"
	"path"
	"strings"
)

// ValidatePattern reports whether pattern is a valid glob.
func ValidatePattern(pattern string) error {
	if strings.TrimSpace(pattern) == "" {
		return fmt.Errorf("empty glob pattern")
	}
	if strings.Contains(pattern, `\`) {
		return fmt.Errorf("glob pattern %q must use '/' as separator", pattern)
	}
	for _, seg := range strings.Split(pattern, "/") {
		if seg == "**" {
			continue
		}
		if _, err := path.Match(seg, ""); err != nil {
			return fmt.Errorf("invalid glob pattern %q: %w", pattern, err)
		}
	}
	return nil
}

// Match reports whether the slash-separated relative path name matches
// pattern. Matching is case-sensitive and segment-based:
//
//   - "*" matches any sequence of characters within one path segment,
//   - "?" matches one character within a segment,
//   - "[...]" matches a character class (see path.Match),
//   - a segment consisting of "**" matches zero or more whole segments.
//
// A pattern without "/" therefore matches only files directly in the base
// directory; use "**/*.md" to match at any depth. The pattern must be valid
// (see ValidatePattern).
func Match(pattern, name string) bool {
	return matchSegments(strings.Split(pattern, "/"), strings.Split(name, "/"))
}

func matchSegments(pattern, name []string) bool {
	for len(pattern) > 0 {
		if pattern[0] == "**" {
			rest := pattern[1:]
			for i := 0; i <= len(name); i++ {
				if matchSegments(rest, name[i:]) {
					return true
				}
			}
			return false
		}
		if len(name) == 0 {
			return false
		}
		if ok, _ := path.Match(pattern[0], name[0]); !ok {
			return false
		}
		pattern, name = pattern[1:], name[1:]
	}
	return len(name) == 0
}

// MatchAny reports whether name matches at least one pattern.
func MatchAny(patterns []string, name string) bool {
	for _, p := range patterns {
		if Match(p, name) {
			return true
		}
	}
	return false
}
