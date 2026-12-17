package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func copyExampleForFirstEdit(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	source := filepath.Join(testRepositoryRoot(t), "examples", "dispatch-reasons")
	err := filepath.WalkDir(source, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return os.MkdirAll(filepath.Join(root, rel), 0o755)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(root, rel), data, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func TestIndexEditWorkflow(t *testing.T) {
	root := copyExampleForFirstEdit(t)
	untouched := map[string][]byte{}
	for _, name := range []string{"tei.workspace.yaml", "README.md", "semantic/dispatch/index.tei.md", "semantic/dispatch/shipment.tei"} {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}
		untouched[name] = data
	}

	// Follow the index's reading order rather than searching the entire tree.
	var trace bytes.Buffer
	code, err := projectIndexTraceCommand(&trace, root, "", "json", "dispatch.shipment", 0)
	if err != nil || code != 0 {
		t.Fatalf("trace code=%d err=%v body=%s", code, err, trace.String())
	}
	if !strings.Contains(trace.String(), `"path": "semantic/dispatch/hold-reason-rules.tei.md"`) {
		t.Fatalf("trace does not name the first rule entry:\n%s", trace.String())
	}

	rulePath := filepath.Join(root, "semantic", "dispatch", "hold-reason-rules.tei.md")
	original, err := os.ReadFile(rulePath)
	if err != nil {
		t.Fatal(err)
	}
	addition := "\n## 保留時の配送先\n\n```tei\nnamespace dispatch\n\n" +
		"rule dispatch.shipment.destination_required_if_held_on:\n" +
		"  dispatch.shipment.destination is required if dispatch.shipment.held_on\n```\n\n" +
		"<!-- tei: example of dispatch.shipment -->\n" +
		"| heldOn | holdReason | destination | dispatch.shipment.hold_reason_required | dispatch.shipment.destination_required_if_held_on |\n" +
		"| --- | --- | --- | --- | --- |\n" +
		"| 2026-04-02 | \"inspection\" | TOKYO | satisfied | satisfied |\n" +
		"| 2026-04-02 | \"inspection\" | | satisfied | not-satisfied |\n" +
		"| 2026-04-02 | | TOKYO | not-satisfied | satisfied |\n" +
		"| | | | satisfied | satisfied |\n" +
		"| 2026-04-02 | | | not-satisfied | not-satisfied |\n"
	candidate := string(original) + addition
	if err := os.WriteFile(rulePath, []byte(candidate), 0o644); err != nil {
		t.Fatal(err)
	}
	code, report := runRuleExampleValidate(t, root)
	if code != 0 || !report.OK || len(report.Diagnostics) != 0 {
		t.Fatalf("candidate code=%d report=%+v", code, report)
	}

	// Mutating the condition to holdReason must disagree on the row where the
	// shipment is held but both reason and destination are absent.
	wrong := strings.Replace(candidate,
		"dispatch.shipment.destination is required if dispatch.shipment.held_on",
		"dispatch.shipment.destination is required if dispatch.shipment.hold_reason", 1)
	if wrong == candidate {
		t.Fatal("condition mutation did not apply")
	}
	if err := os.WriteFile(rulePath, []byte(wrong), 0o644); err != nil {
		t.Fatal(err)
	}
	code, report = runRuleExampleValidate(t, root)
	if code == 0 || report.OK {
		t.Fatalf("wrong condition unexpectedly passed: code=%d report=%+v", code, report)
	}
	found := false
	for _, diagnostic := range report.Diagnostics {
		if diagnostic.Diagnostic.Code == "RULE_EXAMPLE_MISMATCH" {
			found = true
		}
	}
	if !found {
		t.Fatalf("diagnostics=%+v, want RULE_EXAMPLE_MISMATCH", report.Diagnostics)
	}

	for name, expected := range untouched {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(data, expected) {
			t.Fatalf("out-of-scope file changed: %s", name)
		}
	}
}
