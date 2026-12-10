package main

import (
	"strings"
	"testing"
)

// The generated CDK app was typechecked with TypeScript 7.0.2 and aws-cdk-lib
// 2.278.0 on 2026-12-09. CI cannot install the CDK toolchain, so this test pins
// the shape that made that typecheck pass, and the record keeps the remaining
// ceiling (synth) rather than claiming validation is missing.
func TestCDKAppShapeAndRecordCeiling(t *testing.T) {
	plan := composeFixture(t, "order-entry.sheet.json")
	record, files := generate(t, plan, "aws", "cdk")
	app := string(fileWithPath(t, files, "cdk/app.ts").Content)
	for _, want := range []string{
		"import * as cdk from 'aws-cdk-lib';",
		"export interface PlacementFact {",
		"export const placements: readonly PlacementFact[] = [",
		"export class OrderEntryStack extends cdk.Stack {",
		"constructor(scope: cdk.App, id: string, props?: cdk.StackProps) {",
		"// NOT DERIVED:",
	} {
		if !strings.Contains(app, want) {
			t.Fatalf("generated CDK app does not contain %q:\n%s", want, app)
		}
	}
	ceiling := strings.Join(record.NotEstablished, ",")
	if strings.Contains(ceiling, "not-typechecked") {
		t.Fatalf("record still claims the app is not typechecked: %q", ceiling)
	}
	if !strings.Contains(ceiling, "app-is-not-synthesized") {
		t.Fatalf("record lost the per-artifact synth ceiling: %v", record.NotEstablished)
	}
	if !strings.Contains(ceiling, "constructs-are-not-wired") {
		t.Fatalf("record does not say the constructs are unwired: %v", record.NotEstablished)
	}
}

// The placements array must not lose a plan placement: a typechecked app that
// silently drops one would synthesize a stack that disagrees with the plan.
func TestCDKAppListsEveryPlacement(t *testing.T) {
	plan := composeFixture(t, "order-entry.sheet.json")
	_, files := generate(t, plan, "aws", "cdk")
	app := string(fileWithPath(t, files, "cdk/app.ts").Content)
	aws := targetVerdict(t, plan, "aws")
	for _, placement := range aws.Placements {
		if !strings.Contains(app, placement.ID) {
			t.Fatalf("generated CDK app omits placement %s", placement.ID)
		}
	}
}
