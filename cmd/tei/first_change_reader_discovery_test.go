package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// declaredReader is one entry of `tei target-readers`.
type declaredReader struct {
	ID       string `json:"id"`
	Query    string `json:"query"`
	Database string `json:"database"`
	Provider string `json:"provider"`
	Inputs   []struct {
		Input     string `json:"input"`
		Parameter string `json:"parameter"`
		Nullable  bool   `json:"nullable"`
	} `json:"inputs"`
	Attributes []string `json:"attributes"`
}

// The first change's step 5 asks the reader to pass a long `-reader` ID. That ID
// is not derivable from the guide's text alone; the Workspace declares it. The
// guide therefore sends the reader to `tei target-readers` before the command.
//
// This test fixes the claim the guide makes: the ID the guide passes is one the
// command lists, the listed ID takes `order_id` (the input the read step uses),
// and it fills the Attributes the two selected Rules read. The expectations are
// read from the command's declaration output and from the guide's text; the ID
// itself is not hard-coded here.
func TestTheFirstChangeNamesAReaderTheWorkspaceDeclares(t *testing.T) {
	binary := buildCLIForLifecycle(t)
	workspace := filepath.Join("..", "..", "reference", "workspace")
	if _, err := os.Stat(filepath.Join(workspace, "tei.workspace.yaml")); err != nil {
		t.Skipf("the reference Workspace is unavailable: %v", err)
	}

	// The `-reader` value the guide tells the reader to pass. The guide may
	// restate it, so every value it passes is collected and checked.
	guide, err := os.ReadFile(filepath.Join("..", "..", "docs", "first-change.md"))
	if err != nil {
		t.Fatalf("read the guide: %v", err)
	}
	matches := regexp.MustCompile(`-reader\s+(\S+)`).FindAllStringSubmatch(string(guide), -1)
	if len(matches) == 0 {
		t.Fatal("the guide no longer passes a -reader value, so this test cannot check the one it names")
	}
	guideReaderIDs := map[string]bool{}
	for _, match := range matches {
		if id := strings.Trim(strings.TrimSpace(match[1]), `"'\`); id != "" {
			guideReaderIDs[id] = true
		}
	}

	run := runCLIProcessWithStreams(t, binary, "target-readers", "-workspace", workspace)
	if run.code != 0 {
		t.Fatalf("target-readers failed: code=%d stdout=%s stderr=%s", run.code, run.stdout, run.stderr)
	}
	var report struct {
		OK     bool   `json:"ok"`
		Mode   string `json:"mode"`
		Result struct {
			Readers []declaredReader `json:"readers"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(run.stdout), &report); err != nil {
		t.Fatalf("target-readers did not answer JSON: %v (%s)", err, run.stdout)
	}
	if !report.OK || report.Mode != "declared" {
		t.Fatalf("target-readers did not answer a declared list: ok=%t mode=%q", report.OK, report.Mode)
	}
	if len(report.Result.Readers) < 2 {
		t.Fatalf("the reference Workspace declares %d reader(s); the guide's choice between readers is only checked when more than one is declared",
			len(report.Result.Readers))
	}

	byID := map[string]declaredReader{}
	for _, reader := range report.Result.Readers {
		byID[reader.ID] = reader
	}
	for id := range guideReaderIDs {
		if _, declared := byID[id]; !declared {
			t.Fatalf("the guide passes -reader %s, which the Workspace does not declare; declared: %v",
				id, report.Result.Readers)
		}
	}

	// The reader the read step uses takes `order_id`, and it fills the two
	// Attributes the two Rules read. A reader that filled neither could still
	// generate an app, but every answer would be undecided.
	for id := range guideReaderIDs {
		reader := byID[id]
		inputs := map[string]bool{}
		for _, input := range reader.Inputs {
			inputs[input.Input] = true
		}
		if !inputs["order_id"] {
			t.Fatalf("the guide's reader %s takes %v, but step 2 reads with -input order_id", id, reader.Inputs)
		}
		attributes := map[string]bool{}
		for _, attribute := range reader.Attributes {
			attributes[attribute] = true
		}
		for _, ruleAttribute := range []string{"sales.order_line.quantity", "sales.order_line.unit_price"} {
			if !attributes[ruleAttribute] {
				t.Fatalf("the guide's reader %s does not fill %s, which a selected Rule reads", id, ruleAttribute)
			}
		}
		if reader.Database == "" || reader.Query == "" || reader.Provider == "" {
			t.Fatalf("the guide's reader %s does not state its database, query and provider: %+v", id, reader)
		}
	}

	// The list must be a list: a second reader with different inputs is declared
	// too, so "the ID appears in the output" is not true for every string.
	distinctInputs := map[string]bool{}
	for _, reader := range report.Result.Readers {
		key := ""
		for _, input := range reader.Inputs {
			key += input.Input + "\n"
		}
		distinctInputs[key] = true
	}
	if len(distinctInputs) < 2 {
		t.Fatalf("every declared reader takes the same inputs (%v), so the reference Workspace would not exercise the choice", distinctInputs)
	}
}
