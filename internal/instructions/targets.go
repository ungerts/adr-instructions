// Package instructions projects parsed ADRs into deterministic agent
// instructions: the canonical Markdown body, the JSON representation, and the
// managed-section transformations of instruction files. Everything here is a
// pure transformation; no function touches the filesystem.
package instructions

import (
	"fmt"
	"regexp"
	"strings"
)

// Target is a repository-level instruction file for a coding agent. Targets
// differ only in their default location, optional size-warning threshold and
// optional prefix for new files. The instruction body depends only on the
// view selected for the target (see View); targets with the same view receive
// the same body.
type Target struct {
	ID string
	// Path is the default output path relative to the repository root,
	// using forward slashes.
	Path string
	// LineLimit is the line count above which a line-threshold-exceeded
	// warning is reported; 0 means no threshold.
	LineLimit int
	// NewFilePrefix is written before the generated content when the tool
	// creates or wholly replaces the file (for example required frontmatter).
	// It is never inserted into an existing file with a managed section.
	NewFilePrefix string
}

// DefaultTargetID is the target used when none is configured, matching the
// reference Maven plugin.
const DefaultTargetID = "github-copilot"

// cursorRulePrefix is the frontmatter of a Cursor project rule that is
// always applied.
const cursorRulePrefix = `---
description: Architecture decisions derived from the repository's ADRs
alwaysApply: true
---

`

// Targets returns the built-in targets in their canonical order.
func Targets() []Target {
	return []Target{
		{ID: "github-copilot", Path: ".github/copilot-instructions.md", LineLimit: 1000},
		{ID: "claude-code", Path: "CLAUDE.md", LineLimit: 200},
		{ID: "agents-md", Path: "AGENTS.md"},
		{ID: "gemini-cli", Path: "GEMINI.md"},
		{ID: "cursor", Path: ".cursor/rules/adr-instructions.mdc", NewFilePrefix: cursorRulePrefix},
	}
}

// TargetIDs returns the identifiers of the built-in targets followed by those
// of the custom targets.
func TargetIDs(custom []Target) []string {
	var ids []string
	for _, t := range append(Targets(), custom...) {
		ids = append(ids, t.ID)
	}
	return ids
}

var customIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

// ValidateCustomTargets checks user-defined targets: identifiers must be
// lower-case letters, digits and hyphens, unique and different from the
// built-in identifiers; paths must be non-empty, relative and use '/'; line
// limits must not be negative.
func ValidateCustomTargets(custom []Target) error {
	seen := map[string]bool{}
	for _, t := range Targets() {
		seen[t.ID] = true
	}
	for _, t := range custom {
		switch {
		case !customIDPattern.MatchString(t.ID):
			return fmt.Errorf("custom target id %q must consist of lower-case letters, digits and hyphens", t.ID)
		case seen[t.ID]:
			return fmt.Errorf("custom target id %q is already defined", t.ID)
		case strings.TrimSpace(t.Path) == "":
			return fmt.Errorf("custom target %q: path must not be empty", t.ID)
		case strings.Contains(t.Path, `\`) || strings.HasPrefix(t.Path, "/") || (len(t.Path) > 1 && t.Path[1] == ':'):
			return fmt.Errorf("custom target %q: path must be relative and use '/'", t.ID)
		case t.LineLimit < 0:
			return fmt.Errorf("custom target %q: lineLimit must not be negative", t.ID)
		}
		seen[t.ID] = true
	}
	return nil
}

// LookupTarget resolves a target identifier (case-insensitive) among the
// built-in and custom targets.
func LookupTarget(id string, custom []Target) (Target, error) {
	normalized := strings.ToLower(strings.TrimSpace(id))
	for _, t := range append(Targets(), custom...) {
		if t.ID == normalized {
			return t, nil
		}
	}
	return Target{}, fmt.Errorf("unsupported target %q (supported: %s)", id, strings.Join(TargetIDs(custom), ", "))
}

// ResolveTargets looks up ids and removes duplicates, keeping the first
// occurrence.
func ResolveTargets(ids []string, custom []Target) ([]Target, error) {
	var result []Target
	seen := map[string]bool{}
	for _, id := range ids {
		t, err := LookupTarget(id, custom)
		if err != nil {
			return nil, err
		}
		if seen[t.ID] {
			continue
		}
		seen[t.ID] = true
		result = append(result, t)
	}
	return result, nil
}

// LineCount returns the number of lines in s. A final line without a
// terminating newline counts as a line; an empty string has zero lines.
func LineCount(s string) int {
	n := strings.Count(s, "\n")
	if s != "" && !strings.HasSuffix(s, "\n") {
		n++
	}
	return n
}
