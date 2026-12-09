package main

import (
	"reflect"
	"strings"
	"testing"
)

// A saved CloudFormation template may be YAML. The importer reads the same
// logical IDs and types as it does for JSON; intrinsic-function tags in property
// values do not stop the read.
func TestImportCloudFormationReadsYAMLTemplates(t *testing.T) {
	raw := exampleFile(t, "existing", "cloudformation", "legacy.template.yaml")
	observation, err := importCloudFormation(raw)
	if err != nil {
		t.Fatalf("import the YAML template: %v", err)
	}
	if observation.Format != "cloudformation" || observation.Source.SHA256 != "" {
		t.Fatalf("observation identity: %#v", observation)
	}
	want := map[string]string{
		"LegacyBucket":   "object",
		"LegacyDb":       "relational",
		"LegacyQueue":    "",
		"LegacyFunction": "",
	}
	if len(observation.Assets) != len(want) {
		t.Fatalf("assets = %#v, want %d", observation.Assets, len(want))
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
	if codes["IMPORT_RESOURCE_TYPE_NOT_MAPPED"] != 2 || codes["IMPORT_ATTRIBUTES_NOT_COMPARED"] != 1 {
		t.Fatalf("unresolved codes = %#v", observation.Unresolved)
	}
}

// The YAML property values are not read, so a template whose properties would
// be unreadable in another tool still yields the same identity-only observation.
func TestImportCloudFormationYAMLPropertiesAreNotRead(t *testing.T) {
	raw := exampleFile(t, "existing", "cloudformation", "legacy.template.yaml")
	observation, err := importCloudFormation(raw)
	if err != nil {
		t.Fatal(err)
	}
	for _, unresolved := range observation.Unresolved {
		if strings.Contains(unresolved.Reason, "legacy-") {
			t.Fatalf("a property value leaked into the observation: %#v", unresolved)
		}
	}
}

func TestImportCloudFormationYAMLRefusalsAndDeterminism(t *testing.T) {
	for _, raw := range [][]byte{
		[]byte("Resources: [\n"),
		[]byte("AWSTemplateFormatVersion: '2010-09-09'\n"),
	} {
		if _, err := importCloudFormation(raw); err == nil {
			t.Fatalf("an unreadable template was accepted: %q", raw)
		} else if refusal, ok := err.(*Refusal); !ok || refusal.Code != "IMPORT_TEMPLATE_UNREADABLE" {
			t.Fatalf("refusal = %#v", err)
		}
	}
	raw := exampleFile(t, "existing", "cloudformation", "legacy.template.yaml")
	first, err := importCloudFormation(raw)
	if err != nil {
		t.Fatal(err)
	}
	second, err := importCloudFormation(raw)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(first, second) {
		t.Fatal("two imports of the same YAML template differ")
	}
}
