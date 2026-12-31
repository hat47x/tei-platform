package plugin

import (
	"slices"
	"sort"
	"strings"
)

// checkCapabilityRequirements refuses a set in which a plugin's capability
// requirement is not met by exactly one plugin of the same set (#7155, #5879).
// An optional requirement may go unmet, but two providers are refused for both:
// nothing says which one the plugin would use.
func (c Catalog) checkCapabilityRequirements(set ResolvedSet, definitions []Definition) error {
	for _, definition := range definitions {
		for _, requirement := range definition.RequiresCapabilities {
			var providers []string
			for _, resolved := range set.Capabilities {
				if resolved.Capability.Kind == requirement.Kind && resolved.Capability.ID == requirement.ID {
					providers = append(providers, string(resolved.Plugin.ID))
				}
			}
			if len(providers) > 1 {
				return diagnose(DiagnosticDuplicateCapabilityProvider, definition.ID,
					"plugin %s requires capability %s: environment %s resolves more than one provider: %s",
					definition.ID, requirement.Key(), set.Environment, strings.Join(providers, ", "))
			}
			if len(providers) == 1 || requirement.Optional {
				continue
			}
			var candidates []string
			for _, candidate := range c.capabilityCandidates(requirement) {
				candidates = append(candidates, string(candidate.ID))
			}
			if len(candidates) == 0 {
				return diagnose(DiagnosticNoCompatiblePlugin, definition.ID,
					"plugin %s requires capability %s: no plugin provides capability %s",
					definition.ID, requirement.Key(), requirement.Key())
			}
			slices.Sort(candidates)
			return diagnose(DiagnosticNoCompatiblePlugin, definition.ID,
				"plugin %s requires capability %s: environment %s selects no provider; declared providers: %s",
				definition.ID, requirement.Key(), set.Environment, strings.Join(slices.Compact(candidates), ", "))
		}
	}
	return nil
}

// resolveCapabilityRequirement picks the newest catalog provider, for the
// package dependency closure only: that report has no environment, so nothing
// has chosen a provider. An environment is never resolved this way.
func (c Catalog) resolveCapabilityRequirement(requirement CapabilityRequirement) (Definition, error) {
	candidates := c.capabilityCandidates(requirement)
	if len(candidates) == 0 {
		return Definition{}, diagnose(
			DiagnosticNoCompatiblePlugin, requirement.ID,
			"no plugin provides capability %s", requirement.Key())
	}

	// The newest version. Version is the PRIMARY key: an id-first sort
	// would put an older version of an alphabetically earlier vendor ahead of a
	// newer version of a later vendor, and the "newest version wins" rule would
	// never fire.
	sort.SliceStable(candidates, func(i, j int) bool {
		return CompareVersion(candidates[i].Version, candidates[j].Version) > 0
	})
	newest := candidates[0]
	// Two candidates of the same newest version cannot be told apart.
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
