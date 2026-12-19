package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/spf13/cobra"

	"github.com/ungerts/adr-instructions/internal/config"
	"github.com/ungerts/adr-instructions/internal/instructions"
	"github.com/ungerts/adr-instructions/internal/madr"
)

// stdinName is the source identifier for standard input without --source-name.
const stdinName = "stdin"

// options holds the flag values of all commands. Each command registers only
// the flags that are meaningful for it.
type options struct {
	root, config       string
	source, sourceName string
	targets            []string
	output, format     string
	inputFormats       []string
	include, exclude   []string
	acceptedStatuses   []string
	includeNonAccepted bool
	missingStatus      string
	failOnWarnings     bool
	allowEmpty         bool
	initialize         bool
	writeMode          string
	overwrite          bool
	dryRun, showDiff   bool
	compat             string
	showMetadata       bool
	view               string
}

func (o *options) addRootFlags(cmd *cobra.Command) {
	f := cmd.Flags()
	f.StringVar(&o.root, "root", ".", "repository root; other paths are resolved against it")
	f.StringVar(&o.config, "config", "", "configuration file (default: <root>/"+config.DefaultFileName+" if present)")
}

func (o *options) addSourceFlags(cmd *cobra.Command, allowStdin bool) {
	f := cmd.Flags()
	usage := "ADR source directory, relative to the root (default " + config.DefaultSource + ")"
	if allowStdin {
		usage += `; "-" reads one ADR from standard input`
	}
	f.StringVar(&o.source, "source", "", usage)
	f.StringArrayVar(&o.include, "include", nil, "include glob relative to the source directory (repeatable; replaces configured includes)")
	f.StringArrayVar(&o.exclude, "exclude", nil, "exclude glob relative to the source directory (repeatable; replaces configured and default excludes; default: index, README and template files)")
	f.BoolVar(&o.allowEmpty, "allow-empty", false, "succeed when no ADR files are found")
}

func (o *options) addSourceNameFlag(cmd *cobra.Command) {
	cmd.Flags().StringVar(&o.sourceName, "source-name", "", `source identifier for standard input (metadata only; default "`+stdinName+`")`)
}

func (o *options) addStatusFlags(cmd *cobra.Command) {
	f := cmd.Flags()
	f.StringArrayVar(&o.acceptedStatuses, "accepted-status", nil, "status treated as accepted (repeatable; replaces configured statuses; default accepted)")
	f.BoolVar(&o.includeNonAccepted, "include-non-accepted", false, "include ADRs of every status and show their status")
	f.StringVar(&o.missingStatus, "missing-status", "", "include (default) or exclude ADRs without a status")
}

func (o *options) addFailOnWarningsFlag(cmd *cobra.Command) {
	cmd.Flags().BoolVar(&o.failOnWarnings, "fail-on-warnings", false, "treat warnings as failures")
}

func (o *options) addTargetFlags(cmd *cobra.Command) {
	cmd.Flags().StringArrayVar(&o.targets, "target", nil,
		"instruction target: "+strings.Join(instructions.TargetIDs(nil), ", ")+" or a configured custom target (repeatable; default "+instructions.DefaultTargetID+")")
}

func (o *options) addWriteModeFlag(cmd *cobra.Command) {
	cmd.Flags().StringVar(&o.writeMode, "write-mode", "", "managed-section (default) or replace-file")
}

func (o *options) addRenderFlags(cmd *cobra.Command) {
	f := cmd.Flags()
	f.StringVar(&o.compat, "compat", "", "output compatibility: default or maven (format of adr-instructions-maven-plugin)")
	f.BoolVar(&o.showMetadata, "show-metadata", false, "render the frontmatter date and decision makers in Markdown output")
}

func (o *options) addFormatFlag(cmd *cobra.Command) {
	cmd.Flags().StringVar(&o.format, "format", "markdown", "output format: markdown, json or yaml")
	_ = cmd.RegisterFlagCompletionFunc("format", cobra.FixedCompletions([]string{"markdown", "json", "yaml"}, cobra.ShellCompDirectiveNoFileComp))
}

// addInputFormatFlag registers --input-format, which selects how ADRs are
// parsed. It is unrelated to --format, the output format.
func (o *options) addInputFormatFlag(cmd *cobra.Command) {
	cmd.Flags().StringArrayVar(&o.inputFormats, "input-format", nil,
		"ADR input format: madr (Markdown) or yadr (YAML) (repeatable; replaces configured inputFormats; default madr for directories and stdin, by extension for a file argument)")
	_ = cmd.RegisterFlagCompletionFunc("input-format", cobra.FixedCompletions([]string{"madr\tMarkdown ADRs", "yadr\tYAML ADRs"}, cobra.ShellCompDirectiveNoFileComp))
}

// resolveRoot returns the absolute repository root.
func (o *options) resolveRoot() (string, error) {
	root, err := filepath.Abs(o.root)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(root)
	if err != nil {
		return "", fmt.Errorf("repository root: %w", err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("repository root %q is not a directory", o.root)
	}
	return root, nil
}

// settings resolves the effective settings: explicitly supplied flags
// override the configuration file, which overrides the defaults.
func (o *options) settings(cmd *cobra.Command) (root string, s config.Settings, err error) {
	// An empty value usually comes from an unset shell variable. It must not
	// silently select the default file.
	for _, f := range []struct{ name, value string }{{"config", o.config}, {"output", o.output}} {
		if cmd.Flags().Changed(f.name) && f.value == "" {
			return "", s, usageError("--%s must not be empty", f.name)
		}
	}
	root, err = o.resolveRoot()
	if err != nil {
		return "", s, err
	}
	file, _, err := config.Load(root, o.config)
	if err != nil {
		return "", s, err
	}
	s = file.Resolve()

	changed := cmd.Flags().Changed
	if changed("source") {
		if err := config.ValidateSource(o.source); err != nil {
			return "", s, usageError("--%v", err)
		}
		s.Source = o.source
	}
	if changed("target") {
		s.Targets = o.targets
	}
	if changed("input-format") {
		formats, err := config.ParseInputFormats(o.inputFormats)
		if err != nil {
			return "", s, usageError("--input-format: %v", err)
		}
		file.OverrideInputFormats(&s, formats)
	}
	if changed("accepted-status") {
		if err := config.ValidateStatuses(o.acceptedStatuses); err != nil {
			return "", s, usageError("--accepted-status: %v", err)
		}
		s.AcceptedStatuses = o.acceptedStatuses
	}
	if changed("include") {
		if err := config.ValidatePatterns(o.include); err != nil {
			return "", s, usageError("--include: %v", err)
		}
		s.Include = o.include
	}
	if changed("exclude") {
		if err := config.ValidatePatterns(o.exclude); err != nil {
			return "", s, usageError("--exclude: %v", err)
		}
		s.Exclude = o.exclude
	}
	if changed("missing-status") {
		exclude, err := config.ParseMissingStatus(o.missingStatus)
		if err != nil {
			return "", s, usageError("--missing-status: %v", err)
		}
		s.ExcludeMissingStatus = exclude
	}
	if changed("compat") {
		style, err := instructions.ParseStyle(o.compat)
		if err != nil {
			return "", s, usageError("--compat: %v", err)
		}
		s.Style = style
	}
	if changed("write-mode") {
		mode, err := instructions.ParseWriteMode(o.writeMode)
		if err != nil {
			return "", s, usageError("--write-mode: %v", err)
		}
		s.WriteMode = mode
	}
	for _, b := range []struct {
		flag string
		src  bool
		dst  *bool
	}{
		{"include-non-accepted", o.includeNonAccepted, &s.IncludeNonAccepted},
		{"fail-on-warnings", o.failOnWarnings, &s.FailOnWarnings},
		{"allow-empty", o.allowEmpty, &s.AllowEmpty},
		{"initialize-managed-section", o.initialize, &s.InitializeManagedSection},
		{"overwrite-existing-file", o.overwrite, &s.OverwriteExistingFile},
		{"show-metadata", o.showMetadata, &s.ShowMetadata},
	} {
		if changed(b.flag) {
			*b.dst = b.src
		}
	}
	return root, s, nil
}

// checkFormat validates --format.
func (o *options) checkFormat() error {
	switch o.format {
	case "markdown", "json", "yaml":
		return nil
	}
	return usageError("--format must be markdown, json or yaml, not %q", o.format)
}

// structuredOutput converts the JSON encoding of a projection to the selected
// structured output format (json or yaml).
func (o *options) structuredOutput(data []byte, err error) ([]byte, error) {
	if err != nil || o.format != "yaml" {
		return data, err
	}
	return instructions.JSONToYAML(data)
}

// stdinSourceName validates --source-name, which is allowed only when the
// input is standard input.
func (o *options) stdinSourceName(cmd *cobra.Command, readsStdin bool) (string, error) {
	if !cmd.Flags().Changed("source-name") {
		return stdinName, nil
	}
	if !readsStdin {
		return "", usageError(`--source-name is only valid when reading standard input ("-")`)
	}
	name := strings.TrimSpace(o.sourceName)
	if name == "" || name != o.sourceName {
		return "", usageError("--source-name must be non-empty and must not have surrounding whitespace")
	}
	if strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return "", usageError("--source-name must not contain control characters")
	}
	return name, nil
}

func policy(s config.Settings) madr.Policy {
	return madr.Policy{AcceptedStatuses: s.AcceptedStatuses, IncludeNonAccepted: s.IncludeNonAccepted, ExcludeMissing: s.ExcludeMissingStatus}
}

func renderOptions(s config.Settings) instructions.RenderOptions {
	return instructions.RenderOptions{ShowAllStatuses: s.IncludeNonAccepted, ShowMetadata: s.ShowMetadata, Style: s.Style}
}

func applyOptions(s config.Settings, t instructions.Target) instructions.ApplyOptions {
	return instructions.ApplyOptions{
		Mode:                     s.WriteMode,
		Style:                    s.Style,
		InitializeManagedSection: s.InitializeManagedSection,
		OverwriteExistingFile:    s.OverwriteExistingFile,
		NewFilePrefix:            t.NewFilePrefix,
	}
}
