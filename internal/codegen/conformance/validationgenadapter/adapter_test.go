package validationgenadapter_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"tei/internal/codegen/conformance"
	"tei/internal/codegen/conformance/validationgenadapter"
)

// casesRoot is the repository's validationgen case tree.
func casesRoot(t *testing.T) string {
	t.Helper()
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate the test source")
	}
	return filepath.Join(filepath.Dir(thisFile), "..", "..", "..", "..", "conformance", "validationgen", "cases")
}

// TestValidationGenCasesPass runs the first applied generator's cases.
//
// The expected output and the example answers are stated by the case files;
// the test does not read them back from the generator to decide them true.
func TestValidationGenCasesPass(t *testing.T) {
	report, err := conformance.RunDir(casesRoot(t), validationgenadapter.Adapter{})
	if err != nil {
		t.Fatalf("run the cases: %v", err)
	}
	if len(report.Cases) != 3 {
		t.Fatalf("ran %d cases, want 3: %s", len(report.Cases), describe(report))
	}
	if !report.Pass {
		t.Fatalf("the validationgen cases did not pass:\n%s", describe(report))
	}
	for _, one := range report.Cases {
		for check, result := range one.Checks {
			if result.Status != conformance.StatusPass {
				t.Fatalf("%s reports %s=%s: %s", one.Dir, check, result.Status, result.Detail)
			}
		}
	}
}

// TestTheKitDetectsAMismatch is the negative control: a case whose expected
// bytes differ from the generator's output must be reported as a failure, not
// silently absorbed.
func TestTheKitDetectsAMismatch(t *testing.T) {
	source := filepath.Join(casesRoot(t), "001-positive-decimal")
	root := t.TempDir()
	dest := filepath.Join(root, "001-positive-decimal")
	if err := os.CopyFS(dest, os.DirFS(source)); err != nil {
		t.Fatal(err)
	}
	expected := filepath.Join(dest, "expected", "result.go"+conformance.ExpectedSuffix)
	raw, err := os.ReadFile(expected)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(expected, append(raw, []byte("// the case's expected bytes were changed\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	report, err := conformance.RunDir(root, validationgenadapter.Adapter{})
	if err != nil {
		t.Fatalf("run the case: %v", err)
	}
	if report.Pass {
		t.Fatalf("a changed expectation was reported as a pass:\n%s", describe(report))
	}
	if len(report.Cases) != 1 {
		t.Fatalf("ran %d cases, want 1", len(report.Cases))
	}
	output := report.Cases[0].Checks[conformance.CheckOutput]
	if output.Status != conformance.StatusFail {
		t.Fatalf("output check=%+v, want fail", output)
	}
	if !strings.Contains(output.Detail, "result.go") {
		t.Fatalf("the mismatch does not name the changed file: %s", output.Detail)
	}
	if report.Cases[0].Checks[conformance.CheckDeterminism].Status != conformance.StatusPass {
		t.Fatalf("determinism should still pass for a changed expectation: %+v", report.Cases[0].Checks)
	}
}

// TestTheKitReportsTheMissingIncrementalMode declares the incremental check on
// a generator without that capability: it must be not-applicable and the case
// still passes, rather than being reported as a pass of an incremental run.
func TestTheKitReportsTheMissingIncrementalMode(t *testing.T) {
	source := filepath.Join(casesRoot(t), "001-positive-decimal")
	root := t.TempDir()
	dest := filepath.Join(root, "001-positive-decimal")
	if err := os.CopyFS(dest, os.DirFS(source)); err != nil {
		t.Fatal(err)
	}
	casePath := filepath.Join(dest, "case.json")
	raw, err := os.ReadFile(casePath)
	if err != nil {
		t.Fatal(err)
	}
	var file map[string]any
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	file["checks"] = []string{"output", "incremental"}
	next, err := json.Marshal(file)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(casePath, next, 0o644); err != nil {
		t.Fatal(err)
	}
	report, err := conformance.RunDir(root, validationgenadapter.Adapter{})
	if err != nil {
		t.Fatalf("run the case: %v", err)
	}
	if !report.Pass {
		t.Fatalf("a not-applicable incremental check failed the case:\n%s", describe(report))
	}
	check := report.Cases[0].Checks[conformance.CheckIncremental]
	if check.Status != conformance.StatusNotApplicable {
		t.Fatalf("incremental check=%+v, want not-applicable", check)
	}
	if check.Detail == "" {
		t.Fatal("the not-applicable result states no reason")
	}
}

// describe renders a report for a failure message.
func describe(report conformance.Report) string {
	raw, _ := json.MarshalIndent(report, "", "  ")
	return string(raw)
}

// The kit's vocabulary is one list: a check a case may ask for and a status a
// check may report are both named here, so a case file and a report cannot
// drift into different spellings.
func TestTheKitNamesEveryCheckAndStatus(t *testing.T) {
	want := []string{
		conformance.CheckDiagnostics,
		conformance.CheckOutput,
		conformance.CheckExecution,
		conformance.CheckDeterminism,
		conformance.CheckFormatting,
		conformance.CheckIncremental,
		conformance.CheckIsolation,
	}
	if len(want) != len(conformance.Checks) {
		t.Fatalf("the kit names %d checks, the test names %d", len(conformance.Checks), len(want))
	}
	for _, name := range want {
		if name == "" {
			t.Fatal("a check name is empty")
		}
		found := false
		for _, listed := range conformance.Checks {
			if listed == name {
				found = true
			}
		}
		if !found {
			t.Fatalf("check %q is not listed in conformance.Checks", name)
		}
	}
	for _, status := range []string{conformance.StatusPass, conformance.StatusFail, conformance.StatusNotApplicable, conformance.StatusNotRun} {
		if status == "" {
			t.Fatal("a status is empty")
		}
	}
	if conformance.CodeGeneratorRefused == "" {
		t.Fatal("the generator-refusal diagnostic code is empty")
	}
}
