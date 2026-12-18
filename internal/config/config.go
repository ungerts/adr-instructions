// Package config loads and validates the optional .adr-instructions.yaml
// configuration file and provides built-in defaults.
//
// Precedence is: explicitly supplied CLI flags, then the configuration file,
// then the defaults returned by Defaults. The CLI applies flag overrides on
// top of the Settings produced here.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/ungerts/adr-instructions/internal/instructions"
	"github.com/ungerts/adr-instructions/internal/madr"
	"github.com/ungerts/adr-instructions/internal/repository"
)

// DefaultFileName is the configuration file looked up in the repository root.
const DefaultFileName = ".adr-instructions.yaml"

// DefaultSource is the default ADR source directory, relative to the root.
const DefaultSource = "docs/decisions"

// File mirrors the configuration file. Pointer and nil-slice fields
// distinguish absent keys from explicit values.
type File struct {
	Source                   *string        `yaml:"source"`
	Targets                  []string       `yaml:"targets"`
	AcceptedStatuses         []string       `yaml:"acceptedStatuses"`
	Include                  []string       `yaml:"include"`
	Exclude                  []string       `yaml:"exclude"`
	IncludeNonAccepted       *bool          `yaml:"includeNonAccepted"`
	FailOnWarnings           *bool          `yaml:"failOnWarnings"`
	AllowEmpty               *bool          `yaml:"allowEmpty"`
	InitializeManagedSection *bool          `yaml:"initializeManagedSection"`
	OverwriteExistingFile    *bool          `yaml:"overwriteExistingFile"`
	WriteMode                *string        `yaml:"writeMode"`
	Compatibility            *string        `yaml:"compatibility"`
	ShowMetadata             *bool          `yaml:"showMetadata"`
	CustomTargets            []CustomTarget `yaml:"customTargets"`
	Sections                 *Sections      `yaml:"sections"`
}

// CustomTarget defines an additional instruction file.
type CustomTarget struct {
	ID        string `yaml:"id"`
	Path      string `yaml:"path"`
	LineLimit int    `yaml:"lineLimit"`
}

// Sections lists accepted MADR section names; each list replaces the
// English default.
type Sections struct {
	DecisionOutcome []string `yaml:"decisionOutcome"`
	Consequences    []string `yaml:"consequences"`
	Confirmation    []string `yaml:"confirmation"`
	// ChosenOption lists the expected prefixes of the Decision Outcome lead;
	// an empty list disables the missing-chosen-option check.
	ChosenOption []string `yaml:"chosenOption"`
}

// Settings is the resolved configuration.
type Settings struct {
	// Source is the ADR source directory relative to the root (or absolute
	// inside it), or "-" for standard input (CLI only).
	Source                   string
	Targets                  []string
	AcceptedStatuses         []string
	Include                  []string
	Exclude                  []string
	IncludeNonAccepted       bool
	FailOnWarnings           bool
	AllowEmpty               bool
	InitializeManagedSection bool
	OverwriteExistingFile    bool
	WriteMode                instructions.WriteMode
	Style                    instructions.Style
	ShowMetadata             bool
	CustomTargets            []instructions.Target
	Sections                 madr.Options
}

// Defaults returns the built-in settings.
func Defaults() Settings {
	return Settings{
		Source:           DefaultSource,
		Targets:          []string{instructions.DefaultTargetID},
		AcceptedStatuses: append([]string(nil), madr.DefaultAcceptedStatuses...),
		Include:          []string{"**/*.md"},
		WriteMode:        instructions.ManagedSection,
	}
}

// Load reads the configuration file. With explicit == "" the default file in
// root is read if it exists; an explicit path (relative paths resolve against
// root) must exist. found reports whether a file was read.
func Load(root, explicit string) (f File, found bool, err error) {
	path := filepath.Join(root, DefaultFileName)
	if explicit != "" {
		path = explicit
		if !filepath.IsAbs(path) {
			path = filepath.Join(root, path)
		}
	}
	data, err := repository.ReadRegularFile(path)
	if err != nil {
		if explicit == "" && errors.Is(err, fs.ErrNotExist) {
			return File{}, false, nil
		}
		return File{}, false, fmt.Errorf("reading configuration: %w", err)
	}
	f, err = Parse(data)
	if err != nil {
		return File{}, false, fmt.Errorf("configuration %s: %w", filepath.ToSlash(path), err)
	}
	return f, true, nil
}

// Parse decodes and validates configuration file content. Unknown keys,
// multiple YAML documents and invalid values are rejected.
func Parse(data []byte) (File, error) {
	var f File
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&f); err != nil {
		if errors.Is(err, io.EOF) {
			return File{}, nil // empty file
		}
		return File{}, err
	}
	var extra any
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		return File{}, fmt.Errorf("configuration must contain a single YAML document")
	}
	return f, f.validate()
}

func (f File) validate() error {
	if f.Source != nil {
		if err := ValidateSource(*f.Source); err != nil {
			return err
		}
		if *f.Source == "-" {
			return fmt.Errorf("source: '-' (standard input) is only supported as a command-line argument")
		}
	}
	if err := instructions.ValidateCustomTargets(f.customTargets()); err != nil {
		return fmt.Errorf("customTargets: %w", err)
	}
	if f.Targets != nil {
		if len(f.Targets) == 0 {
			return fmt.Errorf("targets: must not be empty")
		}
		if _, err := instructions.ResolveTargets(f.Targets, f.customTargets()); err != nil {
			return fmt.Errorf("targets: %w", err)
		}
	}
	if f.AcceptedStatuses != nil {
		if err := ValidateStatuses(f.AcceptedStatuses); err != nil {
			return fmt.Errorf("acceptedStatuses: %w", err)
		}
	}
	if f.Include != nil && len(f.Include) == 0 {
		return fmt.Errorf("include: must not be empty")
	}
	for _, list := range []struct {
		key      string
		patterns []string
	}{{"include", f.Include}, {"exclude", f.Exclude}} {
		if err := ValidatePatterns(list.patterns); err != nil {
			return fmt.Errorf("%s: %w", list.key, err)
		}
	}
	if f.WriteMode != nil {
		if _, err := instructions.ParseWriteMode(*f.WriteMode); err != nil {
			return fmt.Errorf("writeMode: %w", err)
		}
	}
	if f.Compatibility != nil {
		if _, err := instructions.ParseStyle(*f.Compatibility); err != nil {
			return fmt.Errorf("compatibility: %w", err)
		}
	}
	if f.Sections != nil {
		s := f.Sections
		for _, list := range []struct {
			key   string
			names []string
		}{{"decisionOutcome", s.DecisionOutcome}, {"consequences", s.Consequences}, {"confirmation", s.Confirmation}} {
			if list.names != nil && len(list.names) == 0 {
				return fmt.Errorf("sections.%s: must not be empty", list.key)
			}
		}
		if err := f.sectionOptions().Validate(); err != nil {
			return fmt.Errorf("sections: %w", err)
		}
	}
	return nil
}

func (f File) customTargets() []instructions.Target {
	var targets []instructions.Target
	for _, t := range f.CustomTargets {
		targets = append(targets, instructions.Target{ID: t.ID, Path: t.Path, LineLimit: t.LineLimit})
	}
	return targets
}

func (f File) sectionOptions() madr.Options {
	if f.Sections == nil {
		return madr.Options{}
	}
	return madr.Options{
		DecisionOutcome: f.Sections.DecisionOutcome,
		Consequences:    f.Sections.Consequences,
		Confirmation:    f.Sections.Confirmation,
		ChosenOption:    f.Sections.ChosenOption,
	}
}

// Resolve applies the file values on top of the defaults.
func (f File) Resolve() Settings {
	s := Defaults()
	if f.Source != nil {
		s.Source = *f.Source
	}
	if f.Targets != nil {
		s.Targets = f.Targets
	}
	if f.AcceptedStatuses != nil {
		s.AcceptedStatuses = f.AcceptedStatuses
	}
	if f.Include != nil {
		s.Include = f.Include
	}
	if f.Exclude != nil {
		s.Exclude = f.Exclude
	}
	setBool(&s.IncludeNonAccepted, f.IncludeNonAccepted)
	setBool(&s.FailOnWarnings, f.FailOnWarnings)
	setBool(&s.AllowEmpty, f.AllowEmpty)
	setBool(&s.InitializeManagedSection, f.InitializeManagedSection)
	setBool(&s.OverwriteExistingFile, f.OverwriteExistingFile)
	if f.WriteMode != nil {
		s.WriteMode, _ = instructions.ParseWriteMode(*f.WriteMode) // validated by Parse
	}
	if f.Compatibility != nil {
		s.Style, _ = instructions.ParseStyle(*f.Compatibility) // validated by Parse
	}
	setBool(&s.ShowMetadata, f.ShowMetadata)
	s.CustomTargets = f.customTargets()
	s.Sections = f.sectionOptions()
	return s
}

func setBool(dst *bool, v *bool) {
	if v != nil {
		*dst = *v
	}
}

// ValidateSource checks a source directory value.
func ValidateSource(s string) error {
	if strings.TrimSpace(s) == "" {
		return fmt.Errorf("source: must not be empty")
	}
	return nil
}

// ValidateStatuses checks accepted-status values.
func ValidateStatuses(statuses []string) error {
	if len(statuses) == 0 {
		return fmt.Errorf("must not be empty")
	}
	for _, s := range statuses {
		if strings.TrimSpace(s) == "" {
			return fmt.Errorf("status values must not be empty")
		}
	}
	return nil
}

// ValidatePatterns checks glob patterns.
func ValidatePatterns(patterns []string) error {
	for _, p := range patterns {
		if err := repository.ValidatePattern(p); err != nil {
			return err
		}
	}
	return nil
}
