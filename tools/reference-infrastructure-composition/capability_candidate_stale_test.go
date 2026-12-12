package main

import (
	"os"
	"path/filepath"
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

// Change a selected declaration in a copied workspace, not the environment.
func TestCapabilityCandidateProjectionSourceChangesWithDeclarations(t *testing.T) {
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(exampleWorkspace())); err != nil {
		t.Fatal(err)
	}
	project := func() capabilityCandidateSet {
		t.Helper()
		set, err := ProjectCapabilityCandidates(root, "development")
		if err != nil {
			t.Fatal(err)
		}
		return set
	}
	base := project()
	path := filepath.Join(root, "plugins", "tei-infra-composition-targets", "1.0.0", "plugin.tei")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	modified := strings.Replace(string(raw), "\"serve\"", "\"serve-alt\"", 1)
	if modified == string(raw) {
		t.Fatal("fixture declaration was not changed")
	}
	if err := os.WriteFile(path, []byte(modified), 0644); err != nil {
		t.Fatal(err)
	}
	changed := project()
	if changed.ProjectionSource.EnvironmentFingerprint != base.ProjectionSource.EnvironmentFingerprint {
		t.Fatal("plugin-only change changed environment fingerprint")
	}
	before, after := base.ProjectionSource.PluginFingerprints, changed.ProjectionSource.PluginFingerprints
	if len(before) != 3 || len(after) != 3 {
		t.Fatalf("unexpected plugin fingerprint counts: %d / %d", len(before), len(after))
	}
	for i := range before {
		if before[i].ID != after[i].ID || before[i].Version != after[i].Version {
			t.Fatalf("selection changed: %#v / %#v", before[i], after[i])
		}
		wantChanged := before[i].ID == "tei.infra.composition.targets"
		if (before[i].Fingerprint != after[i].Fingerprint) != wantChanged {
			t.Fatalf("unexpected fingerprint change: %s", before[i].ID)
		}
	}
	unselected := filepath.Join(root, "plugins", "tei-infra-composition-unselected", "1.0.0")
	if err := os.MkdirAll(unselected, 0755); err != nil {
		t.Fatal(err)
	}
	other := strings.Replace(string(raw), "tei.infra.composition.targets", "tei.infra.composition.unselected", 1)
	if err := os.WriteFile(filepath.Join(unselected, "plugin.tei"), []byte(other), 0644); err != nil {
		t.Fatal(err)
	}
	if got := project(); !reflect.DeepEqual(got.ProjectionSource, changed.ProjectionSource) {
		t.Fatal("unselected plugin changed selected declaration pins")
	}
}

func TestCapabilityCandidateRetainsStaleRejectionCeiling(t *testing.T) {
	set := projectExampleCandidates(t)
	for _, marker := range []string{"projection-source-stale-detection-not-established", "contract-meaning-fingerprint-not-established"} {
		if !strings.Contains(strings.Join(set.NotEstablished, ","), marker) {
			t.Fatalf("missing set ceiling %s", marker)
		}
		for _, candidate := range set.Candidates {
			if !strings.Contains(strings.Join(candidate.NotEstablished, ","), marker) {
				t.Fatalf("missing candidate ceiling %s", marker)
			}
		}
	}
}
