package conformance

import (
	"os"
	"path/filepath"
	"testing"
)

func TestExecutionDiagnosticOrder(t *testing.T) {
	examples := Examples{Rows: []Example{{Name: "one", Expect: map[string]string{"z": "yes", "a": "yes"}}}}
	for _, tc := range []struct {
		name    string
		answers map[string]string
		want    CheckResult
	}{
		{"both wrong", map[string]string{"a": "no", "z": "no"}, CheckResult{Status: StatusFail, Detail: `row "one": a answered "no", expected "yes"`}},
		{"first missing", map[string]string{"z": "no"}, CheckResult{Status: StatusFail, Detail: `row "one" printed no answer for a`}},
		{"second wrong", map[string]string{"a": "yes", "z": "no"}, CheckResult{Status: StatusFail, Detail: `row "one": z answered "no", expected "yes"`}},
		{"both correct", map[string]string{"a": "yes", "z": "yes"}, CheckResult{Status: StatusPass}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			adapter := exampleMutationAdapter{execute: func(Examples) []ExampleAnswers {
				return []ExampleAnswers{{Name: "one", Answers: tc.answers}}
			}}
			seen := map[CheckResult]int{}
			for i := 0; i < 256; i++ {
				seen[checkExecution(adapter, nil, Output{}, nil, examples)]++
			}
			if len(seen) != 1 || seen[tc.want] != 256 {
				t.Fatalf("diagnostics = %v, want only %+v", seen, tc.want)
			}
		})
	}
}

func TestIsolationDiagnosticReproducible(t *testing.T) {
	dir := t.TempDir()
	file := CaseFile{Design: "design.json", Examples: "examples.json", Diagnostics: "diagnostics.jsonl", Expected: "expected"}
	for _, name := range []string{"case.json", file.Design, file.Examples, file.Diagnostics} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("original"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	before, err := snapshotInputs(dir, file)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{file.Design, file.Examples} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("changed"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	seen := map[string]int{}
	for i := 0; i < 256; i++ {
		got := checkIsolation(dir, file, before, nil)
		if got.Status != StatusFail {
			t.Fatalf("not rejected: %+v", got)
		}
		seen[got.Detail]++
	}
	t.Logf("observed diagnostics: %v", seen)
	if len(seen) != 1 || seen["design.json changed during the generation"] != 256 {
		t.Fatalf("expected reproducible first diagnostic; got %v", seen)
	}
}
