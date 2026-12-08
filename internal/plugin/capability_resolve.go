package plugin

import (
	"fmt"
	"sort"

	"tei/internal/core"
	"tei/internal/environment"
)

// Capability requirement resolution.
//
// The rule, in one place so there is only one place that chooses:
//
//  1. If the environment explicitly selects a plugin that provides the required
//     capability, that plugin is the answer. The environment names the
//     responsible implementation, so it outranks the requirement.
//  2. Otherwise the newest version among the candidates is the answer, the same
//     rule resolvePlugin uses for an id requirement.
//  3. If two candidates share the newest version, resolution stops. A silent
//     choice between two identical versions would be an arbitrary one.
//
// A requirement by capability names a NEED. The rule above decides which
// implementation fills it, and the answer is recorded as that plugin's id, so
// the lock pins an implementation exactly as it pins a directly named one.

// resolveCapabilityRequirement resolves one capability requirement against the
// catalog.
//
// environmentSelection is the environment's own plugin selection, which may
// name an implementation explicitly. It is consulted first so the environment's
// named choice wins over the requirement.
func (c Catalog) resolveCapabilityRequirement(
	requirement CapabilityRequirement,
	environmentSelection []environment.ExtensionRequirement,
) (Definition, error) {
	candidates := c.capabilityCandidates(requirement)
	if len(candidates) == 0 {
		return Definition{}, diagnose(
			DiagnosticNoCompatiblePlugin, requirement.ID,
			"no plugin provides capability %s", requirement.Key())
	}

	// Step 1: the environment's explicit selection.
	if chosen, ok := c.environmentChosenProvider(requirement, environmentSelection); ok {
		return chosen, nil
	}

	// Step 2: the newest version. Version is the PRIMARY key: an id-first sort
	// would put an older version of an alphabetically earlier vendor ahead of a
	// newer version of a later vendor, and the "newest version wins" rule would
	// never fire.
	sort.SliceStable(candidates, func(i, j int) bool {
		return CompareVersion(candidates[i].Version, candidates[j].Version) > 0
	})
	newest := candidates[0]
	// Step 3: two candidates of the same newest version cannot be told apart.
	if len(candidates) > 1 && candidates[1].Version == newest.Version {
		return Definition{}, diagnose(
			DiagnosticDuplicatePluginVersion, newest.ID,
			"plugin %s version %s is declared more than once", newest.ID, newest.Version)
	}
	if err := ValidateRequirements(newest.Requires); err != nil {
		return Definition{}, wrapDiagnose(DiagnosticInvalidRequirement, newest.ID, err, "plugin %s: %v", newest.ID, err)
	}
	return NormalizeDefinition(newest), nil
}

// capabilityCandidates collects the catalog plugins that declare the required
// capability. The version is not part of the match: which version to take is
// decided after the candidates are known.
func (c Catalog) capabilityCandidates(requirement CapabilityRequirement) []Definition {
	var out []Definition
	for _, definition := range c.Plugins {
		for _, capability := range definition.Provides {
			if capability.Kind != requirement.Kind || capability.ID != requirement.ID {
				continue
			}
			out = append(out, definition)
			break
		}
	}
	return out
}

// environmentChosenProvider returns the plugin the environment explicitly
// selected that also provides the required capability.
//
// The environment's selection is by plugin id. A plugin in that selection that
// provides the capability is the environment's named answer for the need.
func (c Catalog) environmentChosenProvider(
	requirement CapabilityRequirement,
	environmentSelection []environment.ExtensionRequirement,
) (Definition, bool) {
	selected := map[core.CanonicalID]bool{}
	for _, entry := range environmentSelection {
		selected[entry.ID] = true
	}
	for _, definition := range c.Plugins {
		if !selected[definition.ID] {
			continue
		}
		for _, capability := range definition.Provides {
			if capability.Kind == requirement.Kind && capability.ID == requirement.ID {
				return NormalizeDefinition(definition), true
			}
		}
	}
	return Definition{}, false
}

// ResolveEnvironmentWithCapabilities resolves an environment whose selections may
// include capability requirements.
//
// The capability requirements of the plugins it selects are resolved alongside
// the id requirements, using the same resolver and the same rules. The result is
// a resolved set exactly as before: the plugins are named by id, so the lock
// pins them the same way.
//
// A capability requirement that cannot be resolved stops the whole resolution,
// because a package that needs a capability nobody provides cannot run.
func (c Catalog) ResolveEnvironmentWithCapabilities(
	env environment.Environment,
	selectedDefinitions []Definition,
) (ResolvedSet, error) {
	resolved, err := c.ResolveEnvironment(env)
	if err != nil {
		return ResolvedSet{}, err
	}
	// The environment's explicit selection is what a capability requirement
	// yields to, so it is read from the environment itself.
	for _, definition := range selectedDefinitions {
		for _, requirement := range definition.RequiresCapabilities {
			chosen, err := c.resolveCapabilityRequirement(requirement, env.Plugins)
			if err != nil {
				// An OPTIONAL dependency that nobody fills is not an error: the
				// package runs without it, and the caller gains less. A REQUIRED
				// dependency that nobody fills still stops the whole resolution,
				// because a package whose need is unfilled cannot run.
				if requirement.Optional {
					continue
				}
				return ResolvedSet{}, wrapDiagnose(
					DiagnosticNoCompatiblePlugin, definition.ID, err,
					"plugin %s requires capability %s: %v", definition.ID, requirement.Key(), err)
			}
			// The chosen implementation joins the resolved set, unless the
			// environment already resolved it.
			if !resolvedContains(resolved, chosen.ID, chosen.Version) {
				resolved.Plugins = append(resolved.Plugins, Identity{ID: chosen.ID, Version: chosen.Version})
			}
		}
	}
	sort.SliceStable(resolved.Plugins, func(i, j int) bool {
		if resolved.Plugins[i].ID != resolved.Plugins[j].ID {
			return resolved.Plugins[i].ID < resolved.Plugins[j].ID
		}
		return CompareVersion(resolved.Plugins[i].Version, resolved.Plugins[j].Version) > 0
	})
	return resolved, nil
}

func resolvedContains(set ResolvedSet, id core.CanonicalID, version string) bool {
	for _, identity := range set.Plugins {
		if identity.ID == id && identity.Version == version {
			return true
		}
	}
	return false
}

var _ = fmt.Sprintf
