package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/ungerts/adr-instructions/internal/config"
	"github.com/ungerts/adr-instructions/internal/instructions"
)

func newViewsCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "views",
		Short: "Discover the available views",
		Long: `Views select which ADR sections are delivered. They are defined in the
configuration file; the "legacy" view is built in.`,
		// With a Run function Cobra applies Args, so that an unknown
		// subcommand is an error instead of printing the help text.
		Args: args(cobra.NoArgs),
		RunE: func(cmd *cobra.Command, _ []string) error { return cmd.Help() },
	}
	cmd.AddCommand(newViewsListCommand())
	return cmd
}

func newViewsListCommand() *cobra.Command {
	var o options
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List the available views with their descriptions and sections",
		Long: `List prints the built-in "legacy" view, followed by the configured views sorted
by identifier. Each view is shown with its description and its effective
section selection in projection order. Only the configuration is read, never
an ADR, and nothing is modified.

With --format json (or yaml, with the same data) the output is:
  {"defaultView", "views": [{"id", "description", "sections"}]}
where defaultView is the view used without --view and without a target
binding, and description is "" for a view that has none.

The caller chooses a view and passes its identifier to --view of extract,
generate, check or validate. Sections describe what a view selects, not what
the ADRs contain.`,
		Example: `  adr-instructions views list
  adr-instructions views list --format json`,
		Args: args(cobra.NoArgs),
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runViewsList(cmd, &o)
		},
	}
	o.addRootFlags(cmd)
	cmd.Flags().StringVar(&o.format, "format", "text", "output format: text, json or yaml")
	_ = cmd.RegisterFlagCompletionFunc("format", cobra.FixedCompletions([]string{"text", "json", "yaml"}, cobra.ShellCompDirectiveNoFileComp))
	return cmd
}

func runViewsList(cmd *cobra.Command, o *options) error {
	switch o.format {
	case "text", "json", "yaml":
	default:
		return usageError("--format must be text, json or yaml, not %q", o.format)
	}
	_, s, err := o.settings(cmd)
	if err != nil {
		return err
	}
	defaultView, err := o.commandView(cmd, s)
	if err != nil {
		return err
	}
	var views []instructions.View
	for _, id := range instructions.ViewIDs(s.Views) {
		v, err := instructions.LookupView(id, s.Views)
		if err != nil {
			return err
		}
		views = append(views, v)
	}
	if o.format == "text" {
		return writeOutput(cmd.OutOrStdout(), []byte(viewListText(defaultView, views)))
	}
	data, err := o.structuredOutput(instructions.ViewListJSONBytes(defaultView, views))
	if err != nil {
		return err
	}
	return writeOutput(cmd.OutOrStdout(), data)
}

// viewListText renders views for a terminal. A description is folded to one
// line and its control characters are escaped.
func viewListText(defaultView instructions.View, views []instructions.View) string {
	var b strings.Builder
	for _, v := range views {
		b.WriteString(v.Name())
		if v.Name() == defaultView.Name() {
			b.WriteString(" (default)")
		}
		b.WriteString("\n")
		if d := strings.Join(strings.Fields(v.Description), " "); d != "" {
			fmt.Fprintf(&b, "  description: %s\n", escapeControl(d))
		}
		var sections []string
		for _, id := range v.Selection() {
			sections = append(sections, string(id))
		}
		fmt.Fprintf(&b, "  sections: %s\n", strings.Join(sections, ", "))
	}
	return b.String()
}

func (o *options) addViewFlag(cmd *cobra.Command) {
	cmd.Flags().StringVar(&o.view, "view", "",
		`view that selects the ADR sections to deliver: "`+instructions.LegacyViewID+`" or a configured view (default: target binding, then defaultView, then `+instructions.LegacyViewID+`)`)
	_ = cmd.RegisterFlagCompletionFunc("view", func(cmd *cobra.Command, _ []string, _ string) ([]string, cobra.ShellCompDirective) {
		views := map[string]instructions.View{}
		if root, err := o.resolveRoot(); err == nil {
			if file, _, err := config.Load(root, o.config); err == nil {
				views = file.Resolve().Views
			}
		}
		var out []string
		for _, id := range instructions.ViewIDs(views) {
			v, _ := instructions.LookupView(id, views)
			if v.Description != "" {
				id += "\t" + v.Description
			}
			out = append(out, id)
		}
		return out, cobra.ShellCompDirectiveNoFileComp
	})
}

// commandView resolves the view of an invocation that does not write
// instruction files (extract, validate, generate --output -): --view, then
// defaultView, then legacy. Target bindings do not apply.
func (o *options) commandView(cmd *cobra.Command, s config.Settings) (instructions.View, error) {
	return o.targetView(cmd, s, "")
}

// targetView resolves the view of a target: --view, then the target binding
// (targetViews), then defaultView, then legacy. An empty targetID skips the
// binding.
func (o *options) targetView(cmd *cobra.Command, s config.Settings, targetID string) (instructions.View, error) {
	if cmd.Flags().Changed("view") {
		v, err := instructions.LookupView(o.view, s.Views)
		if err != nil {
			return v, usageError("--view: %v", err)
		}
		return v, nil
	}
	id := s.DefaultView
	if bound, ok := s.TargetViews[targetID]; ok && targetID != "" {
		id = bound
	}
	if id == "" {
		return instructions.LegacyView(), nil
	}
	return instructions.LookupView(id, s.Views) // validated with the configuration
}

// checkCompatibility rejects a named view with the Maven output format, which
// defines only the legacy projection. A selected view is never downgraded.
func checkCompatibility(s config.Settings, v instructions.View, targetID string) error {
	if s.Style != instructions.StyleMaven || v.IsLegacy() {
		return nil
	}
	where := ""
	if targetID != "" {
		where = " for target " + targetID
	}
	return usageError("view %q is selected%s, but Maven compatibility (--compat maven or compatibility: maven) supports only the %s view",
		v.ID, where, instructions.LegacyViewID)
}

// distinctViews returns the views in order of first occurrence, without
// duplicates.
func distinctViews(views ...instructions.View) []instructions.View {
	var out []instructions.View
	seen := map[string]bool{}
	for _, v := range views {
		if !seen[v.Name()] {
			seen[v.Name()] = true
			out = append(out, v)
		}
	}
	return out
}
