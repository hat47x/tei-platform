package main

import (
	"tei/internal/plugin"
	"tei/internal/workspace"
)

// The group's plugin identifiers. They are this slice's declaration, not a TEI
// authority: the example workspace declares exactly these three process
// plugins, and a test checks that the declarations and this table agree.
const (
	pluginTargets    = "tei.infra.composition.targets"
	pluginGenerators = "tei.infra.composition.generators"
	pluginImporters  = "tei.infra.composition.importers"
)

// The unit groups a caller can require from a selected environment.
const (
	groupTargets    = "targets"
	groupGenerators = "generators"
	groupImporters  = "importers"
)

// groupPlugin maps one unit group to the plugin that must be selected for it.
func groupPlugin(group string) (string, bool) {
	switch group {
	case groupTargets:
		return pluginTargets, true
	case groupGenerators:
		return pluginGenerators, true
	case groupImporters:
		return pluginImporters, true
	}
	return "", false
}

// Selection is the result of reading one TEI environment: which of the group's
// plugins the environment selects. It is a selection check, not an invocation
// authority: nothing here runs a plugin or grants a capability.
type Selection struct {
	Workspace   string
	Environment string
	Plugins     []string
}

// Selected reports whether the environment resolves the named plugin.
func (s Selection) Selected(pluginID string) bool {
	for _, id := range s.Plugins {
		if id == pluginID {
			return true
		}
	}
	return false
}

// RequireGroup refuses when the group's plugin for a unit group is not selected
// by the environment. A unit the environment did not select may not be used: the
// alternative is the implicit adoption of a plugin nobody adopted.
func (s Selection) RequireGroup(group string) error {
	pluginID, ok := groupPlugin(group)
	if !ok {
		return refuse("SELECTION_GROUP_UNKNOWN", "unit group %q is not one this slice declares", group)
	}
	if s.Selected(pluginID) {
		return nil
	}
	return refuse("SELECTION_GROUP_NOT_SELECTED",
		"environment %s does not select plugin %s, so the %s group may not be used",
		s.Environment, pluginID, group)
}

// LoadSelection reads one workspace and resolves its selected environment.
// The resolver is TEI's own plugin resolver; this slice does not select a plugin
// a second time. A resolution error keeps its own code and is not rewritten
// into a group refusal.
func LoadSelection(root, environmentID string) (Selection, error) {
	loaded, err := workspace.Load(root)
	if err != nil {
		return Selection{}, refuse("SELECTION_WORKSPACE_UNREADABLE", "load workspace %s: %v", root, err)
	}
	found := -1
	for i := range loaded.World.Environments {
		if string(loaded.World.Environments[i].ID) == environmentID {
			found = i
			break
		}
	}
	if found < 0 {
		return Selection{}, refuse("SELECTION_ENVIRONMENT_UNKNOWN", "workspace %s has no environment %q", root, environmentID)
	}
	selected := loaded.World.Environments[found]
	resolved, err := (plugin.Catalog{Plugins: loaded.World.Plugins, Bundles: loaded.World.Bundles}).ResolveEnvironment(selected)
	if err != nil {
		return Selection{}, refuse("SELECTION_RESOLVE_FAILED", "resolve environment %s: %v", environmentID, err)
	}
	selection := Selection{Workspace: root, Environment: environmentID}
	for _, identity := range resolved.Plugins {
		selection.Plugins = append(selection.Plugins, string(identity.ID))
	}
	return selection, nil
}

// selectionFor loads a selection when the caller named both a workspace and an
// environment, and refuses when only one of them was named. It returns nil for
// a standalone run with no selection, and requires the named groups when a
// selection exists.
func selectionFor(workspaceRoot, environmentID string, groups ...string) (*Selection, error) {
	if workspaceRoot == "" && environmentID == "" {
		return nil, nil
	}
	if workspaceRoot == "" || environmentID == "" {
		return nil, refuse("SELECTION_INCOMPLETE", "selecting the group needs both -workspace and -environment")
	}
	selection, err := LoadSelection(workspaceRoot, environmentID)
	if err != nil {
		return nil, err
	}
	for _, group := range groups {
		if err := selection.RequireGroup(group); err != nil {
			return nil, err
		}
	}
	return &selection, nil
}

// selectionString renders one selection for the response envelope.
func selectionString(selection *Selection) string {
	if selection == nil {
		return ""
	}
	return selection.Workspace + "#" + selection.Environment
}
