package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A C plan reports the bundle and the change without writing, and names the
// build and verification stages as not run: the C bundle is built and run by
// the target's own toolchain.
func TestTargetPlanOfABundleWritesNothing(t *testing.T) {
	workspaceRoot := referenceWorkspaceForPlacement(t)
	outDir := filepath.Join(t.TempDir(), "bundle")
	code, envelope := runTarget(t,
		"-workspace", workspaceRoot,
		"-out", outDir,
		"-target", "c", "-plan", "-no-checkout",
	)
	if code != 0 || !envelope.OK {
		t.Fatalf("the bundle plan failed: code=%d error=%+v", code, envelope.Error)
	}
	if envelope.Mode != "plan" || envelope.Result.Plan == nil {
		t.Fatalf("mode=%q plan=%+v", envelope.Mode, envelope.Result.Plan)
	}
	if _, err := os.Stat(outDir); !os.IsNotExist(err) {
		t.Fatalf("a bundle plan wrote the output directory: %v", err)
	}
	statuses := map[string]string{}
	for _, stage := range envelope.Result.Plan.Stages {
		statuses[stage.Name] = stage.Status
	}
	for _, notRun := range []string{"build", "execution-verification"} {
		if statuses[notRun] != "not-run" {
			t.Fatalf("stage %s=%q", notRun, statuses[notRun])
		}
	}
	if statuses["rule-lowering"] != "done" {
		t.Fatalf("stage statuses=%v", statuses)
	}
	if envelope.Result.Boundary != targetPlanBoundary {
		t.Fatalf("boundary=%q", envelope.Result.Boundary)
	}
}

// A bundle is placed beside the Host's own files without touching them.
func TestTargetPlaceWritesABundleBesideHostFiles(t *testing.T) {
	workspaceRoot := referenceWorkspaceForPlacement(t)
	host := t.TempDir()
	writeHostFile(t, host, "README.md", "the Host's readme\n")
	code, envelope := runTarget(t,
		"-workspace", workspaceRoot,
		"-out", host,
		"-target", "c", "-place", "-no-checkout",
	)
	if code != 0 || !envelope.OK {
		t.Fatalf("the bundle placement failed: code=%d error=%+v", code, envelope.Error)
	}
	if envelope.Result.Placement == nil || !envelope.Result.Placement.HostAware {
		t.Fatalf("placement=%+v", envelope.Result.Placement)
	}
	if envelope.Result.Boundary != targetPlacementBoundary {
		t.Fatalf("boundary=%q", envelope.Result.Boundary)
	}
	for _, name := range []string{"tei_rules.c", "tei_rules.h"} {
		if _, err := os.Stat(filepath.Join(host, name)); err != nil {
			t.Fatalf("the placement wrote no %s: %v", name, err)
		}
	}
	readme, err := os.ReadFile(filepath.Join(host, "README.md"))
	if err != nil || string(readme) != "the Host's readme\n" {
		t.Fatalf("the placement changed the Host's readme: %q %v", readme, err)
	}
}

// A bundle member path the Host already holds is refused before anything is
// written.
func TestTargetPlaceRefusesABundleHostPath(t *testing.T) {
	workspaceRoot := referenceWorkspaceForPlacement(t)
	host := t.TempDir()
	writeHostFile(t, host, "tei_rules.c", "/* the Host's own file */\n")
	code, envelope := runTargetFailure(t,
		"-workspace", workspaceRoot,
		"-out", host,
		"-target", "c", "-place", "-no-checkout",
	)
	if code != 1 {
		t.Fatalf("exit code=%d, want 1", code)
	}
	if envelope.Error == nil || envelope.Error.Code != resultCodeTargetPlacementRefused {
		t.Fatalf("error=%+v", envelope.Error)
	}
	if !strings.Contains(envelope.Error.Message, "tei_rules.c") {
		t.Fatalf("the refusal does not name the Host path: %q", envelope.Error.Message)
	}
	if body, _ := os.ReadFile(filepath.Join(host, "tei_rules.c")); string(body) != "/* the Host's own file */\n" {
		t.Fatalf("the refused placement changed the Host's file: %q", body)
	}
	if _, err := os.Stat(filepath.Join(host, "codegen-manifest.json")); !os.IsNotExist(err) {
		t.Fatalf("the refused placement wrote a manifest: %v", err)
	}
}

// A plan of a bundle placement writes nothing and reports the Host path
// conflict as a refusal.
func TestTargetPlanPlaceOfABundleWritesNothing(t *testing.T) {
	workspaceRoot := referenceWorkspaceForPlacement(t)
	host := t.TempDir()
	writeHostFile(t, host, "README.md", "host\n")
	code, envelope := runTarget(t,
		"-workspace", workspaceRoot,
		"-out", host,
		"-target", "c", "-plan", "-place", "-no-checkout",
	)
	if code != 0 || !envelope.OK {
		t.Fatalf("the bundle placement plan failed: code=%d error=%+v", code, envelope.Error)
	}
	if envelope.Result.Plan == nil || !envelope.Result.Plan.Place {
		t.Fatalf("plan=%+v", envelope.Result.Plan)
	}
	if _, err := os.Stat(filepath.Join(host, "tei_rules.c")); !os.IsNotExist(err) {
		t.Fatalf("the bundle placement plan wrote a member: %v", err)
	}
	statuses := map[string]string{}
	for _, stage := range envelope.Result.Plan.Stages {
		statuses[stage.Name] = stage.Status
	}
	if statuses["placement"] != "done" {
		t.Fatalf("stage statuses=%v", statuses)
	}
	if envelope.Result.Boundary != targetPlacementPlanBoundary {
		t.Fatalf("boundary=%q", envelope.Result.Boundary)
	}
}
