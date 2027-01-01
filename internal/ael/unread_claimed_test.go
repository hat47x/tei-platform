package ael

import "testing"

// A nested module inside a component path that the declaration does not opt
// into is exactly the gap between "clean" and "read": the declaration claims the
// tree, the scan skips it as another build unit. The check must say so as a
// warning, not stay silent.
func TestUnreadNestedModuleInsideAComponentPathIsReported(t *testing.T) {
	root := writeRepo(t, map[string]string{
		"app/app.go":          "package app\n",
		"plugin/extra/go.mod": "module example.com/extra\n\ngo 1.26.0\n",
		"plugin/extra/lib.go": "package extra\n\nfunc Value() int { return 1 }\n",
	})
	declaration := parseDeclaration(t, `{
	  "version": "tei.ael/v0",
	  "name": "fixture",
	  "roots": ["."],
	  "components": [
	    {"id": "app", "layer": "base", "paths": ["app"]},
	    {"id": "plugin", "layer": "base", "paths": ["plugin"]}
	  ],
	  "dependencies": {"layers": [{"id": "base", "mayDependOn": []}]}
	}`)
	graph, err := Scan(root, declaration)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	report := Check(declaration, "ael/fixture.json", "sha256:00", graph)
	got := findingsWithCode(report, "AEL_NESTED_MODULE_NOT_SCANNED")
	if len(got) != 1 {
		t.Fatalf("unread claimed tree findings = %+v, want one warning for plugin/extra", report.Findings)
	}
	if got[0].Severity != SeverityWarning || got[0].File != "plugin/extra" || got[0].Component != "plugin" {
		t.Fatalf("finding = %+v, want a warning naming plugin/extra and component plugin", got[0])
	}
	if report.Status != "warnings" || report.Summary.Errors != 0 {
		t.Fatalf("status = %q errors = %d, want warnings with no error", report.Status, report.Summary.Errors)
	}

	// Opting the tree in removes the warning: the scan now reads it.
	opted := parseDeclaration(t, `{
	  "version": "tei.ael/v0",
	  "name": "fixture",
	  "nestedModules": ["plugin/extra"],
	  "roots": ["."],
	  "components": [
	    {"id": "app", "layer": "base", "paths": ["app"]},
	    {"id": "plugin", "layer": "base", "paths": ["plugin"]}
	  ],
	  "dependencies": {"layers": [{"id": "base", "mayDependOn": []}]}
	}`)
	graph, err = Scan(root, opted)
	if err != nil {
		t.Fatalf("scan with the opt-in: %v", err)
	}
	report = Check(opted, "ael/fixture.json", "sha256:00", graph)
	if got := findingsWithCode(report, "AEL_NESTED_MODULE_NOT_SCANNED"); len(got) != 0 {
		t.Fatalf("a declared nested module still reported as unread: %+v", got)
	}
	if report.Status != "clean" {
		t.Fatalf("status = %q, want clean once the tree is read", report.Status)
	}
}

// A nested module outside every component path is not a claim anyone made; it is
// already outside the architecture, so this warning must not add noise for it.
func TestUnreadNestedModuleOutsideComponentPathsIsNotReported(t *testing.T) {
	root := writeRepo(t, map[string]string{
		"app/app.go":          "package app\n",
		"vendor/extra/go.mod": "module example.com/extra\n\ngo 1.26.0\n",
		"vendor/extra/lib.go": "package extra\n\nfunc Value() int { return 1 }\n",
	})
	declaration := parseDeclaration(t, `{
	  "version": "tei.ael/v0",
	  "name": "fixture",
	  "roots": ["."],
	  "components": [{"id": "app", "layer": "base", "paths": ["app"]}],
	  "dependencies": {"layers": [{"id": "base", "mayDependOn": []}]}
	}`)
	graph, err := Scan(root, declaration)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	report := Check(declaration, "ael/fixture.json", "sha256:00", graph)
	if got := findingsWithCode(report, "AEL_NESTED_MODULE_NOT_SCANNED"); len(got) != 0 {
		t.Fatalf("an unclaimed tree was reported as unread: %+v", got)
	}
	if report.Status != "clean" {
		t.Fatalf("status = %q, want clean", report.Status)
	}
}
