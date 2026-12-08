package main

import (
	"bytes"
	"encoding/json"
	"os/exec"
	"strings"
	"testing"
)

// Expectations here are derived by hand from testdata/okf-k1-v02 and the OKF v0.2
// text, not from any expected-output file; they are not an independent Reader oracle.

func runOKFProject(t *testing.T, root, concept string, maxFile int64) (map[string]any, int, string) {
	t.Helper()
	var out bytes.Buffer
	code, err := okfBundleJSON(&out, root, concept, "", "", "", maxFile, 0, 0, true, 0)
	if err != nil {
		t.Fatalf("okfBundleJSON: %v", err)
	}
	var envelope map[string]any
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("stdout is not one JSON envelope: %v (%q)", err, out.String())
	}
	return envelope, code, out.String()
}

func projectionOf(t *testing.T, envelope map[string]any) map[string]any {
	t.Helper()
	p, ok := envelope["result"].(map[string]any)["projection"].(map[string]any)
	if !ok {
		t.Fatalf("projection missing: %v", envelope["result"])
	}
	return p
}

func TestOKFBundleProjectionAbsentByDefaultPresentWithFlag(t *testing.T) {
	plain, _, _ := runOKFBundle(t, okfFixturePath, "", "", "", "", 0)
	if _, present := plain["result"].(map[string]any)["projection"]; present {
		t.Fatal("projection must be absent without -project")
	}
	envelope, code, raw := runOKFProject(t, okfFixturePath, "", 0)
	if code != 0 || envelope["mode"] != resultModeBundle {
		t.Fatalf("code=%d body=%s", code, raw)
	}
	result := envelope["result"].(map[string]any)
	p := projectionOf(t, envelope)
	if p["admission"] != "candidate" || p["profile"] != "read-only-candidates" {
		t.Fatalf("projection head = %v", p)
	}
	// Hand-derived: 3 subjects + 1 source + 2 relations; 21 losses (the earlier 11 plus 10: reader observations, source kind, notEvaluated, options).
	candidates := p["candidates"].([]any)
	if len(candidates) != 6 || len(p["losses"].([]any)) != 21 {
		t.Fatalf("candidates=%d losses=%d, want 6 and 21", len(candidates), len(p["losses"].([]any)))
	}
	for _, raw := range candidates {
		c := raw.(map[string]any)
		if c["source"].(map[string]any)["artifactDigest"] == "" {
			t.Fatalf("candidate = %v", c)
		}
	}
	// The F0 verdict, completeness and notEvaluated stay as the read reported them.
	if result["format"].(map[string]any)["conformant"] != true || result["completeness"].(map[string]any)["complete"] != true {
		t.Fatalf("read verdict changed: %v", result)
	}
	if p["candidateSetComplete"] != true || p["completeness"].(map[string]any)["complete"] != true {
		t.Fatalf("projection completeness = %v", p)
	}
	if len(result["notEvaluated"].(map[string]any)["items"].([]any)) == 0 || len(p["notProposed"].([]any)) == 0 {
		t.Fatal("notEvaluated and notProposed must be present")
	}
	if _, present := p["accepted"]; present {
		t.Fatal("projection must not carry an acceptance field")
	}
}

// A partial read must stay visibly partial inside the projection, not only in the
// sibling completeness field.
func TestOKFBundleProjectionOfPartialReadIsPartial(t *testing.T) {
	dir := t.TempDir()
	writeWorkspaceFile(t, dir, "a.md", okfMinimalConcept)
	writeWorkspaceFile(t, dir, "big.md", "---\ntype: B\n---\n\n"+strings.Repeat("x", 300))
	envelope, code, raw := runOKFProject(t, dir, "", 100)
	if code != 0 {
		t.Fatalf("code=%d body=%s", code, raw)
	}
	p := projectionOf(t, envelope)
	if p["candidateSetComplete"] != false || p["completeness"].(map[string]any)["complete"] != false {
		t.Fatalf("projection must be partial: %v", p)
	}
	if p["bundleRevision"].(map[string]any)["scope"] != "partial" || len(p["completeness"].(map[string]any)["reasons"].([]any)) == 0 {
		t.Fatalf("projection = %v", p)
	}
	if len(p["candidates"].([]any)) != 1 {
		t.Fatalf("candidates = %v, want only the readable file", p["candidates"])
	}
	if !strings.Contains(raw, "FILE_TOO_LARGE") {
		t.Fatal("the loss manifest must name the unread file's cause")
	}
}

func TestOKFBundleProjectionDoesNotEchoThePath(t *testing.T) {
	dir := t.TempDir()
	writeWorkspaceFile(t, dir, "a.md", okfMinimalConcept)
	_, _, raw := runOKFProject(t, dir, "", 0)
	for _, needle := range []string{dir, strings.ReplaceAll(dir, "\\", "/"), strings.ReplaceAll(dir, "\\", "\\\\")} {
		if strings.Contains(raw, needle) {
			t.Fatalf("output contains the root path %q", needle)
		}
	}
}

// Decision: with -concept, mode stays concept and the projection still describes the
// whole bundle that was read (candidates may relate concepts; a per-concept slice
// would hide that). The concept list itself stays omitted.
func TestOKFBundleProjectionWithConceptCoversTheWholeBundle(t *testing.T) {
	envelope, code, raw := runOKFProject(t, okfFixturePath, "data/order", 0)
	if code != 0 || envelope["mode"] != resultModeConcept {
		t.Fatalf("code=%d body=%s", code, raw)
	}
	result := envelope["result"].(map[string]any)
	if _, present := result["concepts"]; present || result["concept"] == nil {
		t.Fatal("mode=concept shape changed")
	}
	p := projectionOf(t, envelope)
	if len(p["candidates"].([]any)) != 6 {
		t.Fatalf("candidates = %d, want the whole bundle's 6", len(p["candidates"].([]any)))
	}
	if p["bundleRevision"].(map[string]any)["value"] != result["bundleRevision"].(map[string]any)["value"] {
		t.Fatal("projection revision differs from the read revision")
	}
	// Failure paths stay the okf-bundle ones: unknown concept is exit 2, no projection.
	bad, code, raw := runOKFProject(t, okfFixturePath, "no/such", 0)
	requireOKFInvalidArgument(t, bad, code, raw)
	if bad["result"] != nil {
		t.Fatalf("a failure must not carry a result: %s", raw)
	}
}

func TestOKFBundleProjectionIsAdvertisedAndAccepted(t *testing.T) {
	found := false
	for _, flag := range advertisedFlags(catalogRecord(t, "okf-bundle")) {
		found = found || flag == "project"
	}
	if !found {
		t.Fatal("-project is not advertised")
	}
	accepted := false
	for _, name := range selectedReadOnlyFlagAllowlist["okf-bundle"] {
		accepted = accepted || name == "project"
	}
	if !accepted {
		t.Fatal("-project is not in the okf-bundle allowlist")
	}
}

// One real-binary run proves the flag wiring in main, and that -project is refused
// by a command that does not accept it.
func TestOKFBundleProjectionThroughTheBinary(t *testing.T) {
	bin := sharedCLIBinary(t)
	cmd := exec.Command(bin, "okf-bundle", "-root", okfFixturePath, "-project")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("run: %v stderr=%s", err, stderr.String())
	}
	var envelope map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("stdout = %s (%v)", stdout.String(), err)
	}
	if len(projectionOf(t, envelope)["candidates"].([]any)) != 6 {
		t.Fatalf("stdout = %s", stdout.String())
	}
	other := exec.Command(bin, "source-index", "-project")
	other.Stdout, other.Stderr = &bytes.Buffer{}, &bytes.Buffer{}
	if err := other.Run(); err == nil {
		t.Fatal("source-index must refuse -project")
	}
}
