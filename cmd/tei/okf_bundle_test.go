package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// okfFixturePath is the K1 synthetic bundle, read in place. A test that needs a
// different shape writes its own bundle under t.TempDir().
const okfFixturePath = "../../testdata/okf-k1-v02"

const okfMinimalConcept = "---\ntype: Note\n---\n\nbody\n"

func runOKFBundle(t *testing.T, root, concept, expectedRevision, workspacePath, worldPath string, maxFile int64) (map[string]any, int, string) {
	t.Helper()
	var out bytes.Buffer
	code, err := okfBundleJSON(&out, root, concept, expectedRevision, workspacePath, worldPath, maxFile, 0, 0, false, 0)
	if err != nil {
		t.Fatalf("okfBundleJSON: %v", err)
	}
	var envelope map[string]any
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("stdout is not one JSON envelope: %v (%q)", err, out.String())
	}
	return envelope, code, out.String()
}

func requireOKFInvalidArgument(t *testing.T, envelope map[string]any, code int, raw string) string {
	t.Helper()
	if code != 2 || envelope["ok"] == true {
		t.Fatalf("code=%d body=%s", code, raw)
	}
	failure, ok := envelope["error"].(map[string]any)
	if !ok || failure["code"] != resultCodeInvalidArgument {
		t.Fatalf("error = %v", envelope["error"])
	}
	return failure["message"].(string)
}

func TestOKFBundleCLIReadsTheFixture(t *testing.T) {
	envelope, code, raw := runOKFBundle(t, okfFixturePath, "", "", "", "", 0)
	if code != 0 {
		t.Fatalf("code=%d body=%s", code, raw)
	}
	if envelope["schemaVersion"] != "tei.cli.okf-bundle/v0" || envelope["ok"] != true || envelope["mode"] != resultModeBundle {
		t.Fatalf("envelope head = %v", envelope)
	}
	if _, present := envelope["workspace"]; present {
		t.Fatal("no -workspace was given, so no identity may be attached")
	}
	result := envelope["result"].(map[string]any)
	if result["okfVersion"] != "0.2" {
		t.Fatalf("okfVersion = %v", result["okfVersion"])
	}
	if _, present := result["root"]; present {
		t.Fatal("the bundle root path must not be echoed")
	}
	revision := result["bundleRevision"].(map[string]any)
	if !strings.HasPrefix(revision["value"].(string), "sha256:") || revision["scope"] != "complete" {
		t.Fatalf("revision = %v", revision)
	}
	ids := map[string]bool{}
	for _, c := range result["concepts"].([]any) {
		ids[c.(map[string]any)["conceptId"].(string)] = true
	}
	for _, want := range []string{"business/submit", "data/order", "functions/submit"} {
		if !ids[want] {
			t.Errorf("missing concept %q (got %v)", want, ids)
		}
	}
	if len(ids) != 3 {
		t.Errorf("concepts = %d, want 3", len(ids))
	}
	if result["format"].(map[string]any)["conformant"] != true {
		t.Fatalf("format = %v", result["format"])
	}
	completeness := result["completeness"].(map[string]any)
	if completeness["complete"] != true {
		t.Fatalf("completeness = %v", completeness)
	}
	if _, ok := completeness["reasons"].([]any); !ok {
		t.Fatalf("completeness.reasons must be an array, got %v", completeness["reasons"])
	}
	if items := result["notEvaluated"].(map[string]any)["items"].([]any); len(items) == 0 {
		t.Fatal("notEvaluated.items must be present")
	}
	for _, key := range []string{"indexes", "logs", "unresolvedReferences", "diagnostics", "options"} {
		if result[key] == nil {
			t.Errorf("%s is missing or null", key)
		}
	}
}

// A read that stopped short must say so even though the part it read is
// conformant. This is what lets a caller tell a partial read from a full one.
func TestOKFBundleCLIReportsAPartialRead(t *testing.T) {
	dir := t.TempDir()
	writeWorkspaceFile(t, dir, "a.md", okfMinimalConcept)
	writeWorkspaceFile(t, dir, "big.md", "---\ntype: B\n---\n\n"+strings.Repeat("x", 300))

	full, code, raw := runOKFBundle(t, dir, "", "", "", "", 0)
	if code != 0 {
		t.Fatalf("code=%d body=%s", code, raw)
	}
	part, code, raw := runOKFBundle(t, dir, "", "", "", "", 100)
	if code != 0 {
		t.Fatalf("code=%d body=%s", code, raw)
	}
	result := part["result"].(map[string]any)
	completeness := result["completeness"].(map[string]any)
	if completeness["complete"] != false || len(completeness["reasons"].([]any)) == 0 {
		t.Fatalf("completeness = %v, want incomplete with reasons", completeness)
	}
	found := false
	for _, r := range completeness["reasons"].([]any) {
		if r.(map[string]any)["code"] == "FILE_TOO_LARGE" {
			found = true
		}
	}
	if !found {
		t.Fatalf("reasons = %v, want FILE_TOO_LARGE", completeness["reasons"])
	}
	revision := result["bundleRevision"].(map[string]any)
	if revision["scope"] != "partial" {
		t.Fatalf("revision = %v, want scope partial", revision)
	}
	if revision["value"] == full["result"].(map[string]any)["bundleRevision"].(map[string]any)["value"] {
		t.Fatal("a partial revision must differ from the complete one")
	}
	// The same holds in concept mode.
	one, code, raw := runOKFBundle(t, dir, "a", "", "", "", 100)
	if code != 0 {
		t.Fatalf("code=%d body=%s", code, raw)
	}
	if one["result"].(map[string]any)["completeness"].(map[string]any)["complete"] != false {
		t.Fatal("mode=concept must carry completeness too")
	}
}

func TestOKFBundleCLIConceptMode(t *testing.T) {
	envelope, code, raw := runOKFBundle(t, okfFixturePath, "data/order", "", "", "", 0)
	if code != 0 || envelope["mode"] != resultModeConcept {
		t.Fatalf("code=%d body=%s", code, raw)
	}
	result := envelope["result"].(map[string]any)
	if _, present := result["concepts"]; present {
		t.Fatal("mode=concept must not return the whole concept list")
	}
	concept := result["concept"].(map[string]any)
	if concept["conceptId"] != "data/order" {
		t.Fatalf("conceptId = %v", concept["conceptId"])
	}
	source := concept["sources"].([]any)[0].(map[string]any)
	if source["resourceKind"] != "scope-descriptor" || source["resolution"] != "scope-descriptor-not-fetched" {
		t.Fatalf("source = %v", source)
	}
}

func TestOKFBundleCLIArgumentErrors(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "absent-dir-name")
	cases := []struct {
		name                 string
		root, concept, rev   string
		world                string
		extra                int
		wantMessageSubstring string
	}{
		{name: "no root"},
		{name: "unknown concept", root: okfFixturePath, concept: "no/such/concept"},
		{name: "missing root", root: missing},
		{name: "world", root: okfFixturePath, world: "other.json"},
		{name: "revision mismatch", root: okfFixturePath, rev: "sha256:0000", wantMessageSubstring: "bundle revision is"},
		{name: "positional", root: okfFixturePath, extra: 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			code, err := okfBundleJSON(&out, tc.root, tc.concept, tc.rev, "", tc.world, 0, 0, 0, false, tc.extra)
			if err != nil {
				t.Fatal(err)
			}
			var envelope map[string]any
			if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
				t.Fatal(err)
			}
			message := requireOKFInvalidArgument(t, envelope, code, out.String())
			// R3: no path of the machine in any message.
			if strings.Contains(message, "absent-dir-name") || strings.Contains(message, filepath.Dir(missing)) {
				t.Fatalf("message leaks the path: %q", message)
			}
			if !strings.Contains(message, tc.wantMessageSubstring) {
				t.Fatalf("message = %q, want it to contain %q", message, tc.wantMessageSubstring)
			}
		})
	}
	// A matching revision succeeds.
	ok, _, _ := runOKFBundle(t, okfFixturePath, "", "", "", "", 0)
	value := ok["result"].(map[string]any)["bundleRevision"].(map[string]any)["value"].(string)
	if _, code, raw := runOKFBundle(t, okfFixturePath, "", value, "", "", 0); code != 0 {
		t.Fatalf("matching revision: code=%d body=%s", code, raw)
	}
}

// okfWorkspaceFixture builds a workspace with a bundle inside and a bundle outside.
func okfWorkspaceFixture(t *testing.T) (ws, inside, outside string) {
	t.Helper()
	base := t.TempDir()
	if real, err := filepath.EvalSymlinks(base); err == nil {
		base = real
	}
	ws = filepath.Join(base, "ws")
	writeWorkspaceFile(t, ws, "tei.workspace.yaml", "workspace: okf_cli\nformatVersion: 1\nsources:\n  - docs\n")
	writeWorkspaceFile(t, ws, "docs/architecture.md", "# Architecture\n")
	writeWorkspaceFile(t, ws, "bundle/a.md", okfMinimalConcept)
	writeWorkspaceFile(t, base, "outside/bundle/a.md", okfMinimalConcept)
	return ws, filepath.Join(ws, "bundle"), filepath.Join(base, "outside", "bundle")
}

func requireWorkspaceAttached(t *testing.T, ws, root string) {
	t.Helper()
	envelope, code, raw := runOKFBundle(t, root, "", "", ws, "", 0)
	if code != 0 {
		t.Fatalf("root %q should be inside %q: code=%d body=%s", root, ws, code, raw)
	}
	identity, ok := envelope["workspace"].(map[string]any)
	if !ok || identity["name"] != "okf_cli" {
		t.Fatalf("workspace identity = %v", envelope["workspace"])
	}
}

func requireWorkspaceRefused(t *testing.T, ws, root string) {
	t.Helper()
	envelope, code, raw := runOKFBundle(t, root, "", "", ws, "", 0)
	msg := requireOKFInvalidArgument(t, envelope, code, raw)
	if _, present := envelope["workspace"]; present {
		t.Fatalf("an identity was attached to a refusal: %s", raw)
	}
	if envelope["result"] != nil {
		t.Fatalf("a refusal must not carry a read result: %s", raw)
	}
	if strings.Contains(msg, ws) || strings.Contains(msg, root) {
		t.Fatalf("message leaks a path: %q", msg)
	}
}

func TestOKFBundleCLIWorkspaceInsideAndOutside(t *testing.T) {
	ws, inside, outside := okfWorkspaceFixture(t)
	requireWorkspaceAttached(t, ws, inside)
	requireWorkspaceAttached(t, ws, ws) // the workspace root itself
	requireWorkspaceRefused(t, ws, outside)
	// A sibling whose name merely starts with the workspace name is outside.
	sibling := ws + "-other"
	writeWorkspaceFile(t, sibling, "a.md", okfMinimalConcept)
	requireWorkspaceRefused(t, ws, sibling)
}

func TestOKFBundleCLIWorkspaceDotDot(t *testing.T) {
	ws, _, _ := okfWorkspaceFixture(t)
	sep := string(filepath.Separator)
	// The string starts with the workspace path yet names another directory.
	escape := ws + sep + ".." + sep + "outside" + sep + "bundle"
	if _, err := os.Stat(escape); err != nil {
		t.Fatal(err)
	}
	requireWorkspaceRefused(t, ws, escape)
	// ".." that stays inside is inside.
	requireWorkspaceAttached(t, ws, ws+sep+"docs"+sep+".."+sep+"bundle")
}

func TestOKFBundleCLIWorkspaceSymlinks(t *testing.T) {
	ws, inside, outside := okfWorkspaceFixture(t)
	base := filepath.Dir(ws)

	// A symlink inside the workspace that leads out: physically outside.
	into := filepath.Join(ws, "link-out")
	if err := os.Symlink(outside, into); err != nil {
		t.Skipf("symlinks are unavailable here: %v", err)
	}
	requireWorkspaceRefused(t, ws, into)

	// The workspace named through a symlink, the root by its real path: inside.
	alias := filepath.Join(base, "ws-alias")
	if err := os.Symlink(ws, alias); err != nil {
		t.Skipf("symlinks are unavailable here: %v", err)
	}
	requireWorkspaceAttached(t, alias, inside)

	// A symlink outside the workspace that leads in: physically inside.
	link := filepath.Join(base, "link-in")
	if err := os.Symlink(inside, link); err != nil {
		t.Skipf("symlinks are unavailable here: %v", err)
	}
	requireWorkspaceAttached(t, ws, link)

	// A symlink followed by ".." resolves physically, not textually: link-out/..
	// is the outside directory's parent, not the workspace.
	requireWorkspaceRefused(t, ws, into+string(filepath.Separator)+"..")
}

func TestOKFBundleCLIWorkspaceCaseDifference(t *testing.T) {
	ws, inside, outside := okfWorkspaceFixture(t)
	upper := strings.ToUpper(inside)
	if upper == inside {
		t.Skip("path has no letters to change")
	}
	if _, err := os.Stat(upper); err != nil {
		t.Skip("case-sensitive filesystem: a different-case path names nothing, so there is no case alias to test")
	}
	// Same directory spelled in another case: the OS says it is the workspace.
	requireWorkspaceAttached(t, ws, upper)
	requireWorkspaceAttached(t, strings.ToUpper(ws), inside)
	// A different-case spelling of the outside directory stays outside.
	requireWorkspaceRefused(t, ws, strings.ToUpper(outside))
}

func TestOKFBundleCLIWorkspaceUnestablishedIsRefused(t *testing.T) {
	ws, inside, _ := okfWorkspaceFixture(t)
	// A workspace that does not exist: the relation cannot be established.
	envelope, code, raw := runOKFBundle(t, inside, "", "", filepath.Join(filepath.Dir(ws), "no-such-ws"), "", 0)
	requireOKFInvalidArgument(t, envelope, code, raw)
	// A workspace directory without a manifest cannot be loaded; no identity.
	bare := filepath.Join(filepath.Dir(ws), "bare")
	writeWorkspaceFile(t, bare, "bundle/a.md", okfMinimalConcept)
	envelope, code, raw = runOKFBundle(t, filepath.Join(bare, "bundle"), "", "", bare, "", 0)
	msg := requireOKFInvalidArgument(t, envelope, code, raw)
	if strings.Contains(msg, bare) {
		t.Fatalf("message leaks the path: %q", msg)
	}
}

func TestOKFBundleIsAdvertised(t *testing.T) {
	record := catalogRecord(t, "okf-bundle")
	if record.Effect != "read-only" || record.SchemaVersion != "tei.cli.okf-bundle/v0" || record.JSONContract != "enveloped" {
		t.Fatalf("record = %+v", record)
	}
	if !containsMode(record.Modes, resultModeBundle) || !containsMode(record.Modes, resultModeConcept) {
		t.Fatalf("modes = %v", record.Modes)
	}
	if len(record.WriteFlags) != 0 {
		t.Fatalf("writeFlags = %v, want none", record.WriteFlags)
	}
	if got := selectedReadOnlyFlagAllowlist["okf-bundle"]; len(got) != 8 {
		t.Fatalf("accepted flags = %v", got)
	}
}

// One real-binary run proves the flag wiring in main (names, int parsing, exit
// code). The binary is built once for the package by sharedCLIBinary.
func TestOKFBundleThroughTheBinary(t *testing.T) {
	bin := sharedCLIBinary(t)
	cmd := exec.Command(bin, "okf-bundle", "-root", okfFixturePath, "-concept", "data/order", "-max-file-bytes", "1048576")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("run: %v stderr=%s", err, stderr.String())
	}
	var envelope map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil || envelope["mode"] != resultModeConcept {
		t.Fatalf("stdout = %s (%v)", stdout.String(), err)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q", stderr.String())
	}
	missing := exec.Command(bin, "okf-bundle", "-root", filepath.Join(t.TempDir(), "absent-dir-name"))
	stdout.Reset()
	missing.Stdout = &stdout
	err := missing.Run()
	ee, ok := err.(*exec.ExitError)
	if !ok || ee.ExitCode() != 2 || strings.Contains(stdout.String(), "absent-dir-name") {
		t.Fatalf("err=%v stdout=%s", err, stdout.String())
	}
}

// On a partial read an unread concept must not be reported as nonexistent.
func TestOKFBundleCLIUnknownConceptOnPartialRead(t *testing.T) {
	dir := t.TempDir()
	writeWorkspaceFile(t, dir, "a.md", okfMinimalConcept)
	writeWorkspaceFile(t, dir, "big.md", "---\ntype: B\n---\n\n"+strings.Repeat("x", 300))
	envelope, code, raw := runOKFBundle(t, dir, "big", "", "", "", 100)
	message := requireOKFInvalidArgument(t, envelope, code, raw)
	if !strings.Contains(message, "incomplete") || strings.Contains(message, "no concept") {
		t.Fatalf("message = %q, want an incomplete-read message", message)
	}
}
