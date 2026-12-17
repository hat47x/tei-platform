package plugin

import (
	"fmt"
	"sort"

	"tei/internal/core"
)

// CandidateSetSchemaVersion identifies the read-only projection produced by
// ResolveCandidates.
const CandidateSetSchemaVersion = "tei.plugin-candidate-set/v0"

// Candidate is one plugin that could satisfy a requirement, with the reason it
// was considered.
type Candidate struct {
	// Plugin and Version identify the candidate exactly.
	Plugin  string `json:"plugin"`
	Version string `json:"version"`
	// Fingerprint is the candidate's definition fingerprint, so a caller can
	// record what it chose without re-deriving it.
	Fingerprint string `json:"fingerprint,omitempty"`
	// Provides lists the capability keys this candidate declares, when the
	// requirement was by capability. It is empty for an id requirement.
	Provides []string `json:"provides,omitempty"`
}

// RequirementCandidates is the candidate set for one requirement.
//
// A requirement by plugin id has exactly one candidate once the version is
// chosen, so its set is a single entry or empty. A requirement by capability can
// have several, and *that* is the fact this type exists to make visible: the
// choice has not been made yet, and a caller can see how many ways it could go.
type RequirementCandidates struct {
	// Requirement is the plugin id and major that was looked up.
	Plugin string `json:"plugin"`
	Major  int    `json:"major"`
	// Capability is the "kind id" the requirement asked for, when it asked by
	// capability. It is empty for an id requirement.
	Capability string `json:"capability,omitempty"`
	// Candidates are the plugins that could satisfy the requirement, newest
	// version first.
	Candidates []Candidate `json:"candidates"`
	// Ambiguous reports that more than one candidate remains after the version
	// comparison, so a version cannot be chosen without a further rule.
	Ambiguous bool `json:"ambiguous"`
	// Missing reports that no candidate satisfies the requirement.
	Missing bool `json:"missing"`
}

// CandidateSet is the read-only answer to "which plugins could satisfy these
// requirements, and where is the choice still open".
//
// It is deliberately SEPARATE from ResolvedSet. ResolvedSet is the answer after
// the choice: it names the plugins that will be used. CandidateSet is the answer
// before it: it names the ways it could go. Adding a candidate field to
// ResolvedSet would make every existing caller have to decide what to do with an
// unresolved choice, which is the decision this type exists to keep out of the
// resolved path.
type CandidateSet struct {
	SchemaVersion string `json:"schemaVersion"`
	Environment   string `json:"environment"`
	// Requirements is one entry per looked-up requirement, in a stable order.
	Requirements []RequirementCandidates `json:"requirements"`
	// AmbiguousRequirements names the requirements that still have more than one
	// candidate.
	AmbiguousRequirements []string `json:"ambiguousRequirements"`
	// MissingRequirements names the requirements no candidate satisfies.
	MissingRequirements []string `json:"missingRequirements"`
	// NotEstablished is the fixed ceiling of this projection.
	NotEstablished []string `json:"notEstablished"`
}

// candidateNotEstablished is reported with every result.
var candidateNotEstablished = []string{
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

// ResolveCandidates reports, for each requirement of a plugin definition, which
// catalog plugins could satisfy it.
//
// The requirement set is the definition's own `requires` plus, when the caller
// names one, a requirement by capability. The catalog is not modified and no
// choice is made: a requirement with several candidates is reported as
// ambiguous, because choosing among them is a decision this projection does not
// make.
//
// It is the read-only half of what a capability dependency would need. The
// decision half — which candidate a resolver picks — stays with the resolver,
// so there is still one place that chooses. An unknown kind in the caller's
// capability requirement is an input error, not a missing dependency.
func ResolveCandidates(definition Definition, catalog Catalog, capabilityRequirement *CapabilityRequirement) (CandidateSet, error) {
	if capabilityRequirement != nil {
		if err := validateDiscoveryCapabilityKind(capabilityRequirement.Kind); err != nil {
			return CandidateSet{}, err
		}
	}
	out := CandidateSet{
		SchemaVersion:         CandidateSetSchemaVersion,
		Requirements:          []RequirementCandidates{},
		AmbiguousRequirements: []string{},
		MissingRequirements:   []string{},
		NotEstablished:        append([]string(nil), candidateNotEstablished...),
	}

	seen := map[string]bool{}
	add := func(entry RequirementCandidates) {
		key := entry.Plugin + "^" + fmt.Sprint(entry.Major)
		if entry.Capability != "" {
			key = entry.Capability
		}
		if seen[key] {
			return
		}
		seen[key] = true
		out.Requirements = append(out.Requirements, entry)
	}

	for _, requirement := range definition.Requires {
		add(candidatesForPluginRequirement(catalog, requirement))
	}
	if capabilityRequirement != nil {
		add(candidatesForCapabilityRequirement(catalog, *capabilityRequirement))
	}

	sort.SliceStable(out.Requirements, func(i, j int) bool {
		if out.Requirements[i].Capability != out.Requirements[j].Capability {
			return out.Requirements[i].Capability < out.Requirements[j].Capability
		}
		return out.Requirements[i].Plugin < out.Requirements[j].Plugin
	})
	for _, requirement := range out.Requirements {
		key := requirement.Plugin + "^" + fmt.Sprint(requirement.Major)
		if requirement.Capability != "" {
			key = requirement.Capability
		}
		switch {
		case requirement.Missing:
			out.MissingRequirements = append(out.MissingRequirements, key)
		case requirement.Ambiguous:
			out.AmbiguousRequirements = append(out.AmbiguousRequirements, key)
		}
	}
	return out, nil
}

// CapabilityRequirement is a requirement expressed by the capability a plugin
// provides rather than by a plugin id.
//
// The declaration language has two requirement forms today; `requires capability
// <kind> <id>` produces this type, and the lookup that decides which definitions
// can fill it is candidatesForCapabilityRequirement (ResolveCandidates chooses
// the answer a caller reads).
type CapabilityRequirement struct {
	// Kind and ID name the capability that must be provided.
	Kind CapabilityKind
	ID   core.CanonicalID
	// Optional marks a need the package can run without. An unsatisfied optional
	// dependency is not an error and does not stop the resolution; it only means
	// the package gains less in that environment. The flag changes what the
	// resolver does with the requirement, not how it reads the requirement.
	Optional bool
}

// Key returns the "kind id" form used to name a capability requirement.
func (r CapabilityRequirement) Key() string {
	return string(r.Kind) + " " + string(r.ID)
}

// candidatesForPluginRequirement collects the catalog plugins that match an id
// requirement, newest version first.
func candidatesForPluginRequirement(catalog Catalog, requirement Requirement) RequirementCandidates {
	out := RequirementCandidates{
		Plugin:     string(requirement.Plugin),
		Major:      requirement.CompatibleMajor,
		Candidates: []Candidate{},
	}
	var matches []Definition
	for _, definition := range catalog.Plugins {
		if definition.ID == requirement.Plugin && CompatibleMajor(definition.Version, requirement.CompatibleMajor) {
			matches = append(matches, definition)
		}
	}
	sort.SliceStable(matches, func(i, j int) bool {
		return CompareVersion(matches[i].Version, matches[j].Version) > 0
	})
	for _, definition := range matches {
		out.Candidates = append(out.Candidates, Candidate{
			Plugin:      string(definition.ID),
			Version:     definition.Version,
			Fingerprint: DefinitionFingerprint(definition),
		})
	}
	out.Missing = len(matches) == 0
	// Two candidates of the SAME version cannot be told apart, so the version
	// cannot be chosen. Two candidates of different versions can: the newest
	// wins, exactly as resolvePlugin does.
	out.Ambiguous = len(matches) > 1 && matches[0].Version == matches[1].Version
	return out
}

// candidatesForCapabilityRequirement collects the catalog plugins that declare
// the named capability.
//
// The version is NOT part of the match: which version to take is decided after
// the candidates are known, so a candidate set that filtered by version would
// already have made the choice.
func candidatesForCapabilityRequirement(catalog Catalog, requirement CapabilityRequirement) RequirementCandidates {
	out := RequirementCandidates{
		Plugin:     string(requirement.ID),
		Major:      0,
		Capability: requirement.Key(),
		Candidates: []Candidate{},
	}
	var matches []Definition
	for _, definition := range catalog.Plugins {
		for _, capability := range definition.Provides {
			if capability.Kind != requirement.Kind || capability.ID != requirement.ID {
				continue
			}
			matches = append(matches, definition)
			break
		}
	}
	sort.SliceStable(matches, func(i, j int) bool {
		if matches[i].ID != matches[j].ID {
			return matches[i].ID < matches[j].ID
		}
		return CompareVersion(matches[i].Version, matches[j].Version) > 0
	})
	for _, definition := range matches {
		out.Candidates = append(out.Candidates, Candidate{
			Plugin:      string(definition.ID),
			Version:     definition.Version,
			Fingerprint: DefinitionFingerprint(definition),
			Provides:    capabilityKeys(definition.Provides),
		})
	}
	out.Missing = len(matches) == 0
	// Several candidates remain. Unlike an id requirement, there is no newest
	// version rule here: two vendors may offer the same capability at different
	// versions, and "newest" would be an arbitrary preference between vendors.
	// The choice needs a rule that names WHICH candidate wins, and that rule is
	// not decided yet.
	out.Ambiguous = len(matches) > 1
	return out
}
