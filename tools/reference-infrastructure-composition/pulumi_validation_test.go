package main

import (
	"encoding/json"
	"strings"
	"testing"
)

// The generated Pulumi program was typechecked with TypeScript 7.0.2,
// @pulumi/pulumi 3.279.0 and @pulumi/aws 7.56.0 on 2026-12-09. CI cannot install
// the Pulumi SDK, so this test pins the shape that made it pass: the imports,
// the placement facts, the SDK classes the resourceTypes map references, and
// the record's remaining ceiling.
func TestPulumiProgramShapeAndRecordCeiling(t *testing.T) {
	plan := composeFixture(t, "order-entry.sheet.json")
	record, files := generate(t, plan, "aws", "pulumi")
	app := string(fileWithPath(t, files, "pulumi/index.ts").Content)
	for _, want := range []string{
		"import * as pulumi from '@pulumi/pulumi';",
		"import * as aws from '@pulumi/aws';",
		"export interface PlacementFact {",
		"export const placements: readonly PlacementFact[] = [",
		"export const resourceTypes = {",
		"'ecs-fargate-service': aws.ecs.Service,",
		"'rds-postgres': aws.rds.Instance,",
		"'s3-bucket': aws.s3.Bucket,",
		"export class SkeletonState {",
		"// NOT DERIVED:",
	} {
		if !strings.Contains(app, want) {
			t.Fatalf("generated Pulumi program does not contain %q:\n%s", want, app)
		}
	}
	ceiling := strings.Join(record.NotEstablished, ",")
	if !strings.Contains(ceiling, "resources-are-not-declared") || !strings.Contains(ceiling, "stack-and-credentials-are-not-derived") {
		t.Fatalf("record ceiling = %v", record.NotEstablished)
	}
	if strings.Contains(ceiling, "program-is-not-previewed") {
		t.Fatalf("record still claims preview is missing after the 2026-12-09 run: %v", record.NotEstablished)
	}
}

// The program must name every placement, and the resourceTypes map must cover
// every AWS profile service the full-coverage sheet exercises.
func TestPulumiProgramCoversEveryPlacementAndService(t *testing.T) {
	plan := composeFixture(t, "full-coverage.sheet.json")
	_, files := generate(t, plan, "aws", "pulumi")
	app := string(fileWithPath(t, files, "pulumi/index.ts").Content)
	awsTarget := targetVerdict(t, plan, "aws")
	for _, placement := range awsTarget.Placements {
		if !strings.Contains(app, placement.ID) {
			t.Fatalf("generated Pulumi program omits placement %s", placement.ID)
		}
	}
	for service, classRef := range map[string]string{
		"ecs-fargate-service":   "aws.ecs.Service",
		"eventbridge-scheduler": "aws.scheduler.Schedule",
		"rds-postgres":          "aws.rds.Instance",
		"s3-bucket":             "aws.s3.Bucket",
		"elasticache-redis":     "aws.elasticache.Cluster",
	} {
		if !strings.Contains(app, "'"+service+"': "+classRef) {
			t.Fatalf("resourceTypes does not name %s as %s", service, classRef)
		}
	}
}

func TestPulumiProjectFilesAreReadable(t *testing.T) {
	plan := composeFixture(t, "order-entry.sheet.json")
	_, files := generate(t, plan, "aws", "pulumi")
	manifest := string(fileWithPath(t, files, "pulumi/package.json").Content)
	var decoded map[string]any
	if err := json.Unmarshal([]byte(manifest), &decoded); err != nil {
		t.Fatalf("package.json is not JSON: %v", err)
	}
	dependencies, _ := decoded["dependencies"].(map[string]any)
	if dependencies == nil || dependencies["@pulumi/aws"] == nil || dependencies["@pulumi/pulumi"] == nil {
		t.Fatalf("package.json does not declare the Pulumi SDK: %#v", decoded)
	}
	project := string(fileWithPath(t, files, "pulumi/Pulumi.yaml").Content)
	if !strings.Contains(project, "runtime: nodejs") {
		t.Fatalf("Pulumi.yaml has no nodejs runtime:\n%s", project)
	}
}

func TestPulumiIsOnlyDeclaredForAWS(t *testing.T) {
	if _, err := FindGenerator("gcp", "pulumi"); err == nil {
		t.Fatal("Pulumi generation was accepted for gcp")
	} else if refusal, ok := err.(*Refusal); !ok || refusal.Code != "GENERATOR_TARGET_NOT_APPLICABLE" {
		t.Fatalf("refusal = %#v", err)
	}
}
