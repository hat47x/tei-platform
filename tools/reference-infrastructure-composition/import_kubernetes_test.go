package main

import (
	"reflect"
	"testing"
)

// The expected assets and unresolved codes below are written by hand from the
// fixture: five mapped kinds, two unmapped kinds, one List that is not
// expanded, and the unconditional not-compared entry.
func TestImportKubernetesManifestsMapsKinds(t *testing.T) {
	raw := exampleFile(t, "existing", "kubernetes", "manifests.yaml")
	observation, err := importKubernetesManifests(raw)
	if err != nil {
		t.Fatalf("import Kubernetes manifests: %v", err)
	}
	if observation.Schema != ObservationSchema || observation.Format != "kubernetes-manifests" {
		t.Fatalf("observation identity: %#v", observation)
	}
	if observation.Source.Path != "" || observation.Source.SHA256 != "" {
		t.Fatalf("the importer set a Source: %#v", observation.Source)
	}
	want := map[string]string{
		"Deployment.legacy-web":             "compute",
		"StatefulSet.legacy-db":             "compute",
		"Service.legacy-web":                "network",
		"PersistentVolumeClaim.legacy-data": "object",
		"Secret.legacy-db-credential":       "secret",
		"ConfigMap.legacy-config":           "",
		"Widget.legacy-unknown":             "",
	}
	if len(observation.Assets) != len(want) {
		t.Fatalf("state was read as %d assets, want %d: %#v", len(observation.Assets), len(want), observation.Assets)
	}
	for _, asset := range observation.Assets {
		if got, ok := want[asset.ID]; !ok || got != asset.Category {
			t.Fatalf("asset %#v, want %v", asset, want)
		}
	}
	codes := map[string]int{}
	for _, unresolved := range observation.Unresolved {
		codes[unresolved.Code]++
	}
	for code, count := range map[string]int{
		"IMPORT_KIND_NOT_MAPPED":                  2,
		"IMPORT_LIST_KIND_NOT_READ":               1,
		"IMPORT_MANIFEST_ATTRIBUTES_NOT_COMPARED": 1,
	} {
		if codes[code] != count {
			t.Fatalf("unresolved code %s appears %d times, want %d: %#v", code, codes[code], count, observation.Unresolved)
		}
	}
}

func TestImportKubernetesManifestsRefusalsAndDeterminism(t *testing.T) {
	cases := []struct {
		name string
		raw  []byte
		code string
	}{
		{"invalid yaml", []byte("kind: Deployment\nmetadata: [\n"), "IMPORT_MANIFESTS_UNREADABLE"},
		{"empty file", []byte(""), "IMPORT_MANIFESTS_UNREADABLE"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := importKubernetesManifests(c.raw)
			refusal, ok := err.(*Refusal)
			if !ok || refusal.Code != c.code {
				t.Fatalf("refusal = %#v, want %s", err, c.code)
			}
		})
	}
	raw := exampleFile(t, "existing", "kubernetes", "manifests.yaml")
	first, err := importKubernetesManifests(raw)
	if err != nil {
		t.Fatal(err)
	}
	second, err := importKubernetesManifests(raw)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(first, second) {
		t.Fatal("two imports of the same manifests differ")
	}
}

// Missing identity is named, not guessed, and the document is skipped.
func TestImportKubernetesManifestsKeepsIdentitylessDocuments(t *testing.T) {
	raw := []byte("kind: Deployment\n---\nmetadata:\n  name: nameless\n")
	observation, err := importKubernetesManifests(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(observation.Assets) != 0 {
		t.Fatalf("identityless documents became assets: %#v", observation.Assets)
	}
	var count int
	for _, unresolved := range observation.Unresolved {
		if unresolved.Code == "IMPORT_MANIFEST_IDENTITY_MISSING" {
			count++
		}
	}
	if count != 2 {
		t.Fatalf("identity-missing count = %d, want 2: %#v", count, observation.Unresolved)
	}
}

// A Kubernetes observation participates in the same category-only reconcile as
// the other formats.
func TestReconcileAgainstKubernetesManifests(t *testing.T) {
	plan := composeFixture(t, "order-entry.sheet.json")
	report := reconcileFixture(t, plan, "kubernetes-manifests", "existing/kubernetes/manifests.yaml", "aws")
	byPlacement := map[string]ReconcileRow{}
	for _, row := range report.Rows {
		byPlacement[row.Placement] = row
	}
	if row := byPlacement["order_entry.web"]; row.State != ReconcileCandidate || len(row.Candidates) != 2 || row.Candidates[0] != "Deployment.legacy-web" || row.Candidates[1] != "StatefulSet.legacy-db" {
		t.Fatalf("web row: %#v", row)
	}
	if row := byPlacement["order_entry.attachments"]; row.State != ReconcileCandidate || len(row.Candidates) != 1 || row.Candidates[0] != "PersistentVolumeClaim.legacy-data" {
		t.Fatalf("attachments row: %#v", row)
	}
	// network and secret categories exist in the observation but no placement
	// asks for them, so they are listed rather than matched.
	for _, want := range []string{"Service.legacy-web", "Secret.legacy-db-credential", "ConfigMap.legacy-config", "Widget.legacy-unknown"} {
		found := false
		for _, id := range report.UnmappedAssets {
			if id == want {
				found = true
			}
		}
		if !found {
			t.Fatalf("unmapped assets %v do not list %s", report.UnmappedAssets, want)
		}
	}
}
