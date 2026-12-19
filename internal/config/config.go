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
	"slices"
	"sort"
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

// DefaultExclude lists the files that are not ADRs although they often live
// in the ADR directory: index and README pages and MADR templates. A
// configured or command-line exclude list replaces it.
var DefaultExclude = []string{"**/index.md", "**/README.md", "**/readme.md", "**/template.md", "**/*-template.md"}

// DefaultExcludeYADR lists the additional default excludes when YADR input is
// enabled: YADR templates and this tool's own configuration file.
var DefaultExcludeYADR = []string{
	"**/template.yaml", "**/template.yml", "**/*-template.yaml", "**/*-template.yml",
	"**/yadr-template-*.yaml", "**/yadr-template-*.yml", "**/" + DefaultFileName,
}

// DefaultPatterns returns the default include and exclude patterns for the
// enabled input formats.
func DefaultPatterns(formats []madr.Format) (include, exclude []string) {
	if slices.Contains(formats, madr.FormatMADR) {
		include = append(include, "**/*.md")
	}
	exclude = append(exclude, DefaultExclude...)
	if slices.Contains(formats, madr.FormatYADR) {
		include = append(include, "**/*.yaml", "**/*.yml")
		exclude = append(exclude, DefaultExcludeYADR...)
	}
	return include, exclude
}

// File mirrors the configuration file. Pointer and nil-slice fields
// distinguish absent keys from explicit values.
type File struct {
	Source                   *string               `yaml:"source"`
	InputFormats             []string              `yaml:"inputFormats"`
	Targets                  []string              `yaml:"targets"`
	AcceptedStatuses         []string              `yaml:"acceptedStatuses"`
	Include                  []string              `yaml:"include"`
	Exclude                  []string              `yaml:"exclude"`
	MissingStatus            *string               `yaml:"missingStatus"`
	IncludeNonAccepted       *bool                 `yaml:"includeNonAccepted"`
	FailOnWarnings           *bool                 `yaml:"failOnWarnings"`
	AllowEmpty               *bool                 `yaml:"allowEmpty"`
	InitializeManagedSection *bool                 `yaml:"initializeManagedSection"`
	OverwriteExistingFile    *bool                 `yaml:"overwriteExistingFile"`
	WriteMode                *string               `yaml:"writeMode"`
	Compatibility            *string               `yaml:"compatibility"`
	ShowMetadata             *bool                 `yaml:"showMetadata"`
	CustomTargets            []CustomTarget        `yaml:"customTargets"`
	Sections                 *Sections             `yaml:"sections"`
	DefaultView              *string               `yaml:"defaultView"`
	Views                    map[string]ViewConfig `yaml:"views"`
	TargetViews              map[string]string     `yaml:"targetViews"`
}

// ViewConfig defines a named view. IncludeSections is required; an empty list
// selects the mandatory sections only.
type ViewConfig struct {
	Description     string    `yaml:"description"`
	IncludeSections *[]string `yaml:"includeSections"`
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
	// ConsequenceParts lists the names of H3 subsections of Decision Outcome
	// that hold part of the consequences (MADR 2.x); an empty list disables
	// them.
	ConsequenceParts []string `yaml:"consequenceParts"`
	// DecisionOutcomeSubsections is "ignore" (default) or "include": what
	// happens with unknown H3 subsections of Decision Outcome.
	DecisionOutcomeSubsections *string `yaml:"decisionOutcomeSubsections"`

	// Names of the additional H2 sections that views can select.
	Context                  []string `yaml:"context"`
	DecisionDrivers          []string `yaml:"decisionDrivers"`
	ConsideredOptions        []string `yaml:"consideredOptions"`
	ProsAndCons              []string `yaml:"prosAndCons"`
	MoreInformation          []string `yaml:"moreInformation"`
	Patterns                 []string `yaml:"patterns"`
	AntiPatterns             []string `yaml:"antiPatterns"`
	Constraints              []string `yaml:"constraints"`
	AgentGuidance            []string `yaml:"agentGuidance"`
	ImplementationReferences []string `yaml:"implementationReferences"`
}

// additional returns the configured names of the additional sections by
// section identifier, in canonical order.
func (s *Sections) additional() []struct {
	id    madr.SectionID
	names []string
} {
	return []struct {
		id    madr.SectionID
		names []string
	}{
		{madr.SectionContext, s.Context},
		{madr.SectionDecisionDrivers, s.DecisionDrivers},
		{madr.SectionConsideredOptions, s.ConsideredOptions},
		{madr.SectionProsAndCons, s.ProsAndCons},
		{madr.SectionMoreInformation, s.MoreInformation},
		{madr.SectionPatterns, s.Patterns},
		{madr.SectionAntiPatterns, s.AntiPatterns},
		{madr.SectionConstraints, s.Constraints},
		{madr.SectionAgentGuidance, s.AgentGuidance},
		{madr.SectionImplementationReferences, s.ImplementationReferences},
	}
}

// Settings is the resolved configuration.
type Settings struct {
	// Source is the ADR source directory relative to the root (or absolute
	// inside it), or "-" for standard input (CLI only).
	Source           string
	Targets          []string
	AcceptedStatuses []string
	// InputFormats lists the enabled input formats in canonical order.
	InputFormats []madr.Format
	Include      []string
	Exclude      []string
	// ExcludeMissingStatus excludes ADRs without a status (missingStatus:
	// exclude) instead of including them.
	ExcludeMissingStatus     bool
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

	// DefaultView is the view used when neither --view nor a target binding
	// applies; "" means the legacy view.
	DefaultView string
	// Views holds the named views by identifier; nil when none are defined.
	Views map[string]instructions.View
	// TargetViews binds target identifiers to view identifiers.
	TargetViews map[string]string
}

// Defaults returns the built-in settings.
func Defaults() Settings {
	formats := []madr.Format{madr.FormatMADR}
	include, exclude := DefaultPatterns(formats)
	return Settings{
		Source:           DefaultSource,
		Targets:          []string{instructions.DefaultTargetID},
		AcceptedStatuses: append([]string(nil), madr.DefaultAcceptedStatuses...),
		InputFormats:     formats,
		Include:          include,
		Exclude:          exclude,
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
	if f.InputFormats != nil {
		if _, err := ParseInputFormats(f.InputFormats); err != nil {
			return fmt.Errorf("inputFormats: %w", err)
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
	if f.MissingStatus != nil {
		if _, err := ParseMissingStatus(*f.MissingStatus); err != nil {
			return fmt.Errorf("missingStatus: %w", err)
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
		for _, list := range s.additional() {
			if list.names != nil && len(list.names) == 0 {
				return fmt.Errorf("sections.%s: must not be empty", list.id)
			}
		}
		if m := s.DecisionOutcomeSubsections; m != nil {
			if _, err := madr.ParseSubsectionMode(*m); err != nil {
				return fmt.Errorf("sections.decisionOutcomeSubsections: %w", err)
			}
		}
		if err := f.sectionOptions().Validate(); err != nil {
			return fmt.Errorf("sections: %w", err)
		}
	}
	return f.validateViews()
}

// validateViews checks views, defaultView and targetViews. Errors name the
// first offending entry in sorted key order, so messages are deterministic.
func (f File) validateViews() error {
	views, err := f.views()
	if err != nil {
		return err
	}
	if f.DefaultView != nil {
		if _, err := instructions.LookupView(*f.DefaultView, views); err != nil {
			return fmt.Errorf("defaultView: %w", err)
		}
	}
	for _, target := range sortedKeys(f.TargetViews) {
		if _, err := instructions.LookupTarget(target, f.customTargets()); err != nil {
			return fmt.Errorf("targetViews: %w", err)
		}
		if target != strings.ToLower(strings.TrimSpace(target)) {
			return fmt.Errorf("targetViews: target id %q must be written in lower case without surrounding whitespace", target)
		}
		if _, err := instructions.LookupView(f.TargetViews[target], views); err != nil {
			return fmt.Errorf("targetViews.%s: %w", target, err)
		}
	}
	return nil
}

// views converts and validates the view definitions.
func (f File) views() (map[string]instructions.View, error) {
	if f.Views == nil {
		return nil, nil
	}
	views := map[string]instructions.View{}
	for _, id := range sortedKeys(f.Views) {
		def := f.Views[id]
		if id == instructions.LegacyViewID {
			return nil, fmt.Errorf("views: %q is a reserved built-in view and cannot be redefined", id)
		}
		if err := instructions.ValidateViewID(id); err != nil {
			return nil, fmt.Errorf("views: %w", err)
		}
		if def.IncludeSections == nil {
			return nil, fmt.Errorf("views.%s.includeSections: required (use [] to select only the mandatory sections)", id)
		}
		v := instructions.View{ID: id, Description: def.Description, Include: []madr.SectionID{}}
		seen := map[madr.SectionID]bool{}
		for _, name := range *def.IncludeSections {
			sid, err := madr.ParseSectionID(name)
			if err != nil {
				return nil, fmt.Errorf("views.%s.includeSections: %w", id, err)
			}
			if seen[sid] {
				return nil, fmt.Errorf("views.%s.includeSections: section %q is listed more than once", id, name)
			}
			seen[sid] = true
			v.Include = append(v.Include, sid)
		}
		views[id] = v
	}
	return views, nil
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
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
	o := madr.Options{
		DecisionOutcome: f.Sections.DecisionOutcome,
		Consequences:    f.Sections.Consequences,
		Confirmation:    f.Sections.Confirmation,
		ChosenOption:    f.Sections.ChosenOption,
	}
	if f.Sections.ConsequenceParts != nil {
		o.ConsequenceParts = f.Sections.ConsequenceParts
	}
	if m := f.Sections.DecisionOutcomeSubsections; m != nil {
		o.Subsections, _ = madr.ParseSubsectionMode(*m) // validated by Parse
	}
	for _, list := range f.Sections.additional() {
		if list.names != nil {
			if o.Additional == nil {
				o.Additional = map[madr.SectionID][]string{}
			}
			o.Additional[list.id] = list.names
		}
	}
	return o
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
	if f.InputFormats != nil {
		s.InputFormats, _ = ParseInputFormats(f.InputFormats) // validated by Parse
	}
	s.Include, s.Exclude = f.patterns(s.InputFormats)
	if f.MissingStatus != nil {
		s.ExcludeMissingStatus, _ = ParseMissingStatus(*f.MissingStatus) // validated by Parse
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
	if f.DefaultView != nil {
		s.DefaultView = *f.DefaultView
	}
	s.Views, _ = f.views() // validated by Parse
	if f.TargetViews != nil {
		s.TargetViews = f.TargetViews
	}
	return s
}

// patterns returns the configured include and exclude patterns, or the
// defaults for formats where they are not configured.
func (f File) patterns(formats []madr.Format) (include, exclude []string) {
	include, exclude = DefaultPatterns(formats)
	if f.Include != nil {
		include = f.Include
	}
	if f.Exclude != nil {
		exclude = f.Exclude
	}
	return include, exclude
}

// OverrideInputFormats replaces the enabled input formats of settings that
// were resolved from f. Default include and exclude patterns follow the new
// formats; configured patterns are kept.
func (f File) OverrideInputFormats(s *Settings, formats []madr.Format) {
	s.InputFormats = formats
	s.Include, s.Exclude = f.patterns(formats)
}

// ParseInputFormats validates a list of input formats and returns it in
// canonical order.
func ParseInputFormats(names []string) ([]madr.Format, error) {
	if len(names) == 0 {
		return nil, fmt.Errorf("must not be empty")
	}
	var given []madr.Format
	for _, name := range names {
		format, err := madr.ParseFormat(name)
		if err != nil {
			return nil, err
		}
		if slices.Contains(given, format) {
			return nil, fmt.Errorf("format %q is listed more than once", name)
		}
		given = append(given, format)
	}
	var formats []madr.Format
	for _, format := range madr.Formats {
		if slices.Contains(given, format) {
			formats = append(formats, format)
		}
	}
	return formats, nil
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

// ParseMissingStatus parses the handling of ADRs without a status:
// "include" (false) or "exclude" (true).
func ParseMissingStatus(s string) (exclude bool, err error) {
	switch s {
	case "include":
		return false, nil
	case "exclude":
		return true, nil
	}
	return false, fmt.Errorf("must be include or exclude, not %q", s)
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
