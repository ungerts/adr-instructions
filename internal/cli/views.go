package cli

import (
	"github.com/spf13/cobra"

	"github.com/ungerts/adr-instructions/internal/config"
	"github.com/ungerts/adr-instructions/internal/instructions"
)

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
