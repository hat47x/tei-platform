package main

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func projectExampleCandidates(t *testing.T) capabilityCandidateSet {
	t.Helper()
	set, err := ProjectCapabilityCandidates(exampleWorkspace(), "development")
	if err != nil {
		t.Fatalf("project capability candidates: %v", err)
	}
	return set
}

// The projection derives one candidate per unit family from the Environment's
// selection and the declared process runtimes. It is a one-way projection: the
// contract fingerprints are deterministic functions of the group surface.
func TestCapabilityCandidateProjectsTheGroup(t *testing.T) {
	set := projectExampleCandidates(t)
	if set.Schema != capabilityCandidateSchema || set.AuthorityScope != "tool" || set.Environment != "development" {
		t.Fatalf("candidate set identity: %#v", set)
	}
	if len(set.SelectedPlugins) != 3 {
		t.Fatalf("selected plugins = %#v, want 3", set.SelectedPlugins)
	}
	if len(set.Candidates) != 3 {
		t.Fatalf("candidates = %d, want 3", len(set.Candidates))
	}
	wantContracts := map[string]struct {
		effect string
		req    string
		res    string
		ops    []string
	}{
		"tei.tool.infrastructure-composition/target-profiles":     {"read-only", SheetSchema, PlanSchema, []string{"plan"}},
		"tei.tool.infrastructure-composition/artifact-generation": {"local-write", PlanSchema, RecordSchema, []string{"generate"}},
		"tei.tool.infrastructure-composition/asset-import":        {"read-only", "not-declared", ObservationSchema, []string{"import", "reconcile"}},
	}
	for _, candidate := range set.Candidates {
		want, ok := wantContracts[candidate.ContractID]
		if !ok {
			t.Fatalf("unexpected contract %q", candidate.ContractID)
		}
		if candidate.ContractVersion != "1" || candidate.ContractFingerprint == "" || candidate.FingerprintScope != "surface-description-only" {
			t.Fatalf("%s identity: %#v", candidate.ContractID, candidate)
		}
		if !reflect.DeepEqual(candidate.Operations, want.ops) {
			t.Fatalf("%s operations = %v, want %v", candidate.ContractID, candidate.Operations, want.ops)
		}
		if candidate.Effect != want.effect || candidate.RequestSchema != want.req || candidate.ResultSchema != want.res {
			t.Fatalf("%s surface: %#v", candidate.ContractID, candidate)
		}
		if candidate.Provider.PluginID == "" || candidate.Provider.Command != "go" || candidate.Provider.Sandbox != "required" {
			t.Fatalf("%s provider: %#v", candidate.ContractID, candidate.Provider)
		}
		if candidate.Provider.ArtifactDigest != "" {
			t.Fatalf("%s fixes an artifact digest the declaration does not carry: %q", candidate.ContractID, candidate.Provider.ArtifactDigest)
		}
		if candidate.Selection.Environment != "development" || candidate.Selection.Rule != "environment-plugin-selection" {
			t.Fatalf("%s selection: %#v", candidate.ContractID, candidate.Selection)
		}
		var hasArtifactCeiling, hasConformanceCeiling bool
		for _, item := range candidate.NotEstablished {
			if item == "provider-artifact-digest-not-fixed" {
				hasArtifactCeiling = true
			}
			if item == "conformance-evidence-not-issued" {
				hasConformanceCeiling = true
			}
		}
		if !hasArtifactCeiling || !hasConformanceCeiling {
			t.Fatalf("%s ceilings = %v", candidate.ContractID, candidate.NotEstablished)
		}
	}
}

// The projection is deterministic and does not embed the absolute path of the
// workspace it read: the selection identity is the environment, not a local dir.
func TestCapabilityCandidateIsDeterministicAndPathFree(t *testing.T) {
	first := projectExampleCandidates(t)
	second := projectExampleCandidates(t)
	firstRaw, err := canonicalJSON(first)
	if err != nil {
		t.Fatal(err)
	}
	secondRaw, err := canonicalJSON(second)
	if err != nil {
		t.Fatal(err)
	}
	if string(firstRaw) != string(secondRaw) {
		t.Fatal("two projections of the same environment differ")
	}
	if strings.Contains(string(firstRaw), exampleWorkspace()) {
		t.Fatalf("the projection embeds the absolute workspace path:\n%s", firstRaw)
	}
	// Contract fingerprints are stable across runs.
	for i := range first.Candidates {
		if first.Candidates[i].ContractFingerprint != second.Candidates[i].ContractFingerprint {
			t.Fatalf("contract fingerprint changed: %s", first.Candidates[i].ContractID)
		}
	}
}

func TestCapabilityCandidateRefusals(t *testing.T) {
	if _, err := ProjectCapabilityCandidates(exampleWorkspace(), "minimal"); err == nil {
		t.Fatal("an environment that selects no plugin produced candidates")
	} else if refusal, ok := err.(*Refusal); !ok || refusal.Code != "CAPABILITY_PLUGIN_NOT_SELECTED" {
		t.Fatalf("refusal = %#v", err)
	}
	if _, err := ProjectCapabilityCandidates(exampleWorkspace(), "production"); err == nil {
		t.Fatal("an unknown environment was projected")
	} else if refusal, ok := err.(*Refusal); !ok || refusal.Code != "CAPABILITY_ENVIRONMENT_UNKNOWN" {
		t.Fatalf("refusal = %#v", err)
	}
}

// The CLI carries the projection in the standard envelope and writes the same
// bytes with -out.
func TestRunCapabilityCandidateCarriesTheSet(t *testing.T) {
	dir := t.TempDir()
	outPath := dir + "/candidates.json"
	envelope := runCapabilityCandidate([]string{
		"-workspace", exampleWorkspace(), "-environment", "development", "-out", outPath,
	})
	if !envelope.OK {
		t.Fatalf("capability-candidate was refused: %#v", envelope.Error)
	}
	result, ok := envelope.Result.(capabilityCandidateResult)
	if !ok {
		t.Fatalf("result is %T", envelope.Result)
	}
	if len(result.Set.Candidates) != 3 || result.Set.AuthorityScope != "tool" {
		t.Fatalf("result set: %#v", result.Set)
	}
	raw, _, err := readSource(outPath)
	if err != nil {
		t.Fatalf("read the written candidate set: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("the written candidate set is not JSON: %v", err)
	}
	if decoded["schema"] != capabilityCandidateSchema {
		t.Fatalf("written schema = %v", decoded["schema"])
	}
}
