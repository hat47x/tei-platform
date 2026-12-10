package main

import (
	"reflect"
	"strings"
	"testing"
)

// The expected assets are written by hand from the fixture: three services,
// one network, one secret, and one named volume that stays unmapped because a
// volume is not an object store by declaration.
func TestImportDockerComposeMapsDeclarations(t *testing.T) {
	raw := exampleFile(t, "existing", "compose", "docker-compose.yaml")
	observation, err := importDockerCompose(raw)
	if err != nil {
		t.Fatalf("import Docker Compose: %v", err)
	}
	if observation.Schema != ObservationSchema || observation.Format != "docker-compose" {
		t.Fatalf("observation identity: %#v", observation)
	}
	want := map[string]string{
		"network.legacy-backend":    "network",
		"secret.legacy-db-password": "secret",
		"service.legacy-api":        "compute",
		"service.legacy-db":         "compute",
		"service.legacy-web":        "compute",
		"volume.legacy-db-data":     "",
	}
	if len(observation.Assets) != len(want) {
		t.Fatalf("assets = %#v, want %d", observation.Assets, len(want))
	}
	for _, asset := range observation.Assets {
		if category, ok := want[asset.ID]; !ok || category != asset.Category {
			t.Fatalf("asset %#v, want %v", asset, want)
		}
	}
	codes := map[string]int{}
	for _, unresolved := range observation.Unresolved {
		codes[unresolved.Code]++
	}
	if codes["IMPORT_COMPOSE_VOLUME_ROLE_NOT_DERIVED"] != 1 {
		t.Fatalf("volume ceiling = %d, want 1: %#v", codes["IMPORT_COMPOSE_VOLUME_ROLE_NOT_DERIVED"], observation.Unresolved)
	}
	if codes["IMPORT_COMPOSE_CONFIGURATION_NOT_READ"] != 1 {
		t.Fatalf("configuration ceiling = %d, want 1: %#v", codes["IMPORT_COMPOSE_CONFIGURATION_NOT_READ"], observation.Unresolved)
	}
}

func TestImportDockerComposeRefusalsAndDeterminism(t *testing.T) {
	cases := []struct {
		name string
		raw  []byte
	}{
		{"invalid yaml", []byte("services: [\n")},
		{"no section", []byte("version: '3.9'\nx-extensions:\n  owner: legacy\n")},
		{"scalar root", []byte("just a string\n")},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if _, err := importDockerCompose(c.raw); err == nil {
				t.Fatal("an unreadable Compose file was accepted")
			} else if refusal, ok := err.(*Refusal); !ok || refusal.Code != "IMPORT_COMPOSE_UNREADABLE" {
				t.Fatalf("refusal = %#v", err)
			}
		})
	}
	raw := exampleFile(t, "existing", "compose", "docker-compose.yaml")
	first, err := importDockerCompose(raw)
	if err != nil {
		t.Fatal(err)
	}
	second, err := importDockerCompose(raw)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(first, second) {
		t.Fatal("two imports of the same Compose file differ")
	}
}

// A section whose value is not a mapping is named and skipped, while the
// readable sections still produce their declarations.
func TestImportDockerComposeKeepsUnreadableSection(t *testing.T) {
	raw := []byte("services: []\nnetworks:\n  legacy-backend:\n    driver: bridge\n")
	observation, err := importDockerCompose(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(observation.Assets) != 1 || observation.Assets[0].ID != "network.legacy-backend" {
		t.Fatalf("assets = %#v", observation.Assets)
	}
	var hasSection bool
	for _, unresolved := range observation.Unresolved {
		if unresolved.Code == "IMPORT_COMPOSE_SECTION_UNREADABLE" {
			hasSection = true
		}
	}
	if !hasSection {
		t.Fatalf("unreadable section was not named: %#v", observation.Unresolved)
	}
}

// The Compose observation participates in the same category-only reconcile as
// the other formats: compute candidates are the services, network/secret their
// sections.
func TestReconcileAgainstDockerCompose(t *testing.T) {
	plan := composeFixture(t, "order-entry.sheet.json")
	report := reconcileFixture(t, plan, "docker-compose", "existing/compose/docker-compose.yaml", "aws")
	byPlacement := map[string]ReconcileRow{}
	for _, row := range report.Rows {
		byPlacement[row.Placement] = row
	}
	if row := byPlacement["order_entry.web"]; row.State != ReconcileCandidate || len(row.Candidates) != 3 {
		t.Fatalf("web row: %#v, want the three compute candidates", row)
	}
	if row := byPlacement["order_entry.attachments"]; row.State != ReconcileAbsent {
		t.Fatalf("attachments row: %#v, want absent (no object category in the Compose file)", row)
	}
	for _, want := range []string{"network.legacy-backend", "secret.legacy-db-password", "volume.legacy-db-data"} {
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
	if strings.Contains(strings.Join(report.UnmappedAssets, ","), "service.legacy") {
		t.Fatalf("a mapped service appears as unmapped: %v", report.UnmappedAssets)
	}
}

// A non-scalar declaration key has no identity this importer can read; it is
// named rather than coerced into a string.
func TestImportDockerComposeKeepsNonScalarKeyUnresolved(t *testing.T) {
	raw := []byte("services:\n  ? [web]\n  : {}\n")
	observation, err := importDockerCompose(raw)
	if err != nil {
		t.Fatalf("import Docker Compose: %v", err)
	}
	if len(observation.Assets) != 0 {
		t.Fatalf("a non-scalar key became an asset: %#v", observation.Assets)
	}
	var found bool
	for _, unresolved := range observation.Unresolved {
		if unresolved.Code == "IMPORT_COMPOSE_KEY_NOT_SCALAR" {
			found = true
		}
	}
	if !found {
		t.Fatalf("non-scalar key was not named: %#v", observation.Unresolved)
	}
}
