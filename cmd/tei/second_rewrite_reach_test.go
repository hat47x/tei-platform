package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The second change renames a Rule: the ID the first change added stops
// existing and a new one takes its place. The guide's step 1 tells the reader
// the answers are keyed by Rule ID, so after the rewrite they need a way to
// confirm the rename landed at the Source level, not only in the answers they
// re-read in step 3.
//
// `tei source-index` answers both halves: the old ID must not resolve, and the
// new one must point at the rewritten document's own Rule line. The
// expectations are read from the files the test writes, not from the command's
// output, and the test needs no database.
func TestASourceIndexSeesTheRewrittenRuleUnderItsNewID(t *testing.T) {
	binary := buildCLIForLifecycle(t)
	reference := filepath.Join("..", "..", "reference", "workspace")
	if _, err := os.Stat(filepath.Join(reference, "tei.workspace.yaml")); err != nil {
		t.Skipf("the reference Workspace is unavailable: %v", err)
	}
	const placed = "semantic/sales/unit-price.tei.md"
	const oldRule = "sales.order_line.unit_price_positive"
	const newRule = "sales.order_line.unit_price_non_negative"

	// The Workspace a reader holds after the first change: the reference copy
	// plus the Rule document and its registration.
	workspace := t.TempDir()
	if err := copyTree(reference, workspace); err != nil {
		t.Fatalf("copy the reference Workspace: %v", err)
	}
	placeRuleDocument(t, filepath.Join("..", "..", "testdata", "destination-order-change", "edit", "unit-price.tei.md"),
		filepath.Join(workspace, filepath.FromSlash(placed)))
	rewriteRegistration(t, filepath.Join(workspace, "applications", "order-entry", "application.tei"),
		"    uses validation sales.order_line.quantity_positive",
		"    uses validation sales.order_line.unit_price_positive", true)

	// Step 1 of the second change: the Rule document is replaced, the
	// registration names the new Rule, and the implementation the new Operator
	// needs is selected in the manifest. The test writes all three so its
	// Workspace is the one the guide produces, not an approximation of it.
	placeRuleDocument(t, filepath.Join("..", "..", "testdata", "destination-order-change", "edit", "rewrite-unit-price.tei.md"),
		filepath.Join(workspace, filepath.FromSlash(placed)))
	rewriteRegistration(t, filepath.Join(workspace, "applications", "order-entry", "application.tei"),
		"    uses validation sales.order_line.unit_price_positive",
		"    uses validation sales.order_line.unit_price_non_negative", false)
	settings := filepath.Join(workspace, "tei.workspace.yaml")
	settingsContent, err := os.ReadFile(settings)
	if err != nil {
		t.Fatalf("read %s: %v", settings, err)
	}
	selection := "  - operator: sales.non_negative\n    use: tei.number.non-negative\n"
	if err := os.WriteFile(settings, append([]byte(strings.TrimRight(string(settingsContent), "\n")+"\n"), []byte(selection)...), 0o600); err != nil {
		t.Fatalf("select the new Operator's implementation: %v", err)
	}

	rewritten, err := os.ReadFile(filepath.Join(workspace, filepath.FromSlash(placed)))
	if err != nil {
		t.Fatalf("read the rewritten Rule document: %v", err)
	}
	lines := strings.Split(string(rewritten), "\n")
	wantLine := -1
	for index, line := range lines {
		if strings.Contains(line, "rule "+newRule+":") {
			wantLine = index + 1
			break
		}
	}
	if wantLine < 1 {
		t.Fatalf("the rewritten Rule document does not open a Rule %s", newRule)
	}
	// The old ID must be gone from the document, or the test would not be
	// checking a rename.
	if strings.Contains(string(rewritten), oldRule) {
		t.Fatalf("the rewritten document still names %s", oldRule)
	}

	// The old ID no longer exists: the command refuses rather than reporting a
	// location that was just replaced.
	oldRun := runCLIProcessWithStreams(t, binary,
		"source-index", "-workspace", workspace,
		"-subject-kind", "semantic-validation", "-subject-id", oldRule)
	if oldRun.code == 0 {
		t.Fatalf("the renamed Rule's old ID still resolves: %s", oldRun.stdout)
	}
	var oldReport struct {
		OK    bool `json:"ok"`
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal([]byte(oldRun.stdout), &oldReport); err != nil {
		t.Fatalf("the refusal did not answer JSON: %v (%s)", err, oldRun.stdout)
	}
	if oldReport.OK {
		t.Fatalf("the refusal reports ok=true: %s", oldRun.stdout)
	}
	if oldReport.Error.Code != "SUBJECT_NOT_FOUND" {
		t.Fatalf("the refusal is %q, want SUBJECT_NOT_FOUND", oldReport.Error.Code)
	}
	if !strings.Contains(oldReport.Error.Message, oldRule) {
		t.Fatalf("the refusal does not name the Rule asked for: %q", oldReport.Error.Message)
	}

	// The new ID points at the line the rewritten document writes it on.
	newRun := runCLIProcessWithStreams(t, binary,
		"source-index", "-workspace", workspace,
		"-subject-kind", "semantic-validation", "-subject-id", newRule)
	if newRun.code != 0 {
		t.Fatalf("source-index failed for the rewritten Rule: code=%d stdout=%s stderr=%s",
			newRun.code, newRun.stdout, newRun.stderr)
	}
	var newReport struct {
		OK     bool `json:"ok"`
		Result struct {
			Artifacts []struct {
				Path string `json:"path"`
			} `json:"artifacts"`
			References []struct {
				ArtifactPath string `json:"artifactPath"`
				Range        struct {
					Start struct {
						Line int `json:"line"`
					} `json:"start"`
				} `json:"range"`
			} `json:"references"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(newRun.stdout), &newReport); err != nil {
		t.Fatalf("source-index did not answer JSON: %v (%s)", err, newRun.stdout)
	}
	if !newReport.OK {
		t.Fatalf("the rewritten Rule does not resolve: %s", newRun.stdout)
	}
	if len(newReport.Result.Artifacts) != 1 || newReport.Result.Artifacts[0].Path != placed {
		t.Fatalf("the rewritten Rule resolves to %v, want the single document %s", newReport.Result.Artifacts, placed)
	}
	if len(newReport.Result.References) != 1 {
		t.Fatalf("the rewritten Rule has %d references, want one", len(newReport.Result.References))
	}
	referenceHit := newReport.Result.References[0]
	if referenceHit.ArtifactPath != placed {
		t.Fatalf("the reference names %s, want %s", referenceHit.ArtifactPath, placed)
	}
	if referenceHit.Range.Start.Line != wantLine {
		t.Fatalf("source-index says line %d, the rewritten Rule opens on line %d of %s",
			referenceHit.Range.Start.Line, wantLine, placed)
	}
	if !strings.Contains(lines[wantLine-1], "rule "+newRule+":") {
		t.Fatalf("line %d of %s does not open the rewritten Rule: %q", wantLine, placed, lines[wantLine-1])
	}
}

// placeRuleDocument writes one Rule document from the repository's edit
// fixtures into the workspace.
func placeRuleDocument(t *testing.T, from, to string) {
	t.Helper()
	content, err := os.ReadFile(from)
	if err != nil {
		t.Fatalf("read %s: %v", from, err)
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		t.Fatalf("create %s: %v", filepath.Dir(to), err)
	}
	if err := os.WriteFile(to, content, 0o600); err != nil {
		t.Fatalf("write %s: %v", to, err)
	}
}

// rewriteRegistration replaces the one registration line the change rewrites,
// adding it after the anchor when adding is true.
func rewriteRegistration(t *testing.T, path, anchor, line string, add bool) {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	text := string(content)
	if strings.Count(text, anchor) != 1 {
		t.Fatalf("%s holds %d lines %q, want one", path, strings.Count(text, anchor), strings.TrimSpace(anchor))
	}
	var updated string
	if add {
		updated = strings.Replace(text, anchor, anchor+"\n"+line, 1)
	} else {
		updated = strings.Replace(text, anchor, line, 1)
	}
	if err := os.WriteFile(path, []byte(updated), 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}
