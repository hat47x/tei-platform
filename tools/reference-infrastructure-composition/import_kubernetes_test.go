package main

import (
	"reflect"
	"testing"
)

// The expected assets and unresolved codes below are written by hand from the
// fixture: marked kinds, two unmapped kinds, and one List whose two items are
// expanded. The unconditional not-compared entry is the only file-level code.
func TestImportKubernetesManifestsMapsKindsAndExpandsLists(t *testing.T) {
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
		"Deployment.legacy-worker":          "compute",
		"StatefulSet.legacy-db":             "compute",
		"Service.legacy-web":                "network",
		"Service.legacy-api":                "network",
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

// Identity problems are named and the document is skipped; a repeated identity
// is not merged into the first one.
func TestImportKubernetesManifestsKeepsIdentityProblems(t *testing.T) {
	raw := []byte("kind: Deployment\n---\nmetadata:\n  name: nameless\n---\nkind: Service\nmetadata:\n  name: api\n---\nkind: Service\nmetadata:\n  name: api\n")
	observation, err := importKubernetesManifests(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(observation.Assets) != 1 {
		t.Fatalf("assets = %#v, want the single Service.api", observation.Assets)
	}
	codes := map[string]int{}
	for _, unresolved := range observation.Unresolved {
		codes[unresolved.Code]++
	}
	if codes["IMPORT_MANIFEST_IDENTITY_MISSING"] != 2 {
		t.Fatalf("identity-missing count = %d, want 2: %#v", codes["IMPORT_MANIFEST_IDENTITY_MISSING"], observation.Unresolved)
	}
	if codes["IMPORT_MANIFEST_DUPLICATE_ID"] != 1 {
		t.Fatalf("duplicate count = %d, want 1: %#v", codes["IMPORT_MANIFEST_DUPLICATE_ID"], observation.Unresolved)
	}
}

// A List without items and a nesting deeper than the limit stay visible.
func TestImportKubernetesManifestsListBounds(t *testing.T) {
	emptyList := []byte("kind: List\nmetadata:\n  name: empty\nitems: []\n")
	observation, err := importKubernetesManifests(emptyList)
	if err != nil {
		t.Fatal(err)
	}
	var hasEmpty bool
	for _, unresolved := range observation.Unresolved {
		if unresolved.Code == "IMPORT_LIST_WITHOUT_ITEMS" {
			hasEmpty = true
		}
	}
	if !hasEmpty {
		t.Fatalf("an empty List was not named: %#v", observation.Unresolved)
	}
	// Five nested Lists exceed the depth limit of four.
	nested := []byte("kind: List\nmetadata:\n  name: l1\nitems:\n  - kind: List\n    metadata:\n      name: l2\n    items:\n      - kind: List\n        metadata:\n          name: l3\n        items:\n          - kind: List\n            metadata:\n              name: l4\n            items:\n              - kind: List\n                metadata:\n                  name: l5\n                items:\n                  - kind: Service\n                    metadata:\n                      name: api\n")
	observation, err = importKubernetesManifests(nested)
	if err != nil {
		t.Fatal(err)
	}
	var hasDepth bool
	for _, unresolved := range observation.Unresolved {
		if unresolved.Code == "IMPORT_LIST_DEPTH_LIMIT" {
			hasDepth = true
		}
	}
	if !hasDepth {
		t.Fatalf("the depth limit was not reported: %#v", observation.Unresolved)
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
	if row := byPlacement["order_entry.web"]; row.State != ReconcileCandidate || len(row.Candidates) != 3 {
		t.Fatalf("web row: %#v, want the three compute candidates", row)
	}
	if row := byPlacement["order_entry.attachments"]; row.State != ReconcileCandidate || len(row.Candidates) != 1 || row.Candidates[0] != "PersistentVolumeClaim.legacy-data" {
		t.Fatalf("attachments row: %#v", row)
	}
	for _, want := range []string{"Service.legacy-web", "Service.legacy-api", "Secret.legacy-db-credential", "ConfigMap.legacy-config", "Widget.legacy-unknown"} {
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

// The same kind and name in different namespaces are not one identity; the
// collision is named instead of silently merged.
func TestImportKubernetesManifestsKeepsNamespaceCollision(t *testing.T) {
	raw := []byte("kind: Service\nmetadata:\n  name: api\n  namespace: a\n---\nkind: Service\nmetadata:\n  name: api\n  namespace: b\n")
	observation, err := importKubernetesManifests(raw)
	if err != nil {
		t.Fatalf("import Kubernetes manifests: %v", err)
	}
	if len(observation.Assets) != 1 {
		t.Fatalf("assets = %#v, want one Service.api", observation.Assets)
	}
	var found bool
	for _, unresolved := range observation.Unresolved {
		if unresolved.Code == "IMPORT_MANIFEST_NAMESPACE_COLLISION" {
			found = true
		}
	}
	if !found {
		t.Fatalf("namespace collision was not named: %#v", observation.Unresolved)
	}
}
