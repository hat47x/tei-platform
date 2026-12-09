package main

import (
	"reflect"
	"testing"
)

// The expected values below are written by hand from the state fixture: two
// managed resources in the root, one in a child module, one unmapped type, one
// data source, and the unconditional not-compared entry.
func TestImportTerraformStateMapsModulesAndModes(t *testing.T) {
	raw := exampleFile(t, "existing", "terraform", "state.json")
	observation, err := importTerraformState(raw)
	if err != nil {
		t.Fatalf("import the Terraform state: %v", err)
	}
	if observation.Schema != ObservationSchema || observation.Format != "terraform-state" {
		t.Fatalf("observation identity: %#v", observation)
	}
	if observation.Source.Path != "" || observation.Source.SHA256 != "" {
		t.Fatalf("the importer set a Source: %#v", observation.Source)
	}
	if len(observation.Assets) != 4 {
		t.Fatalf("state was read as %d assets, want 4: %#v", len(observation.Assets), observation.Assets)
	}
	want := map[string]string{
		"aws_s3_bucket.legacy_assets":                  "object",
		"aws_db_instance.legacy_db":                    "relational",
		"aws_lambda_function.legacy_batch":             "",
		"module.legacy_app.aws_ecs_service.legacy_web": "compute",
	}
	got := map[string]string{}
	for _, asset := range observation.Assets {
		got[asset.ID] = asset.Category
	}
	if len(got) != len(want) {
		t.Fatalf("asset ids = %v, want %v", got, want)
	}
	for id, category := range want {
		if got[id] != category {
			t.Fatalf("%s category = %q, want %q", id, got[id], category)
		}
	}

	var codes []string
	for _, unresolved := range observation.Unresolved {
		codes = append(codes, unresolved.Code)
	}
	for _, wantCode := range []string{
		"IMPORT_RESOURCE_TYPE_NOT_MAPPED",
		"IMPORT_STATE_DATA_SOURCE_NOT_ASSET",
		"IMPORT_STATE_ATTRIBUTES_NOT_COMPARED",
	} {
		found := false
		for _, code := range codes {
			if code == wantCode {
				found = true
			}
		}
		if !found {
			t.Fatalf("unresolved codes %v do not include %s", codes, wantCode)
		}
	}
}

func TestImportTerraformStateRefusesUnreadableDocuments(t *testing.T) {
	cases := []struct {
		name string
		raw  []byte
		code string
	}{
		{"invalid json", []byte(`{"values":`), "IMPORT_STATE_UNREADABLE"},
		{"missing root module", []byte(`{"format_version":"1.0","values":{}}`), "IMPORT_STATE_UNREADABLE"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := importTerraformState(c.raw)
			refusal, ok := err.(*Refusal)
			if !ok || refusal.Code != c.code {
				t.Fatalf("refusal = %#v, want %s", err, c.code)
			}
		})
	}
}

func TestImportTerraformStateIsDeterministic(t *testing.T) {
	raw := exampleFile(t, "existing", "terraform", "state.json")
	first, err := importTerraformState(raw)
	if err != nil {
		t.Fatal(err)
	}
	second, err := importTerraformState(raw)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(first, second) {
		t.Fatal("two imports of the same state differ")
	}
}

func TestTerraformStateFormatVersionIsReported(t *testing.T) {
	raw := []byte(`{"format_version":"2.0","values":{"root_module":{"resources":[]}}}`)
	observation, err := importTerraformState(raw)
	if err != nil {
		t.Fatal(err)
	}
	var hasUnknown bool
	for _, unresolved := range observation.Unresolved {
		if unresolved.Code == "IMPORT_STATE_FORMAT_VERSION_UNKNOWN" {
			hasUnknown = true
		}
	}
	if !hasUnknown {
		t.Fatalf("an unsupported format_version was not named: %#v", observation.Unresolved)
	}
}
