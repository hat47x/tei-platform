package conformance

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCasePassRequiresAnObservedSuccess(t *testing.T) {
	for _, tc := range []struct {
		name     string
		statuses []string
		want     bool
	}{
		{"empty", nil, false},
		{"all inapplicable", []string{StatusNotApplicable, StatusNotApplicable}, false},
		{"one success", []string{StatusPass}, true},
		{"success with inapplicable", []string{StatusPass, StatusNotApplicable}, true},
		{"failure with success", []string{StatusFail, StatusPass}, false},
		{"not run with success", []string{StatusNotRun, StatusPass}, false},
		{"unknown with success", []string{"unknown", StatusPass}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checks := make(map[string]CheckResult)
			for i, status := range tc.statuses {
				checks[string(rune('a'+i))] = CheckResult{Status: status}
			}
			if got := checksPassed(checks); got != tc.want {
				t.Fatalf("checksPassed(%v) = %v, want %v", tc.statuses, got, tc.want)
			}
		})
	}
}

// Expose only Adapter, not the optional IncrementalGenerator method.
type nonIncrementalProbe struct{ Adapter }

func TestRunDirDoesNotCertifyAnEntirelyInapplicableCase(t *testing.T) {
	for _, tc := range []struct {
		name   string
		checks string
		want   bool
	}{
		{"incremental only", `["incremental"]`, false},
		{"incremental and diagnostics", `["incremental","diagnostics"]`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			dir := filepath.Join(root, "case")
			if err := os.Mkdir(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			for name, content := range map[string]string{
				"case.json":         `{"schema":"tei.codegen.conformance-case/draft.1","generator":"snapshot-probe","checks":` + tc.checks + `}`,
				"design.json":       "design",
				"examples.json":     `{"schema":"tei.codegen.conformance-examples/draft.1","rows":[]}`,
				"diagnostics.jsonl": "",
			} {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			adapter := nonIncrementalProbe{Adapter: snapshotProbeAdapter{
				generate: func([]byte) (Output, error) { return Output{}, nil },
			}}
			report, err := RunDir(root, adapter)
			if err != nil {
				t.Fatal(err)
			}
			if len(report.Cases) != 1 || report.Pass != tc.want || report.Cases[0].Pass != tc.want {
				t.Fatalf("report = %+v, want pass %v", report, tc.want)
			}
			if got := report.Cases[0].Checks[CheckIncremental]; got.Status != StatusNotApplicable {
				t.Fatalf("incremental = %+v, want not-applicable", got)
			}
			if tc.want && report.Cases[0].Checks[CheckDiagnostics].Status != StatusPass {
				t.Fatalf("diagnostics did not pass: %+v", report)
			}
		})
	}
}
