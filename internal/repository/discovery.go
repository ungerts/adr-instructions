// Package repository discovers ADR files and performs the filesystem
// operations of the application: safe reads, path checks and atomic writes.
package repository

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/ungerts/adr-instructions/internal/madr"
)

// Scope describes where ADRs are discovered.
type Scope struct {
	// Root is the absolute, cleaned repository root.
	Root string
	// SourceDir is the absolute, cleaned ADR source directory inside Root.
	SourceDir string
	// Include and Exclude are glob patterns relative to SourceDir.
	Include, Exclude []string
}

// Document is a discovered ADR file.
type Document struct {
	// Path is the absolute filesystem path.
	Path string
	// Source is the repository-relative path with forward slashes; it is the
	// source identifier used in generated output.
	Source string
	// SourceRel is the path relative to the source directory.
	SourceRel string
}

// Selects reports whether the file at path (absolute) lies inside the
// source directory and is selected by the include and exclude patterns.
func (s Scope) Selects(path string) bool {
	rel, ok := relativeInside(s.SourceDir, path)
	if !ok || rel == "." {
		return false
	}
	return MatchAny(s.Include, rel) && !MatchAny(s.Exclude, rel)
}

// Discover returns the selected ADR files, ordered by source-relative path.
//
// Discovery is recursive and never follows symbolic links: a symbolic link
// matching the patterns is skipped with a "symlink-skipped" info diagnostic,
// as is any other non-regular file ("special-file-skipped"). The source
// directory and its parents below the root must be real directories, so the
// source cannot be redirected to a place outside the root.
func (s Scope) Discover() ([]Document, []madr.Diagnostic, error) {
	if _, ok := relativeInside(s.Root, s.SourceDir); !ok {
		return nil, nil, fmt.Errorf("ADR source directory %q is outside the repository root %q", s.SourceDir, s.Root)
	}
	if err := s.checkSourceDir(); err != nil {
		return nil, nil, err
	}

	var docs []Document
	var diags []madr.Diagnostic
	err := filepath.WalkDir(s.SourceDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !s.Selects(path) {
			return nil
		}
		source := s.displayPath(path)
		switch {
		case d.Type()&fs.ModeSymlink != 0:
			diags = append(diags, madr.Diagnostic{Code: "symlink-skipped", Severity: madr.Info, Source: source,
				Message: "symbolic link is not followed and was skipped"})
		case !d.Type().IsRegular():
			diags = append(diags, madr.Diagnostic{Code: "special-file-skipped", Severity: madr.Info, Source: source,
				Message: "not a regular file; skipped"})
		default:
			rel, _ := relativeInside(s.SourceDir, path)
			docs = append(docs, Document{Path: path, Source: source, SourceRel: rel})
		}
		return nil
	})
	if err != nil {
		return nil, nil, fmt.Errorf("discovering ADRs: %w", err)
	}
	sort.Slice(docs, func(i, j int) bool { return docs[i].SourceRel < docs[j].SourceRel })
	return docs, diags, nil
}

// checkSourceDir verifies that every path component from the root to the
// source directory is a real directory, not a symbolic link or junction.
func (s Scope) checkSourceDir() error {
	rel, _ := relativeInside(s.Root, s.SourceDir)
	if rel == "." {
		return nil
	}
	current := s.Root
	for _, part := range strings.Split(rel, "/") {
		current = filepath.Join(current, part)
		info, err := os.Lstat(current)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			return fmt.Errorf("ADR source directory %q does not exist", s.displayPath(s.SourceDir))
		case err != nil:
			return fmt.Errorf("ADR source directory: %w", err)
		case info.Mode()&fs.ModeSymlink != 0:
			return fmt.Errorf("ADR source directory %q: %q is a symbolic link, which is not followed", s.displayPath(s.SourceDir), s.displayPath(current))
		case info.Mode()&fs.ModeIrregular != 0:
			// Windows junctions and other mount points.
			return fmt.Errorf("ADR source directory %q: %q is a junction or similar link, which is not followed", s.displayPath(s.SourceDir), s.displayPath(current))
		case !info.IsDir():
			return fmt.Errorf("ADR source path %q is not a directory", s.displayPath(current))
		}
	}
	return nil
}

// displayPath returns path relative to the root with forward slashes.
func (s Scope) displayPath(path string) string {
	if rel, ok := relativeInside(s.Root, path); ok {
		return rel
	}
	return filepath.ToSlash(path)
}
