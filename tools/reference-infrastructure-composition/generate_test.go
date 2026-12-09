package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func generate(t *testing.T, plan Plan, target, generator string) (Record, []genFile) {
	t.Helper()
	record, files, err := GenerateArtifacts(plan, target, generator)
	if err != nil {
		t.Fatalf("generate %s/%s: %v", target, generator, err)
	}
	return record, files
}

func fileWithPath(t *testing.T, files []genFile, path string) genFile {
	t.Helper()
	for _, f := range files {
		if f.Path == path {
			return f
		}
	}
	t.Fatalf("generator did not emit %q; emitted %d files", path, len(files))
	return genFile{}
}

// The expected resources below are hand-written from the profile table and the
// order-entry sheet: one resource per placement, the service type the profile
// names, and only the facts the plan holds.
func TestGenerateCloudFormationSkeleton(t *testing.T) {
	plan := composeFixture(t, "order-entry.sheet.json")
	record, files := generate(t, plan, "aws", "cloudformation")
	if record.Generator != "cloudformation" || record.Target != "aws" || record.TargetVerdict != VerdictSatisfied {
		t.Fatalf("record identity: %#v", record)
	}
	if len(record.Files) != 1 || record.Files[0].Path != "cloudformation/aws.template.json" {
		t.Fatalf("record files: %#v", record.Files)
	}
	if len(record.NotEstablished) == 0 || len(record.AuthorityLimits) == 0 {
		t.Fatalf("record ceiling is empty: %#v", record)
	}
	template := fileWithPath(t, files, "cloudformation/aws.template.json")
	var decoded struct {
		AWSTemplateFormatVersion string                 `json:"AWSTemplateFormatVersion"`
		Metadata                 map[string]any         `json:"Metadata"`
		Resources                map[string]cfnResource `json:"Resources"`
	}
	if err := json.Unmarshal(template.Content, &decoded); err != nil {
		t.Fatalf("template is not JSON: %v", err)
	}
	if decoded.AWSTemplateFormatVersion != "2010-09-09" {
		t.Fatalf("template version: %q", decoded.AWSTemplateFormatVersion)
	}
	wants := map[string]string{
		"OrderEntryWeb":         "AWS::ECS::Service",
		"OrderEntryBatch":       "AWS::ECS::Service",
		"OrderEntrySales":       "AWS::RDS::DBInstance",
		"OrderEntryAttachments": "AWS::S3::Bucket",
	}
	if len(decoded.Resources) != len(wants) {
		t.Fatalf("template has %d resources, want %d: %#v", len(decoded.Resources), len(wants), decoded.Resources)
	}
	for logicalID, wantType := range wants {
		resource, ok := decoded.Resources[logicalID]
		if !ok {
			t.Fatalf("template has no logical id %q: %#v", logicalID, decoded.Resources)
		}
		if resource.Type != wantType {
			t.Fatalf("%s type = %q, want %q", logicalID, resource.Type, wantType)
		}
	}
	if got := decoded.Resources["OrderEntryWeb"].Properties["DesiredCount"]; got != float64(2) {
		t.Fatalf("web DesiredCount = %v, want 2", got)
	}
	if got := decoded.Resources["OrderEntrySales"].Properties["MultiAZ"]; got != true {
		t.Fatalf("sales MultiAZ = %v, want true from the declared multi-AZ mechanism", got)
	}
	if got := decoded.Metadata["PlanFingerprint"]; got != record.PlanFingerprint {
		t.Fatalf("template metadata fingerprint %v differs from record %s", got, record.PlanFingerprint)
	}
}

func TestGenerateTerraformForAwsAndGcp(t *testing.T) {
	plan := composeFixture(t, "order-entry.sheet.json")
	aws := fileWithPath(t, mustFiles(t, plan, "aws", "terraform"), "terraform/main.tf")
	for _, want := range []string{
		`resource "aws_ecs_service" "order_entry_web"`,
		"desired_count = 2",
		`resource "aws_db_instance" "order_entry_sales"`,
		`resource "aws_s3_bucket" "order_entry_attachments"`,
		`provider "aws"`,
		"# not derived: instance_class",
	} {
		if !strings.Contains(string(aws.Content), want) {
			t.Fatalf("aws terraform does not contain %q:\n%s", want, aws.Content)
		}
	}
	gcp := fileWithPath(t, mustFiles(t, plan, "gcp", "terraform"), "terraform/main.tf")
	for _, want := range []string{
		`resource "google_cloud_run_service" "order_entry_web"`,
		`resource "google_sql_database_instance" "order_entry_sales"`,
		`provider "google"`,
	} {
		if !strings.Contains(string(gcp.Content), want) {
			t.Fatalf("gcp terraform does not contain %q:\n%s", want, gcp.Content)
		}
	}
}

func mustFiles(t *testing.T, plan Plan, target, generator string) []genFile {
	t.Helper()
	_, files := generate(t, plan, target, generator)
	return files
}

func TestGenerateCDKSkeleton(t *testing.T) {
	plan := composeFixture(t, "order-entry.sheet.json")
	record, files := generate(t, plan, "aws", "cdk")
	if record.NotEstablished == nil {
		t.Fatal("cdk record does not declare what is not established")
	}
	app := fileWithPath(t, files, "cdk/app.ts")
	for _, want := range []string{
		"export class OrderEntryStack extends cdk.Stack",
		"aws_ecs.FargateService",
		"aws_rds.DatabaseInstance",
		"// NOT DERIVED",
	} {
		if !strings.Contains(string(app.Content), want) {
			t.Fatalf("cdk app does not contain %q:\n%s", want, app.Content)
		}
	}
}

func TestGenerateOnPremManifest(t *testing.T) {
	plan := composeFixture(t, "order-entry.sheet.json")
	record, files := generate(t, plan, "onprem", "onprem-manifest")
	if record.TargetVerdict != VerdictUnresolved {
		t.Fatalf("onprem record verdict = %s, want unresolved", record.TargetVerdict)
	}
	if len(record.Warnings) == 0 {
		t.Fatalf("an unresolved target generation recorded no warning: %#v", record)
	}
	manifest := fileWithPath(t, files, "onprem/deploy-plan.yaml")
	for _, want := range []string{
		`schema: "tei.infrastructure.onprem-manifest/v0"`,
		`service: "systemd-service"`,
		`verdict: "unresolved"`,
		`"host-assignment"`,
	} {
		if !strings.Contains(string(manifest.Content), want) {
			t.Fatalf("on-prem manifest does not contain %q:\n%s", want, manifest.Content)
		}
	}
}

func TestGeneratedArtifactsShareOnePlanFingerprint(t *testing.T) {
	plan := composeFixture(t, "order-entry.sheet.json")
	var fingerprints []string
	for _, pair := range [][2]string{{"aws", "cloudformation"}, {"aws", "cdk"}, {"aws", "terraform"}, {"gcp", "terraform"}} {
		record, _ := generate(t, plan, pair[0], pair[1])
		fingerprints = append(fingerprints, record.PlanFingerprint)
	}
	for i := 1; i < len(fingerprints); i++ {
		if fingerprints[i] != fingerprints[0] {
			t.Fatalf("generations name different plan fingerprints: %v", fingerprints)
		}
	}
}

func TestGeneratorSelectionRefusals(t *testing.T) {
	cases := []struct {
		name      string
		target    string
		generator string
		code      string
	}{
		{"terraform has no onprem entry", "onprem", "terraform", "GENERATOR_TARGET_NOT_APPLICABLE"},
		{"cloudformation has no gcp entry", "gcp", "cloudformation", "GENERATOR_TARGET_NOT_APPLICABLE"},
		{"unknown generator", "aws", "ansible", "GENERATOR_UNKNOWN"},
		{"unknown target", "azure", "terraform", "TARGET_UNKNOWN"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := FindGenerator(c.target, c.generator)
			refusal, ok := err.(*Refusal)
			if !ok || refusal.Code != c.code {
				t.Fatalf("refusal = %#v, want code %s", err, c.code)
			}
		})
	}
}

func TestGenerateRefusesUnsatisfiedTarget(t *testing.T) {
	plan := composeFixture(t, "strict.sheet.json")
	_, _, err := GenerateArtifacts(plan, "gcp", "terraform")
	refusal, ok := err.(*Refusal)
	if !ok || refusal.Code != "GENERATION_TARGET_UNSATISFIED" {
		t.Fatalf("refusal = %#v", err)
	}
}

func TestGenerateRefusesTargetThePlanDidNotEvaluate(t *testing.T) {
	plan := composeFixture(t, "strict.sheet.json")
	_, _, err := GenerateArtifacts(plan, "onprem", "onprem-manifest")
	refusal, ok := err.(*Refusal)
	if !ok || refusal.Code != "TARGET_NOT_IN_PLAN" {
		t.Fatalf("refusal = %#v", err)
	}
}

func TestWriteArtifactsRecordsAndReadsBack(t *testing.T) {
	plan := composeFixture(t, "order-entry.sheet.json")
	record, files := generate(t, plan, "aws", "terraform")
	dir := t.TempDir()
	if err := writeArtifacts(dir, files, record); err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		path := filepath.Join(dir, filepath.FromSlash(f.Path))
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("generated file %s is missing: %v", f.Path, err)
		}
		if got := digestBytes(raw); got != recordDigest(record, f.Path) {
			t.Fatalf("%s digest %s differs from the record", f.Path, got)
		}
	}
	rawRecord, err := os.ReadFile(filepath.Join(dir, "record.json"))
	if err != nil {
		t.Fatalf("record.json is missing: %v", err)
	}
	var decoded Record
	if err := json.Unmarshal(rawRecord, &decoded); err != nil {
		t.Fatalf("record.json is not JSON: %v", err)
	}
	if decoded.PlanFingerprint != record.PlanFingerprint || decoded.Generator != "terraform" {
		t.Fatalf("record on disk differs from the returned record: %#v", decoded)
	}
}

func recordDigest(record Record, path string) string {
	for _, f := range record.Files {
		if f.Path == path {
			return f.SHA256
		}
	}
	return ""
}

func TestGroupDescriptionMatchesSelection(t *testing.T) {
	group := DescribeGroup()
	for _, g := range group.Generators {
		if _, err := FindGenerator(g.Target, g.ID); err != nil {
			t.Fatalf("description names %s/%s but selection refuses it: %v", g.Target, g.ID, err)
		}
	}
	if len(group.Targets) != 3 || len(group.Importers) != 6 || len(group.DiagramFormats) != 4 {
		t.Fatalf("group description: targets %d, importers %d, diagram formats %d", len(group.Targets), len(group.Importers), len(group.DiagramFormats))
	}
}
