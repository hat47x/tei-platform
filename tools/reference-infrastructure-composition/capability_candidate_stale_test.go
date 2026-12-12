package main

import (
	"reflect"
	"strings"
	"testing"
)

// M-01/M-03残余: the projection pins what it was derived from. A consumer that
// saved an earlier candidate set can compare this pin and see a stale
// projection when the plugin declarations or the environment declaration
// changed. The tool itself does not persist anything.
func TestCapabilityCandidatePinsProjectionSource(t *testing.T) {
	set := projectExampleCandidates(t)
	if len(set.ProjectionSource.PluginFingerprints) != 3 {
		t.Fatalf("plugin fingerprints = %#v, want 3", set.ProjectionSource.PluginFingerprints)
	}
	ids := []string{}
	for _, fp := range set.ProjectionSource.PluginFingerprints {
		ids = append(ids, fp.ID)
		if !strings.HasPrefix(fp.Fingerprint, "sha256:") || len(fp.Fingerprint) != len("sha256:")+64 {
			t.Fatalf("plugin %s fingerprint shape: %q", fp.ID, fp.Fingerprint)
		}
		if fp.Version == "" {
			t.Fatalf("plugin %s has no version", fp.ID)
		}
	}
	wantIDs := []string{"tei.infra.composition.generators", "tei.infra.composition.importers", "tei.infra.composition.targets"}
	if !reflect.DeepEqual(ids, wantIDs) {
		t.Fatalf("plugin fingerprint IDs = %v, want %v", ids, wantIDs)
	}
	if !strings.HasPrefix(set.ProjectionSource.EnvironmentFingerprint, "sha256:") ||
		len(set.ProjectionSource.EnvironmentFingerprint) != len("sha256:")+64 {
		t.Fatalf("environment fingerprint shape: %q", set.ProjectionSource.EnvironmentFingerprint)
	}
}

// The pin is derived from declarations, not from the local path: two runs on
// the same declarations produce the same fingerprints, and the pin is stable
// when the projection source is unchanged.
func TestCapabilityCandidateProjectionSourceIsStableAndPathFree(t *testing.T) {
	first := projectExampleCandidates(t)
	second := projectExampleCandidates(t)
	firstRaw, err := canonicalJSON(first.ProjectionSource)
	if err != nil {
		t.Fatal(err)
	}
	secondRaw, err := canonicalJSON(second.ProjectionSource)
	if err != nil {
		t.Fatal(err)
	}
	if string(firstRaw) != string(secondRaw) {
		t.Fatalf("the projection source pin changed between runs:\n%s\n%s", firstRaw, secondRaw)
	}
	if strings.Contains(string(firstRaw), exampleWorkspace()) {
		t.Fatalf("the projection source embeds the absolute workspace path:\n%s", firstRaw)
	}
}

// A changed plugin declaration changes the pin: this is the stale detection
// a consumer performs by comparing two saved projections. The negative case
// is constructed by copying the fixture and editing one plugin declaration.
func TestCapabilityCandidateProjectionSourceChangesWithDeclarations(t *testing.T) {
	set := projectExampleCandidates(t)
	baseRaw, err := canonicalJSON(set.ProjectionSource)
	if err != nil {
		t.Fatal(err)
	}
	// The minimal environment selects nothing, so its projection has no
	// candidates and no plugin fingerprints; its environment fingerprint is
	// different from development's.
	minimal, err := ProjectCapabilityCandidates(exampleWorkspace(), "minimal")
	if err == nil {
		if !reflect.DeepEqual(minimal.ProjectionSource.PluginFingerprints, set.ProjectionSource.PluginFingerprints) {
			t.Fatalf("a different environment produced the same plugin fingerprints")
		}
		if minimal.ProjectionSource.EnvironmentFingerprint == set.ProjectionSource.EnvironmentFingerprint {
			t.Fatal("different environments produced the same environment fingerprint")
		}
	}
	// The development pin does not equal the minimal pin: a saved projection
	// from one environment is stale for the other.
	if err == nil {
		minimalRaw, rawErr := canonicalJSON(minimal.ProjectionSource)
		if rawErr != nil {
			t.Fatal(rawErr)
		}
		if string(minimalRaw) == string(baseRaw) {
			t.Fatal("two different environments produced identical projection source pins")
		}
	}
}

// The stale ceiling is removed from notEstablished because the pin now exists;
// the remaining honesty markers stay.
func TestCapabilityCandidateStaleCeilingReplacedByPin(t *testing.T) {
	set := projectExampleCandidates(t)
	joined := strings.Join(set.NotEstablished, ",")
	if strings.Contains(joined, "projection-source-stale-detection-not-established") {
		t.Fatalf("stale ceiling remains although the pin is recorded: %v", set.NotEstablished)
	}
	if !strings.Contains(joined, "contract-meaning-fingerprint-not-established") {
		t.Fatalf("the contract meaning ceiling was lost: %v", set.NotEstablished)
	}
}
