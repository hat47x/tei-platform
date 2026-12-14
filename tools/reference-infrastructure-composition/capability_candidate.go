package main

import (
	"encoding/json"
	"flag"
	"io"
	"sort"

	"tei/internal/plugin"
	"tei/internal/workspace"
)

// capabilityCandidateSchema is the identity of the projection output. It is a
// candidate, not an accepted Contract: nothing here is a production schema.
const capabilityCandidateSchema = "tei.infrastructure.capability-candidate/v0"

// capabilityNotEstablished is the ceiling every candidate carries. It names
// what the projection cannot establish rather than hiding it in prose. The
// artifact-digest ceiling is added per candidate only when the declaration does
// not fix an artifact.
var capabilityNotEstablished = []string{
	"contract-meaning-fingerprint-not-established",
	"projection-source-stale-detection-not-established",
	"conformance-evidence-not-issued",
	"production-dispatch-plan-not-built",
	"invocation-context-slot-not-defined",
	"owner-adoption-not-decided",
}

// capabilityIdentity is one selected plugin's resolved identity.
type capabilityIdentity struct {
	ID      string `json:"id"`
	Version string `json:"version"`
}

// capabilityProvider is the declared realization of one candidate. An empty
// ArtifactDigest means the declaration does not fix the artifact, which is the
// honest state of this group.
type capabilityProvider struct {
	PluginID       string   `json:"pluginId"`
	Version        string   `json:"version"`
	Command        string   `json:"command,omitempty"`
	Args           []string `json:"args,omitempty"`
	Sandbox        string   `json:"sandbox,omitempty"`
	ArtifactDigest string   `json:"artifactDigest,omitempty"`
}

// capabilitySelection records where the provider was selected. The selection is
// TEI's Environment resolution; this projection does not select again.
type capabilitySelection struct {
	Environment string `json:"environment"`
	Rule        string `json:"rule"`
}

// capabilityCandidate is one tool-scope Contract/Provider candidate.
type capabilityCandidate struct {
	ContractID          string `json:"contractId"`
	ContractVersion     string `json:"contractVersion"`
	ContractFingerprint string `json:"contractFingerprint"`
	// FingerprintScope names what the fingerprint covers. It is a surface
	// description of the projected fields, not a full Contract meaning
	// fingerprint (request/result semantics, failure and effect are not proven).
	FingerprintScope string   `json:"fingerprintScope"`
	Operations       []string `json:"operations"`
	RequestSchema    string   `json:"requestSchema"`
	ResultSchema     string   `json:"resultSchema"`
	// Effect is "read-only" for analysis/import units and "local-write" for
	// generators. It is a tool-scope classification, not a Runtime Effect.
	Effect         string              `json:"effect"`
	Provider       capabilityProvider  `json:"provider"`
	Selection      capabilitySelection `json:"selection"`
	NotEstablished []string            `json:"notEstablished"`
}

// capabilityCandidateSet is the whole projection of one Environment.
type capabilityCandidateSet struct {
	Schema          string                `json:"schema"`
	AuthorityScope  string                `json:"authorityScope"`
	Environment     string                `json:"environment"`
	SelectedPlugins []capabilityIdentity  `json:"selectedPlugins"`
	Candidates      []capabilityCandidate `json:"candidates"`
	// ProjectionSource pins what this projection was derived from: the
	// workspace's plugin declaration fingerprints and the selected
	// environment's declaration fingerprint. A consumer that saved an earlier
	// candidate set can compare declaration pins; no consumer-side stale
	// rejection or execution qualification is established here.
	ProjectionSource projectionSourcePin `json:"projectionSource"`
	AuthorityLimits  []string            `json:"authorityLimits"`
	NotEstablished   []string            `json:"notEstablished"`
}

// projectionSourcePin is the one-way projection's source fingerprint. It is
// computed from the loaded workspace declarations (plugin definitions and the
// selected environment), not from the local path, so the same declarations
// produce the same pin.
type projectionSourcePin struct {
	PluginFingerprints     []pluginFingerprint `json:"pluginFingerprints"`
	EnvironmentFingerprint string              `json:"environmentFingerprint"`
}

// pluginFingerprint is one selected plugin's declaration fingerprint.
type pluginFingerprint struct {
	ID          string `json:"id"`
	Version     string `json:"version"`
	Fingerprint string `json:"fingerprint"`
}

// GroupUnit describes one of the group's unit families and the contract surface
// the candidate is derived from.
type GroupUnit struct {
	ContractID    string
	Group         string
	Operations    []string
	RequestSchema string
	ResultSchema  string
	Effect        string
}

// groupUnits lists the three unit families the plugin group declares.
func groupUnits() []GroupUnit {
	return []GroupUnit{
		{
			ContractID:    "tei.tool.infrastructure-composition/target-profiles",
			Group:         groupTargets,
			Operations:    []string{"plan"},
			RequestSchema: SheetSchema,
			ResultSchema:  PlanSchema,
			Effect:        "read-only",
		},
		{
			ContractID:    "tei.tool.infrastructure-composition/artifact-generation",
			Group:         groupGenerators,
			Operations:    []string{"generate"},
			RequestSchema: PlanSchema,
			ResultSchema:  RecordSchema,
			Effect:        "local-write",
		},
		{
			ContractID:    "tei.tool.infrastructure-composition/asset-import",
			Group:         groupImporters,
			Operations:    []string{"import", "reconcile"},
			RequestSchema: "not-declared",
			ResultSchema:  ObservationSchema,
			Effect:        "read-only",
		},
	}
}

// ProjectCapabilityCandidates derives one generic Contract/Provider candidate
// per unit family from the Environment's selected plugins and their declared
// runtimes. It is a one-way projection: the Environment selection and plugin
// declarations stay authoritative, and the output is not written back anywhere.
func ProjectCapabilityCandidates(root, environmentID string) (capabilityCandidateSet, error) {
	loaded, err := workspace.Load(root)
	if err != nil {
		return capabilityCandidateSet{}, refuse("CAPABILITY_WORKSPACE_UNREADABLE", "load workspace %s: %v", root, err)
	}
	found := -1
	for i := range loaded.World.Environments {
		if string(loaded.World.Environments[i].ID) == environmentID {
			found = i
			break
		}
	}
	if found < 0 {
		return capabilityCandidateSet{}, refuse("CAPABILITY_ENVIRONMENT_UNKNOWN", "workspace has no environment %q", environmentID)
	}
	selected := loaded.World.Environments[found]
	resolved, err := (plugin.Catalog{Plugins: loaded.World.Plugins, Bundles: loaded.World.Bundles}).ResolveEnvironment(selected)
	if err != nil {
		return capabilityCandidateSet{}, refuse("CAPABILITY_RESOLVE_FAILED", "resolve environment %s: %v", environmentID, err)
	}
	set := capabilityCandidateSet{
		Schema:          capabilityCandidateSchema,
		AuthorityScope:  "tool",
		Environment:     environmentID,
		AuthorityLimits: AuthorityLimits,
		NotEstablished:  capabilityNotEstablished,
	}
	for _, identity := range resolved.Plugins {
		set.SelectedPlugins = append(set.SelectedPlugins, capabilityIdentity{ID: string(identity.ID), Version: identity.Version})
	}
	sort.SliceStable(set.SelectedPlugins, func(i, j int) bool { return set.SelectedPlugins[i].ID < set.SelectedPlugins[j].ID })
	// Pin the projection source: each selected plugin's declaration and the
	// selected environment's declaration. A consumer that saved an earlier
	// candidate set can compare these declaration fingerprints. The tool
	// does not persist candidates or enforce stale rejection.
	for _, definition := range loaded.World.Plugins {
		selected := false
		for _, identity := range resolved.Plugins {
			if string(identity.ID) == string(definition.ID) && identity.Version == definition.Version {
				selected = true
				break
			}
		}
		if !selected {
			continue
		}
		fingerprint, fpErr := digestJSON(definition)
		if fpErr != nil {
			return capabilityCandidateSet{}, refuse("CAPABILITY_PROJECTION_SOURCE_FAILED", "fingerprint plugin %s declaration: %v", definition.ID, fpErr)
		}
		set.ProjectionSource.PluginFingerprints = append(set.ProjectionSource.PluginFingerprints, pluginFingerprint{
			ID:          string(definition.ID),
			Version:     definition.Version,
			Fingerprint: fingerprint,
		})
	}
	sort.SliceStable(set.ProjectionSource.PluginFingerprints, func(i, j int) bool {
		return set.ProjectionSource.PluginFingerprints[i].ID < set.ProjectionSource.PluginFingerprints[j].ID
	})
	environmentFingerprint, envErr := digestJSON(selected)
	if envErr != nil {
		return capabilityCandidateSet{}, refuse("CAPABILITY_PROJECTION_SOURCE_FAILED", "fingerprint environment %s declaration: %v", environmentID, envErr)
	}
	set.ProjectionSource.EnvironmentFingerprint = environmentFingerprint
	sort.SliceStable(set.SelectedPlugins, func(i, j int) bool { return set.SelectedPlugins[i].ID < set.SelectedPlugins[j].ID })

	group := DescribeGroup()
	surfaces := map[string]any{
		groupTargets: struct {
			Targets []TargetProfile `json:"targets"`
		}{group.Targets},
		groupGenerators: struct {
			Generators []GeneratorDescription `json:"generators"`
		}{group.Generators},
		groupImporters: struct {
			Importers []ImporterDescription `json:"importers"`
		}{group.Importers},
	}
	for _, unit := range groupUnits() {
		pluginID, ok := groupPlugin(unit.Group)
		if !ok {
			return capabilityCandidateSet{}, refuse("CAPABILITY_GROUP_UNKNOWN", "unit group %q has no plugin", unit.Group)
		}
		var identity *plugin.Identity
		for i := range resolved.Plugins {
			if string(resolved.Plugins[i].ID) == pluginID {
				identity = &resolved.Plugins[i]
				break
			}
		}
		if identity == nil {
			return capabilityCandidateSet{}, refuse("CAPABILITY_PLUGIN_NOT_SELECTED",
				"environment %s does not select plugin %s for %s", environmentID, pluginID, unit.Group)
		}
		var definition *plugin.Definition
		for i := range loaded.World.Plugins {
			if string(loaded.World.Plugins[i].ID) == pluginID && loaded.World.Plugins[i].Version == identity.Version {
				definition = &loaded.World.Plugins[i]
				break
			}
		}
		if definition == nil {
			return capabilityCandidateSet{}, refuse("CAPABILITY_DEFINITION_UNREADABLE",
				"resolved plugin %s@%s has no definition", pluginID, identity.Version)
		}
		fingerprint, err := digestJSON(surfaces[unit.Group])
		if err != nil {
			return capabilityCandidateSet{}, refuse("CAPABILITY_FINGERPRINT_FAILED", "compute the %s surface fingerprint: %v", unit.Group, err)
		}
		candidate := capabilityCandidate{
			ContractID:          unit.ContractID,
			ContractVersion:     "1",
			ContractFingerprint: fingerprint,
			FingerprintScope:    "surface-description-only",
			Operations:          append([]string{}, unit.Operations...),
			RequestSchema:       unit.RequestSchema,
			ResultSchema:        unit.ResultSchema,
			Effect:              unit.Effect,
			Provider: capabilityProvider{
				PluginID:       pluginID,
				Version:        identity.Version,
				Sandbox:        string(definition.Runtime.Sandbox),
				ArtifactDigest: definition.Artifact.Digest,
			},
			Selection: capabilitySelection{
				Environment: environmentID,
				Rule:        "environment-plugin-selection",
			},
			NotEstablished: append([]string{}, capabilityNotEstablished...),
		}
		if definition.Runtime.Kind == plugin.RuntimeProcess {
			candidate.Provider.Command = definition.Runtime.Command
			candidate.Provider.Args = append([]string{}, definition.Runtime.Args...)
		}
		if definition.Artifact.Digest == "" {
			candidate.NotEstablished = append(candidate.NotEstablished, "provider-artifact-digest-not-fixed")
		}
		switch unit.Group {
		case groupGenerators:
			candidate.NotEstablished = append(candidate.NotEstablished, "request-shape-omits-target-and-generator")
		case groupImporters:
			candidate.NotEstablished = append(candidate.NotEstablished, "import-request-shape-not-declared")
		}
		set.Candidates = append(set.Candidates, candidate)
	}
	sort.SliceStable(set.Candidates, func(i, j int) bool { return set.Candidates[i].ContractID < set.Candidates[j].ContractID })
	return set, nil
}

// runCapabilityCandidate is the CLI entry for the one-way projection.
func runCapabilityCandidate(args []string) envelope {
	fs := flag.NewFlagSet("capability-candidate", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	workspaceRoot := fs.String("workspace", "", "TEI workspace whose environment selects the group")
	environmentID := fs.String("environment", "", "environment whose selection is projected")
	outPath := fs.String("out", "", "write the candidate set here instead of stdout")
	if err := fs.Parse(args); err != nil {
		return failEnvelope("capability-candidate", refuse("INVALID_ARGUMENT", "%v", err))
	}
	if *workspaceRoot == "" || *environmentID == "" {
		return failEnvelope("capability-candidate", refuse("INVALID_ARGUMENT", "capability-candidate needs -workspace and -environment"))
	}
	set, err := ProjectCapabilityCandidates(*workspaceRoot, *environmentID)
	if err != nil {
		return failEnvelope("capability-candidate", err)
	}
	result := capabilityCandidateResult{Set: set, OutPath: *outPath}
	if *outPath != "" {
		raw, encodeErr := canonicalJSON(set)
		if encodeErr != nil {
			return failEnvelope("capability-candidate", refuse("CAPABILITY_ENCODE_FAILED", "%v", encodeErr))
		}
		if err := writeText(*outPath, string(raw)); err != nil {
			return failEnvelope("capability-candidate", err)
		}
	}
	return envelope{SchemaVersion: cliSchemaVersion, OK: true, Command: "capability-candidate", Result: result}
}

// capabilityCandidateResult wraps the projection for the CLI envelope.
type capabilityCandidateResult struct {
	OutPath string                 `json:"outPath,omitempty"`
	Set     capabilityCandidateSet `json:"candidateSet"`
}

var _ = json.Marshal
