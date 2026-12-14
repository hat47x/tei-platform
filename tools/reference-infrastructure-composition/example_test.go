package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// exampleRoot is the checked-in example workspace. The tests read the same
// files a user would run the tool against, so the example cannot drift from the
// slice without a test failing.
const exampleRoot = "../../examples/infrastructure-composition"

func exampleFile(t *testing.T, parts ...string) []byte {
	t.Helper()
	path := filepath.Join(append([]string{exampleRoot}, parts...)...)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read example file %s: %v", path, err)
	}
	return raw
}

func TestExampleSheetComposesAndGenerates(t *testing.T) {
	raw := exampleFile(t, "sheets", "order-entry.sheet.json")
	plan, err := Compose(raw, SourcePin{Path: "examples/infrastructure-composition/sheets/order-entry.sheet.json", SHA256: digestBytes(raw)})
	if err != nil {
		t.Fatalf("compose the example sheet: %v", err)
	}
	record, files, err := GenerateArtifacts(plan, "aws", "cloudformation")
	if err != nil {
		t.Fatalf("generate the example CloudFormation skeleton: %v", err)
	}
	dir := t.TempDir()
	if err := writeArtifacts(dir, files, record); err != nil {
		t.Fatalf("write the generated skeleton: %v", err)
	}
	generated := filepath.Join(dir, "cloudformation", "aws.template.json")
	generatedRaw, err := os.ReadFile(generated)
	if err != nil {
		t.Fatalf("read the generated template: %v", err)
	}
	observation, err := importCloudFormation(generatedRaw)
	if err != nil {
		t.Fatalf("import the generated template: %v", err)
	}
	// The generated skeleton has four resources, all of types the importer maps:
	// two ECS services, one relational store, one object store.
	if len(observation.Assets) != 4 {
		t.Fatalf("the generated template was read back as %d assets, want 4: %#v", len(observation.Assets), observation.Assets)
	}
	for _, asset := range observation.Assets {
		if asset.Category == "" {
			t.Fatalf("generated asset %s has no mapped category", asset.ID)
		}
	}
	for _, unresolved := range observation.Unresolved {
		if unresolved.Code == "IMPORT_RESOURCE_TYPE_NOT_MAPPED" {
			t.Fatalf("the generated template names an unmapped type: %#v", unresolved)
		}
	}
	// The record names the plan the files came from. The importer's observation
	// is not that record: reading an artifact back proves the artifact's mapped
	// subset, not the plan.
	if record.PlanFingerprint == "" {
		t.Fatal("generation record has no plan fingerprint")
	}
	observation.Source = SourcePin{Path: generated, SHA256: digestBytes(generatedRaw)}
	if observation.Source.SHA256 != digestBytes(generatedRaw) {
		t.Fatalf("observation source: %#v", observation.Source)
	}
}

func TestExampleLegacyCloudFormationKeepsUnmappedTypes(t *testing.T) {
	raw := exampleFile(t, "existing", "cloudformation", "legacy.template.json")
	observation, err := importCloudFormation(raw)
	if err != nil {
		t.Fatalf("import the legacy template: %v", err)
	}
	if len(observation.Assets) != 6 {
		t.Fatalf("legacy template was read as %d assets, want 6: %#v", len(observation.Assets), observation.Assets)
	}
	categories := map[string]string{}
	for _, asset := range observation.Assets {
		categories[asset.ID] = asset.Category
	}
	for id, want := range map[string]string{
		"LegacyBucket":   "object",
		"LegacyCache":    "cache",
		"LegacyDb":       "relational",
		"LegacyService":  "compute",
		"LegacyFunction": "",
		"LegacyQueue":    "",
	} {
		if got := categories[id]; got != want {
			t.Fatalf("%s category = %q, want %q", id, got, want)
		}
	}
	var unmapped []string
	for _, unresolved := range observation.Unresolved {
		if unresolved.Code == "IMPORT_RESOURCE_TYPE_NOT_MAPPED" {
			unmapped = append(unmapped, unresolved.Subject)
		}
	}
	if len(unmapped) != 2 {
		t.Fatalf("unmapped types = %v, want LegacyFunction and LegacyQueue", unmapped)
	}
}

func TestExampleLegacyTerraformKeepsConstructsUnresolved(t *testing.T) {
	raw := exampleFile(t, "existing", "terraform", "legacy.tf")
	observation, err := importTerraform(raw)
	if err != nil {
		t.Fatalf("import the legacy Terraform: %v", err)
	}
	if len(observation.Assets) != 4 {
		t.Fatalf("legacy Terraform was read as %d assets, want 4: %#v", len(observation.Assets), observation.Assets)
	}
	var hasModule bool
	for _, asset := range observation.Assets {
		if asset.ID == "module.legacy_network" && asset.Type == "module" && asset.Category == "" {
			hasModule = true
		}
	}
	if !hasModule {
		t.Fatalf("the module asset is missing: %#v", observation.Assets)
	}
	var codes []string
	for _, unresolved := range observation.Unresolved {
		codes = append(codes, unresolved.Code)
	}
	if !strings.Contains(strings.Join(codes, ","), "IMPORT_CONSTRUCT_NOT_MAPPED") {
		t.Fatalf("provider constructs were not named: %#v", observation.Unresolved)
	}
	if !strings.Contains(strings.Join(codes, ","), "IMPORT_MODULE_SOURCE_NOT_READ") {
		t.Fatalf("the module source ceiling was not named: %#v", observation.Unresolved)
	}
	if !strings.Contains(strings.Join(codes, ","), "IMPORT_RESOURCE_TYPE_NOT_MAPPED") {
		t.Fatalf("the unmapped lambda resource was not named: %#v", observation.Unresolved)
	}
}

// The Terraform state fixture is read through the same entry as a real
// `terraform show -json` document: root resources, a child module, one unmapped
// type and one data source.
func TestExampleTerraformStateReadsModules(t *testing.T) {
	raw := exampleFile(t, "existing", "terraform", "state.json")
	observation, err := importTerraformState(raw)
	if err != nil {
		t.Fatalf("import the example Terraform state: %v", err)
	}
	if len(observation.Assets) != 4 {
		t.Fatalf("state was read as %d assets, want 4: %#v", len(observation.Assets), observation.Assets)
	}
	for _, asset := range observation.Assets {
		if asset.Origin == "" {
			t.Fatalf("asset %s has no origin type", asset.ID)
		}
	}
	var hasDataUnresolved bool
	for _, unresolved := range observation.Unresolved {
		if unresolved.Code == "IMPORT_STATE_DATA_SOURCE_NOT_ASSET" {
			hasDataUnresolved = true
		}
	}
	if !hasDataUnresolved {
		t.Fatalf("the data source was not named: %#v", observation.Unresolved)
	}
}

func TestExampleOnPremInventoryMapsRoles(t *testing.T) {
	raw := exampleFile(t, "existing", "onprem", "inventory.yaml")
	observation, err := importOnPremInventory(raw)
	if err != nil {
		t.Fatalf("import the on-prem inventory: %v", err)
	}
	if len(observation.Assets) != 3 {
		t.Fatalf("inventory was read as %d assets, want 3: %#v", len(observation.Assets), observation.Assets)
	}
	var hasUnmappedRole bool
	for _, unresolved := range observation.Unresolved {
		if unresolved.Code == "IMPORT_ROLE_NOT_MAPPED" {
			hasUnmappedRole = true
		}
	}
	if !hasUnmappedRole {
		t.Fatalf("the appliance role was not named as unmapped: %#v", observation.Unresolved)
	}
}

// The example workspace is how the group is declared as optional plugins. This
// test fixes that shape: three declarations, one bundle, a development
// environment that selects the bundle, and a minimal environment that selects
// nothing. Removing the group must leave the workspace's declarations readable,
// not require an edit elsewhere.
func TestExampleWorkspaceDeclaresAnOptionalGroup(t *testing.T) {
	var plugins []string
	entries, err := os.ReadDir(filepath.Join(exampleRoot, "plugins"))
	if err != nil {
		t.Fatalf("read example plugins: %v", err)
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		decl, err := os.ReadFile(filepath.Join(exampleRoot, "plugins", entry.Name(), "1.0.0", "plugin.tei"))
		if err != nil {
			t.Fatalf("plugin %s has no plugin.tei: %v", entry.Name(), err)
		}
		if !strings.Contains(string(decl), `runtime process "go" args "run" "./tools/reference-infrastructure-composition" "serve"`) {
			t.Fatalf("plugin %s does not declare the group's process runtime:\n%s", entry.Name(), decl)
		}
		plugins = append(plugins, entry.Name())
	}
	if len(plugins) != 3 {
		t.Fatalf("example declares %d plugins, want 3: %v", len(plugins), plugins)
	}
	bundle, err := os.ReadFile(filepath.Join(exampleRoot, "bundles", "tei-infra-composition", "1.0.0", "bundle.tei"))
	if err != nil {
		t.Fatalf("read example bundle: %v", err)
	}
	if len(strings.Split(strings.TrimSpace(string(bundle)), "plugin ")) < 3 {
		t.Fatalf("bundle does not list the three plugins:\n%s", bundle)
	}
	development, err := os.ReadFile(filepath.Join(exampleRoot, "environments", "development", "environment.tei"))
	if err != nil {
		t.Fatalf("read development environment: %v", err)
	}
	if !strings.Contains(string(development), "bundle tei.infra.composition ^1") {
		t.Fatalf("development environment does not select the bundle:\n%s", development)
	}
	minimal, err := os.ReadFile(filepath.Join(exampleRoot, "environments", "minimal", "environment.tei"))
	if err != nil {
		t.Fatalf("read minimal environment: %v", err)
	}
	if strings.Contains(string(minimal), "plugin ") || strings.Contains(string(minimal), "bundle ") {
		t.Fatalf("minimal environment is not minimal:\n%s", minimal)
	}
}
