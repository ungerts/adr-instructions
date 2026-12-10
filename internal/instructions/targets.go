// Package instructions projects parsed ADRs into deterministic agent
// instructions: the canonical Markdown body, the JSON representation, and the
// managed-section transformations of instruction files. Everything here is a
// pure transformation; no function touches the filesystem.
package instructions

import (
	"fmt"
	"strings"
)

// Target is a repository-level instruction file for a coding agent. Targets
// differ only in their default location and optional size-warning threshold;
// the instruction body is identical for every target.
type Target struct {
	ID string
	// Path is the default output path relative to the repository root,
	// using forward slashes.
	Path string
	// LineLimit is the line count above which a line-threshold-exceeded
	// warning is reported; 0 means no threshold.
	LineLimit int
}

// DefaultTargetID is the target used when none is configured, matching the
// reference Maven plugin.
const DefaultTargetID = "github-copilot"

// Targets returns the supported targets in their canonical order.
func Targets() []Target {
	return []Target{
		{ID: "github-copilot", Path: ".github/copilot-instructions.md", LineLimit: 1000},
		{ID: "claude-code", Path: "CLAUDE.md", LineLimit: 200},
		{ID: "agents-md", Path: "AGENTS.md"},
	}
}

// TargetIDs returns the supported target identifiers.
func TargetIDs() []string {
	var ids []string
	for _, t := range Targets() {
		ids = append(ids, t.ID)
	}
	return ids
}

// LookupTarget resolves a target identifier (case-insensitive).
func LookupTarget(id string) (Target, error) {
	normalized := strings.ToLower(strings.TrimSpace(id))
	for _, t := range Targets() {
		if t.ID == normalized {
			return t, nil
		}
	}
	return Target{}, fmt.Errorf("unsupported target %q (supported: %s)", id, strings.Join(TargetIDs(), ", "))
}

// ResolveTargets looks up ids and removes duplicates, keeping the first
// occurrence.
func ResolveTargets(ids []string) ([]Target, error) {
	var result []Target
	seen := map[string]bool{}
	for _, id := range ids {
		t, err := LookupTarget(id)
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
