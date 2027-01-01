package ael

import "testing"

// Verify runs the declared commands in the checked root, so its report has to
// say which repository and read scope it judged. Its results are otherwise
// indistinguishable from a run against another tree.
func TestVerifyReportNamesTheModuleAndScopeItJudged(t *testing.T) {
	const module = "example.com/verify-target"
	root := writeModuleRepo(t, module, map[string]string{
		"svc/svc.go":      "package svc\n\nfunc Value() int { return 1 }\n",
		"svc/svc_test.go": "package svc\n\nimport \"testing\"\n\nfunc TestValue(t *testing.T) {\n\tif Value() != 1 {\n\t\tt.Fatal(\"value\")\n\t}\n}\n",
	})
	declaration := parseDeclaration(t, `{
	  "version": "tei.ael/v0",
	  "name": "fixture",
	  "module": "`+module+`",
	  "roots": ["."],
	  "components": [{"id": "svc", "layer": "base", "paths": ["svc"]}],
	  "dependencies": {"layers": [{"id": "base", "mayDependOn": []}]},
	  "verifications": [
	    {"id": "has-test", "kind": "test-presence", "package": "`+module+`/svc", "test": "TestValue"}
	  ]
	}`)
	report, err := Verify(declaration, "ael/fixture.json", "sha256:00", root, "")
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if report.Module != module {
		t.Fatalf("verify report module = %q, want %q", report.Module, module)
	}
	if report.Scope.Packages != 1 || len(report.Scope.Roots) != 1 || report.Scope.Roots[0] != "." {
		t.Fatalf("verify report scope = %+v, want the single scanned package under roots [\".\"]", report.Scope)
	}
	if report.Status != VerifyPassed {
		t.Fatalf("status = %q, want the declared test-presence condition to pass", report.Status)
	}
}
