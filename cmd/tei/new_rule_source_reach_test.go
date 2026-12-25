package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// After the first change places its Rule document, the reader's question
// changes from "where is the Rule I read?" to "where did the Rule I just wrote
// land?". The guide answers both with the same command. This test fixes the
// second answer: the command must reach the document the reader placed, at the
// line the Rule is written on, inside a Workspace the test builds by copying the
// reference and adding the guide's own edit file.
//
// The expectation is read from the placed file: the line is found by scanning
// it, not by copying the command's output.
func TestASourceIndexReachesTheRuleTheReaderJustAdded(t *testing.T) {
	binary := buildCLIForLifecycle(t)
	referenceWorkspace := filepath.Join("..", "..", "reference", "workspace")
	if _, err := os.Stat(filepath.Join(referenceWorkspace, "tei.workspace.yaml")); err != nil {
		t.Skipf("the reference Workspace is unavailable: %v", err)
	}
	const placed = "semantic/sales/unit-price.tei.md"
	const ruleID = "sales.order_line.unit_price_positive"

	// The Workspace the reader has after the guide's step 3: the reference copy
	// plus the Rule document the guide tells them to place.
	workspace := t.TempDir()
	if err := copyTree(referenceWorkspace, workspace); err != nil {
		t.Fatalf("copy the reference Workspace: %v", err)
	}
	edit, err := os.ReadFile(filepath.Join("..", "..", "testdata", "destination-order-change", "edit", "unit-price.tei.md"))
	if err != nil {
		t.Fatalf("read the guide's edit document: %v", err)
	}
	if err := os.WriteFile(filepath.Join(workspace, filepath.FromSlash(placed)), edit, 0o600); err != nil {
		t.Fatalf("place the Rule document: %v", err)
	}

	lines := strings.Split(string(edit), "\n")
	wantLine := -1
	for index, line := range lines {
		if strings.Contains(line, "rule "+ruleID+":") {
			wantLine = index + 1
			break
		}
	}
	if wantLine < 1 {
		t.Fatalf("the guide's edit document does not open a Rule %s", ruleID)
	}

	run := runCLIProcessWithStreams(t, binary,
		"source-index", "-workspace", workspace,
		"-subject-kind", "semantic-validation", "-subject-id", ruleID)
	if run.code != 0 {
		t.Fatalf("source-index failed: code=%d stdout=%s stderr=%s", run.code, run.stdout, run.stderr)
	}
	var report struct {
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
	if err := json.Unmarshal([]byte(run.stdout), &report); err != nil {
		t.Fatalf("source-index did not answer JSON: %v (%s)", err, run.stdout)
	}
	if !report.OK {
		t.Fatalf("source-index did not answer the placed Rule: %s", run.stdout)
	}
	if len(report.Result.Artifacts) != 1 || report.Result.Artifacts[0].Path != placed {
		t.Fatalf("the placed Rule resolves to %v, want the one document %s", report.Result.Artifacts, placed)
	}
	if len(report.Result.References) != 1 {
		t.Fatalf("the placed Rule has %d references, want one", len(report.Result.References))
	}
	reference := report.Result.References[0]
	if reference.ArtifactPath != placed {
		t.Fatalf("the reference names %s, want %s", reference.ArtifactPath, placed)
	}
	if reference.Range.Start.Line != wantLine {
		t.Fatalf("source-index says line %d, the reader's Rule opens on line %d of %s",
			reference.Range.Start.Line, wantLine, placed)
	}
	// The line must be the Rule's own line, so the returned position is the
	// sentence and not merely a location inside the right file.
	if !strings.Contains(lines[wantLine-1], "rule "+ruleID+":") {
		t.Fatalf("line %d of %s does not open the Rule: %q", wantLine, placed, lines[wantLine-1])
	}
}
