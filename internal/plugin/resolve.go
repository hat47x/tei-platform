package plugin

import (
	"sort"

	"tei/internal/core"
	"tei/internal/environment"
)

type Catalog struct {
	Plugins []Definition
	Bundles []Bundle
}

func (c Catalog) resolvePlugin(req Requirement) (Definition, error) {
	var matches []Definition
	for _, p := range c.Plugins {
		if p.ID == req.Plugin && CompatibleMajor(p.Version, req.CompatibleMajor) {
			matches = append(matches, p)
		}
	}
	if len(matches) == 0 {
		return Definition{}, diagnose(DiagnosticNoCompatiblePlugin, req.Plugin, "no plugin %s compatible with major %d", req.Plugin, req.CompatibleMajor)
	}
	sort.Slice(matches, func(i, j int) bool { return CompareVersion(matches[i].Version, matches[j].Version) > 0 })
	if len(matches) > 1 && matches[0].Version == matches[1].Version {
		return Definition{}, diagnose(DiagnosticDuplicatePluginVersion, req.Plugin, "plugin %s version %s is declared more than once", req.Plugin, matches[0].Version)
	}
	if err := ValidateRequirements(matches[0].Requires); err != nil {
		return Definition{}, wrapDiagnose(DiagnosticInvalidRequirement, matches[0].ID, err, "plugin %s: %v", matches[0].ID, err)
	}
	return NormalizeDefinition(matches[0]), nil
}

func (c Catalog) resolveBundle(req environment.ExtensionRequirement) (Bundle, error) {
	var matches []Bundle
	for _, b := range c.Bundles {
		if b.ID == req.ID && CompatibleMajor(b.Version, req.CompatibleMajor) {
			matches = append(matches, b)
		}
	}
	if len(matches) == 0 {
		return Bundle{}, diagnose(DiagnosticNoCompatibleBundle, req.ID, "no bundle %s compatible with major %d", req.ID, req.CompatibleMajor)
	}
	sort.Slice(matches, func(i, j int) bool { return CompareVersion(matches[i].Version, matches[j].Version) > 0 })
	if len(matches) > 1 && matches[0].Version == matches[1].Version {
		return Bundle{}, diagnose(DiagnosticDuplicateBundleVersion, req.ID, "bundle %s version %s is declared more than once", req.ID, matches[0].Version)
	}
	if err := ValidateRequirements(matches[0].Plugins); err != nil {
		return Bundle{}, wrapDiagnose(DiagnosticInvalidRequirement, matches[0].ID, err, "bundle %s version %s: %v", matches[0].ID, matches[0].Version, err)
	}
	return matches[0], nil
}

// validateEnvironmentSelection rejects ambiguity within one local selector list.
// It must run before bundle expansion: multiple bundles may legitimately share
// the same Plugin, and a directly selected Plugin may also be bundle-provided.
func validateEnvironmentSelection(requirements []environment.ExtensionRequirement) error {
	normalized := make([]Requirement, len(requirements))
	for i, req := range requirements {
		normalized[i] = Requirement{Plugin: req.ID, CompatibleMajor: req.CompatibleMajor}
	}
	return ValidateRequirements(normalized)
}

// ResolveEnvironment resolves the plugins the environment names, directly or
// through a bundle, and their id requirements. The capability requirements of
// every plugin in that set must then be met from inside the set: choosing an
// implementation is the environment's decision, so none is added here.
func (c Catalog) ResolveEnvironment(env environment.Environment) (ResolvedSet, error) {
	if err := validateEnvironmentSelection(env.Plugins); err != nil {
		return ResolvedSet{}, wrapDiagnose(DiagnosticEnvironmentSelection, env.ID, err, "environment %s plugin selections: %v", env.ID, err)
	}
	if err := validateEnvironmentSelection(env.Bundles); err != nil {
		return ResolvedSet{}, wrapDiagnose(DiagnosticEnvironmentSelection, env.ID, err, "environment %s bundle selections: %v", env.ID, err)
	}

	var queue []Requirement
	for _, p := range env.Plugins {
		queue = append(queue, Requirement{Plugin: p.ID, CompatibleMajor: p.CompatibleMajor})
	}
	for _, b := range env.Bundles {
		bundle, err := c.resolveBundle(b)
		if err != nil {
			return ResolvedSet{}, err
		}
		queue = append(queue, bundle.Plugins...)
	}

	resolved := map[core.CanonicalID]Definition{}
	visiting := map[core.CanonicalID]bool{}
	var visit func(Requirement) error
	visit = func(req Requirement) error {
		if err := ValidateRequirementValues([]Requirement{req}); err != nil {
			return err
		}
		if existing, ok := resolved[req.Plugin]; ok {
			if !CompatibleMajor(existing.Version, req.CompatibleMajor) {
				return diagnose(DiagnosticIncompatibleTransitive, req.Plugin, "plugin %s already resolved to %s, incompatible with required major %d", req.Plugin, existing.Version, req.CompatibleMajor)
			}
			return nil
		}
		if visiting[req.Plugin] {
			return diagnose(DiagnosticDependencyCycle, req.Plugin, "plugin dependency cycle at %s", req.Plugin)
		}
		visiting[req.Plugin] = true
		p, err := c.resolvePlugin(req)
		if err != nil {
			return err
		}
		for _, child := range p.Requires {
			if err := visit(child); err != nil {
				return wrapDiagnose(DiagnosticInvalidRequirement, p.ID, err, "plugin %s requires: %v", p.ID, err)
			}
		}
		visiting[req.Plugin] = false
		resolved[p.ID] = p
		return nil
	}
	for _, req := range queue {
		if err := visit(req); err != nil {
			return ResolvedSet{}, err
		}
	}

	out := ResolvedSet{Environment: env.ID}
	var defs []Definition
	for _, p := range resolved {
		defs = append(defs, p)
	}
	sort.Slice(defs, func(i, j int) bool { return defs[i].ID < defs[j].ID })
	for _, p := range defs {
		ident := Identity{ID: p.ID, Version: p.Version}
		out.Plugins = append(out.Plugins, ident)
		for _, cap := range p.Provides {
			out.Capabilities = append(out.Capabilities, ResolvedCapability{Plugin: ident, Capability: cap})
		}
	}
	sort.Slice(out.Capabilities, func(i, j int) bool {
		a, b := out.Capabilities[i], out.Capabilities[j]
		if a.Capability.Kind != b.Capability.Kind {
			return a.Capability.Kind < b.Capability.Kind
		}
		if a.Capability.ID != b.Capability.ID {
			return a.Capability.ID < b.Capability.ID
		}
		return a.Plugin.ID < b.Plugin.ID
	})
	if err := c.checkCapabilityRequirements(out, defs); err != nil {
		return ResolvedSet{}, err
	}
	return out, nil
}

func (r ResolvedSet) Capability(kind CapabilityKind, id core.CanonicalID) (ResolvedCapability, bool) {
	var found *ResolvedCapability
	for i := range r.Capabilities {
		c := r.Capabilities[i]
		if c.Capability.Kind != kind || c.Capability.ID != id {
			continue
		}
		if found != nil {
			return ResolvedCapability{}, false
		}
		copy := c
		found = &copy
	}
	if found == nil {
		return ResolvedCapability{}, false
	}
	return *found, true
}
