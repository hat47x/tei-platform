package main

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"tei/internal/workspace"
)

// M-01/M-03残余: the projection pins its declaration inputs. This permits
// comparison of saved pins, not consumer-side stale rejection or authority.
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
	// Prove the changed source actually reached Workspace.Load; an unchanged
	// projection alone would also pass if an unselected file were ignored.
	assertLoadedArg := func(id, want string) {
		t.Helper()
		loaded, err := workspace.Load(root)
		if err != nil {
			t.Fatal(err)
		}
		count := 0
		for _, definition := range loaded.World.Plugins {
			if string(definition.ID) != id {
				continue
			}
			count++
			if !slices.Contains(definition.Runtime.Args, want) {
				t.Fatalf("loaded plugin %s args = %v, want %q", id, definition.Runtime.Args, want)
			}
		}
		if count != 1 {
			t.Fatalf("loaded plugin %s count = %d, want 1", id, count)
		}
	}
	base := project()
	assertLoadedArg("tei.infra.composition.targets", "serve")
	original := projectExampleCandidates(t)
	if !reflect.DeepEqual(base.ProjectionSource, original.ProjectionSource) {
		t.Fatal("relocating the workspace changed its projection source pin")
	}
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
	assertLoadedArg("tei.infra.composition.targets", "serve-alt")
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
	assertLoadedArg("tei.infra.composition.unselected", "serve")
	if got := project(); !reflect.DeepEqual(got.ProjectionSource, changed.ProjectionSource) {
		t.Fatal("adding an unselected plugin changed selected declaration pins")
	}
	otherModified := strings.Replace(other, "\"serve\"", "\"serve-other\"", 1)
	if otherModified == other {
		t.Fatal("unselected declaration was not changed")
	}
	if err := os.WriteFile(filepath.Join(unselected, "plugin.tei"), []byte(otherModified), 0644); err != nil {
		t.Fatal(err)
	}
	assertLoadedArg("tei.infra.composition.unselected", "serve-other")
	if got := project(); !reflect.DeepEqual(got.ProjectionSource, changed.ProjectionSource) {
		t.Fatal("editing an unselected plugin changed selected declaration pins")
	}
}

func TestCapabilityCandidateRetainsStaleRejectionCeiling(t *testing.T) {
	set := projectExampleCandidates(t)
	for _, marker := range []string{"projection-source-stale-detection-not-established", "contract-meaning-fingerprint-not-established"} {
		if !slices.Contains(set.NotEstablished, marker) {
			t.Fatalf("missing set ceiling %s", marker)
		}
		for _, candidate := range set.Candidates {
			if !slices.Contains(candidate.NotEstablished, marker) {
				t.Fatalf("missing candidate ceiling %s", marker)
			}
		}
	}
}
