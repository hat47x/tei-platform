package plugin

import (
	"sort"
)

// DependencyCouplingSchemaVersion identifies the read-only projection produced by
// ProjectDependencyCoupling.
const DependencyCouplingSchemaVersion = "tei.plugin-dependency-coupling/v0"

// CouplingRow is one declared dependency together with what it actually brings.
//
// The row exists to make a specific kind of coupling observable rather than
// argued about: a dependency names a *plugin id*, and that plugin id brings a
// *set of capabilities*. An author who depends on the id is therefore coupled to
// the vendor that supplies every one of those capabilities, whether or not their
// package needs them all.
type CouplingRow struct {
	// Plugin and Version identify the resolved dependency.
	Plugin  string `json:"plugin"`
	Version string `json:"version"`
	// State is the closure state this dependency reached.
	State string `json:"state"`
	// Depth is 1 for a direct requirement of the package.
	Depth int `json:"depth"`
	// RequiredBy names the plugin that declared this requirement.
	RequiredBy string `json:"requiredBy,omitempty"`
	// Capabilities is what this dependency provides, as "kind id" keys. An author
	// reading this can see how much of the vendor's surface they become bound to
	// by naming this one id.
	Capabilities []string `json:"capabilities"`
	// ExternalRequirements is what this dependency needs from outside the
	// workspace. It is carried because a dependency also drags in its own
	// external needs, which the author must satisfy.
	ExternalRequirements []string `json:"externalRequirements"`
}

// DependencyCoupling is the read-only answer to "what am I actually coupled to
// when I name these plugin ids".
//
// It does not propose a change to the declaration language and it adds no
// resolution of its own. The declaration has two requirement forms today — an
// id form and a capability form — and this report makes the consequence of what
// the closure chose visible. A caller that wants to know whether a dependency
// could be expressed as a capability can read the capabilities column and
// decide; the projection never rewrites the declaration.
type DependencyCoupling struct {
	SchemaVersion string `json:"schemaVersion"`
	// Root is the package the coupling was computed for.
	Root    string `json:"root,omitempty"`
	Version string `json:"version,omitempty"`
	// Rows is one row per resolved dependency, ordered by depth then id.
	Rows []CouplingRow `json:"rows"`
	// UnresolvedRows is the dependencies that could not be resolved. They are
	// kept separate because a coupling claim about a dependency whose version is
	// unknown would be a guess.
	UnresolvedRows []CouplingRow `json:"unresolvedRows"`
	// CapabilityCount counts the distinct capability keys across all resolved
	// rows: the size of the vendor surface the package becomes bound to.
	CapabilityCount int `json:"capabilityCount"`
	// DirectCount and TransitiveCount split the rows by depth.
	DirectCount     int `json:"directCount"`
	TransitiveCount int `json:"transitiveCount"`
	// NotEstablished is the fixed ceiling of this projection.
	NotEstablished []string `json:"notEstablished"`
}

// couplingNotEstablished is reported with every result.
var couplingNotEstablished = []string{
	"alternative-provider-availability",
	"capability-requirement-declaration",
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

// ProjectDependencyCoupling reports which capabilities each declared dependency
// brings.
//
// The input is the same closure ResolveDependencyClosure produces, so the two
// projections cannot disagree about which version was chosen. This projection adds
// no resolution of its own.
//
// It is deliberately NOT a suggestion to change the declaration language. The
// declaration has two requirement forms today — an id form and a capability
// form — so making the consequence of what the closure chose visible is what
// lets a reader judge whether those forms are enough.
func ProjectDependencyCoupling(closure DependencyClosure, catalog Catalog) DependencyCoupling {
	out := DependencyCoupling{
		SchemaVersion:  DependencyCouplingSchemaVersion,
		Root:           closure.Root,
		Version:        closure.Version,
		Rows:           []CouplingRow{},
		UnresolvedRows: []CouplingRow{},
		NotEstablished: append([]string(nil), couplingNotEstablished...),
	}

	// Index the catalog by id@version so the version the closure chose is the
	// version this report describes. Looking the definition up by id alone would
	// describe a different version than the one the resolver picked.
	byIdentity := map[string]Definition{}
	for _, definition := range catalog.Plugins {
		byIdentity[string(definition.ID)+"@"+definition.Version] = definition
	}

	distinctCapabilities := map[string]bool{}
	for _, node := range closure.Nodes {
		row := CouplingRow{
			Plugin:               node.Plugin,
			Version:              node.Version,
			State:                node.State,
			Depth:                node.Depth,
			RequiredBy:           node.RequiredBy,
			Capabilities:         []string{},
			ExternalRequirements: []string{},
		}
		// Only a satisfied node names a version the catalog holds. Anything else
		// goes to UnresolvedRows: claiming what an unresolved dependency brings
		// would describe a definition that was never chosen.
		if node.State != ClosureSatisfied || node.Version == "" {
			out.UnresolvedRows = append(out.UnresolvedRows, row)
			continue
		}
		definition, ok := byIdentity[node.Plugin+"@"+node.Version]
		if !ok {
			out.UnresolvedRows = append(out.UnresolvedRows, row)
			continue
		}
		row.Capabilities = capabilityKeys(definition.Provides)
		if row.Capabilities == nil {
			row.Capabilities = []string{}
		}
		for _, capability := range row.Capabilities {
			distinctCapabilities[capability] = true
		}
		row.ExternalRequirements = externalRequirementKeys(definition.External)
		out.Rows = append(out.Rows, row)
	}

	sort.SliceStable(out.Rows, func(i, j int) bool {
		if out.Rows[i].Depth != out.Rows[j].Depth {
			return out.Rows[i].Depth < out.Rows[j].Depth
		}
		return out.Rows[i].Plugin < out.Rows[j].Plugin
	})
	sort.SliceStable(out.UnresolvedRows, func(i, j int) bool {
		return out.UnresolvedRows[i].Plugin < out.UnresolvedRows[j].Plugin
	})
	out.CapabilityCount = len(distinctCapabilities)
	for _, row := range out.Rows {
		if row.Depth == 1 {
			out.DirectCount++
		} else {
			out.TransitiveCount++
		}
	}
	return out
}

// externalRequirementKeys flattens a definition's external requirements into
// sorted "scope/kind/name" keys.
func externalRequirementKeys(external []ExternalRequirement) []string {
	if len(external) == 0 {
		return []string{}
	}
	seen := map[string]bool{}
	for _, requirement := range external {
		seen[requirement.Scope+"/"+requirement.Kind+"/"+requirement.Name] = true
	}
	out := make([]string, 0, len(seen))
	for key := range seen {
		out = append(out, key)
	}
	sort.Strings(out)
	return out
}
