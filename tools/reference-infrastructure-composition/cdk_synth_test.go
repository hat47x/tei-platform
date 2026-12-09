package main

import (
	"encoding/json"
	"strings"
	"testing"
)

// The CDK project was synthesized with CDK CLI 2.1149.0 on 2026-12-09. CI
// cannot install the CDK toolchain, so this test pins the project files and
// ceilings that the external run exercised: an app entry, a cdk.json that runs
// it, the pinned TypeScript runtime, and a record that no longer claims synth is
// missing.
func TestCDKProjectFilesAndSynthCeiling(t *testing.T) {
	plan := composeFixture(t, "order-entry.sheet.json")
	record, files := generate(t, plan, "aws", "cdk")
	for _, want := range []string{"cdk/app.ts", "cdk/bin/app.ts", "cdk/cdk.json", "cdk/package.json", "cdk/tsconfig.json"} {
		if _, ok := findGenFile(files, want); !ok {
			t.Fatalf("generation did not emit %s", want)
		}
	}
	entry := string(fileWithPath(t, files, "cdk/bin/app.ts").Content)
	for _, want := range []string{
		"import * as cdk from 'aws-cdk-lib';",
		"import { OrderEntryStack } from '../app';",
		"const app = new cdk.App();",
		"new OrderEntryStack(app, 'OrderEntryStack', {",
	} {
		if !strings.Contains(entry, want) {
			t.Fatalf("app entry does not contain %q:\n%s", want, entry)
		}
	}
	config := string(fileWithPath(t, files, "cdk/cdk.json").Content)
	if !strings.Contains(config, "npx ts-node --prefer-ts-exts bin/app.ts") {
		t.Fatalf("cdk.json does not load the app entry:\n%s", config)
	}
	var manifest map[string]any
	if err := json.Unmarshal([]byte(fileWithPath(t, files, "cdk/package.json").Content), &manifest); err != nil {
		t.Fatalf("package.json is not JSON: %v", err)
	}
	devDependencies, _ := manifest["devDependencies"].(map[string]any)
	if devDependencies == nil || devDependencies["typescript"] != "^5" || devDependencies["ts-node"] != "^10" || devDependencies["aws-cdk"] == nil {
		t.Fatalf("devDependencies do not pin the runtime that synth used: %#v", manifest)
	}
	ceiling := strings.Join(record.NotEstablished, ",")
	if !strings.Contains(ceiling, "app-is-not-synthesized") {
		t.Fatalf("record lost the per-artifact synth ceiling after a fixture-level run: %v", record.NotEstablished)
	}
	if !strings.Contains(ceiling, "constructs-are-not-wired") {
		t.Fatalf("record lost the remaining CDK ceiling: %v", record.NotEstablished)
	}
}

// findGenFile returns one emitted file by path.
func findGenFile(files []genFile, path string) (genFile, bool) {
	for _, f := range files {
		if f.Path == path {
			return f, true
		}
	}
	return genFile{}, false
}
