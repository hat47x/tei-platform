package plugin

import (
	"sort"
)

// OptionalDependencySchemaVersion identifies the read-only projection produced by
// ProjectOptionalDependencies.
const OptionalDependencySchemaVersion = "tei.plugin-optional-dependency/v0"

// OptionalDependency is one dependency declared as optional, together with what
// the package would gain if it were satisfied.
//
// An optional dependency is a need the package can run without. Declaring one is
// a promise about the *package*, not about the environment: the environment may
// or may not provide it, and both states must be visible to a caller deciding
// whether to adopt the package.
type OptionalDependency struct {
	// Plugin is the id the optional dependency names, when it names one.
	Plugin string `json:"plugin,omitempty"`
	// Capability is the "kind id" the optional dependency names, when it asks by
	// capability.
	Capability string `json:"capability,omitempty"`
	// Satisfied reports whether the catalog holds something that fills this
	// optional dependency. An unsatisfied optional dependency is NOT an error.
	Satisfied bool `json:"satisfied"`
	// Chosen is the plugin that fills the optional dependency, when one does.
	Chosen string `json:"chosen,omitempty"`
	// ChosenVersion is the version of the plugin that fills it.
	ChosenVersion string `json:"chosenVersion,omitempty"`
	// Gain names the capabilities the package gains when the optional dependency
	// is satisfied. An unsatisfied optional dependency gains nothing.
	Gain []string `json:"gain"`
}

// OptionalDependencyReport is the read-only answer to "which optional
// dependencies does this package declare, and which are satisfied here".
//
// It exists because an optional dependency's value depends on the environment:
// the same package gains different capabilities in different environments. A
// caller that adopts the package without seeing this report cannot tell what it
// is giving up by leaving an optional dependency unfilled.
type OptionalDependencyReport struct {
	SchemaVersion string `json:"schemaVersion"`
	// Plugin and Version are the package the report was computed for.
	Plugin  string `json:"plugin,omitempty"`
	Version string `json:"version,omitempty"`
	// Optional lists every optional dependency, satisfied or not. An empty list
	// means the package declares none.
	Optional []OptionalDependency `json:"optional"`
	// SatisfiedCount and UnsatisfiedCount split the list.
	SatisfiedCount   int `json:"satisfiedCount"`
	UnsatisfiedCount int `json:"unsatisfiedCount"`
	// NotEstablished is the fixed ceiling of this projection.
	NotEstablished []string `json:"notEstablished"`
}

// optionalNotEstablished is reported with every result.
var optionalNotEstablished = []string{
	"optional-dependency-declaration-syntax",
	"environment-selection",
	"provider-binding-coverage",
	"build-execution",
	"publication-or-origin",
	"publisher-signature",
	"contract-conformance",
	"consumer-adoption",
	"runtime-authority",
	"install-or-enable",
}

// ProjectOptionalDependencies reports which optional dependencies a package
// declares and whether this catalog satisfies them.
//
// An optional dependency is detected from a capability requirement whose
// Optional flag is set. The flag does not change how the resolver behaves: a
// satisfied optional dependency is still resolved the same way, and an
// unsatisfied one still reports no error. This projection only makes the two
// states visible.
func ProjectOptionalDependencies(definition Definition, catalog Catalog) OptionalDependencyReport {
	out := OptionalDependencyReport{
		SchemaVersion:  OptionalDependencySchemaVersion,
		Plugin:         string(definition.ID),
		Version:        definition.Version,
		Optional:       []OptionalDependency{},
		NotEstablished: append([]string(nil), optionalNotEstablished...),
	}

	for _, requirement := range definition.RequiresCapabilities {
		if !requirement.Optional {
			continue
		}
		entry := OptionalDependency{
			Capability: requirement.Key(),
			Gain:       []string{},
		}
		// Find what fills it in this catalog. The same lookup the resolver uses,
		// so the answer cannot disagree with the resolver's.
		candidates := catalog.capabilityCandidates(requirement)
		if len(candidates) > 0 {
			sort.SliceStable(candidates, func(i, j int) bool {
				if candidates[i].ID != candidates[j].ID {
					return candidates[i].ID < candidates[j].ID
				}
				return CompareVersion(candidates[i].Version, candidates[j].Version) > 0
			})
			entry.Satisfied = true
			entry.Chosen = string(candidates[0].ID)
			entry.ChosenVersion = candidates[0].Version
			entry.Gain = capabilityKeys(candidates[0].Provides)
			out.SatisfiedCount++
		} else {
			out.UnsatisfiedCount++
		}
		out.Optional = append(out.Optional, entry)
	}

	sort.SliceStable(out.Optional, func(i, j int) bool {
		if out.Optional[i].Capability != out.Optional[j].Capability {
			return out.Optional[i].Capability < out.Optional[j].Capability
		}
		return out.Optional[i].Plugin < out.Optional[j].Plugin
	})
	return out
}
