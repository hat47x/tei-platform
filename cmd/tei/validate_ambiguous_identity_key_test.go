package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A Data with two candidate keys, neither the physical primary key, derives no
// row operation; `tei validate -workspace` must say so in text and in JSON
// (#8563).
func TestValidateWorkspaceReportsAnAmbiguousIdentityKey(t *testing.T) {
	root := filepath.Join(t.TempDir(), "ws")
	if err := copyTree(filepath.Join("..", "..", "reference", "model-driven-pattern", "workspace"), root); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "semantic", "school", "student.tei")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	source := replaceOnce(t, strings.ReplaceAll(string(raw), "\r\n", "\n"),
		"    candidate-key StudentKey {\n        field school.student.student_id\n    }\n",
		"    candidate-key StudentByName {\n        field school.student.full_name\n    }\n"+
			"    candidate-key StudentByScore {\n        field school.student.score\n    }\n")
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}

	code, report := runRuleExampleValidate(t, root)
	found := false
	for _, d := range report.Diagnostics {
		found = found || (d.Diagnostic.Code == "AMBIGUOUS_IDENTITY_KEY" && strings.Contains(d.Diagnostic.Message, "school.student"))
	}
	if !found {
		t.Fatalf("json: no AMBIGUOUS_IDENTITY_KEY in %+v (code=%d)", report.Diagnostics, code)
	}

	var text bytes.Buffer
	if _, err := validateWorkspace(&text, root); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text.String(), "warning\tAMBIGUOUS_IDENTITY_KEY\t") {
		t.Fatalf("text output lacks the warning:\n%s", &text)
	}
}
