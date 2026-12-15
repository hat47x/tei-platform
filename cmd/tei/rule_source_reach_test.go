package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A first-time user reads a Rule's answer ("sales.order_line.quantity_positive
// not-satisfied") and wants the sentence that produced it. Before this test,
// `tei source-index` was covered for a Data, a Query and other subjects, but not
// for a Rule: nothing established that the command names the Rule's own file
// and line. The guide's first change now sends the reader to that command, so
// the claim it makes is fixed here.
//
// The expectations are written from the reference Workspace: the artifact path
// and the line are read from the Source file, not copied from the command's
// output.
func TestASourceIndexNamesTheFileAndLineOfARule(t *testing.T) {
	binary := buildCLIForLifecycle(t)
	workspace := filepath.Join("..", "..", "reference", "workspace")
	const rulePath = "semantic/sales/validation.tei"
	const ruleID = "sales.order_line.quantity_positive"

	// The Workspace states the Rule; read the line it is written on before
	// asking the command anything.
	raw, err := os.ReadFile(filepath.Join(workspace, rulePath))
	if err != nil {
		t.Skipf("the reference Workspace is unavailable: %v", err)
	}
	lines := strings.Split(string(raw), "\n")
	wantLine := -1
	for index, line := range lines {
		if strings.Contains(line, ruleID) {
			wantLine = index + 1
			break
		}
	}
	if wantLine < 1 {
		t.Fatalf("%s does not name %s, so the test cannot say where it is", rulePath, ruleID)
	}

	run := runCLIProcessWithStreams(t, binary,
		"source-index", "-workspace", workspace,
		"-subject-kind", "semantic-validation", "-subject-id", ruleID)
	if run.code != 0 {
		t.Fatalf("source-index failed: code=%d stdout=%s stderr=%s", run.code, run.stdout, run.stderr)
	}
	var report struct {
		OK     bool   `json:"ok"`
		Mode   string `json:"mode"`
		Result struct {
			Subject struct {
				Kind string `json:"kind"`
				ID   string `json:"id"`
			} `json:"subject"`
			Artifacts []struct {
				Path string `json:"path"`
			} `json:"artifacts"`
			References []struct {
				ArtifactPath string `json:"artifactPath"`
				Range        struct {
					Start struct {
						Line   int `json:"line"`
						Column int `json:"column"`
					} `json:"start"`
				} `json:"range"`
			} `json:"references"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(run.stdout), &report); err != nil {
		t.Fatalf("source-index did not answer JSON: %v (%s)", err, run.stdout)
	}
	if !report.OK || report.Mode != "subject" {
		t.Fatalf("source-index did not answer a subject: ok=%t mode=%q", report.OK, report.Mode)
	}
	if report.Result.Subject.Kind != "semantic-validation" || report.Result.Subject.ID != ruleID {
		t.Fatalf("the report is about %s %s, not the Rule asked for", report.Result.Subject.Kind, report.Result.Subject.ID)
	}
	// One artifact: a Rule written in one document. A second artifact would
	// mean the ID is answered in more than one place, which the reader must
	// see rather than have silently resolved.
	if len(report.Result.Artifacts) != 1 || report.Result.Artifacts[0].Path != rulePath {
		t.Fatalf("the Rule resolves to %v, want the single document %s", report.Result.Artifacts, rulePath)
	}
	if len(report.Result.References) != 1 {
		t.Fatalf("the Rule has %d references, want one: %+v", len(report.Result.References), report.Result.References)
	}
	reference := report.Result.References[0]
	if reference.ArtifactPath != rulePath {
		t.Fatalf("the reference names %s, want %s", reference.ArtifactPath, rulePath)
	}
	// The line the command gives is the line the Rule is written on: a reader
	// who opens the file there reads the sentence the answer came from.
	if reference.Range.Start.Line != wantLine {
		t.Fatalf("source-index says line %d, the Rule is written on line %d of %s",
			reference.Range.Start.Line, wantLine, rulePath)
	}
	if !strings.Contains(lines[wantLine-1], ruleID) {
		t.Fatalf("line %d of %s does not name the Rule: %q", wantLine, rulePath, lines[wantLine-1])
	}
}
