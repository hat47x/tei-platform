package ael

import "testing"

// TEI's declaration states the product->tooling ban twice: the layer order
// (domain mayDependOn core) forbids it, and the constraint
// product-does-not-depend-on-development-tools names it again. That overlap is
// deliberate defence: an edit that widened a layer would otherwise reopen the
// tools to product code with no second statement to disagree with it.
//
// The cost is visible to a reader: one forbidden import produces two findings
// on the same file and line. This test fixes both directions so neither rule
// can be deleted as "redundant" without the other one silently disappearing:
// each rule alone still reports, and together they report twice.
func TestOverlappingToolingBanReportsUnderEachRule(t *testing.T) {
	root := writeRepo(t, map[string]string{
		"core/core.go":        "package core\n",
		"domain/domain.go":    "package domain\n",
		"domain/use_tools.go": "package domain\n\nimport _ \"tei/tools\"\n",
		"tools/tools.go":      "package tools\n",
	})
	declaration := parseDeclaration(t, `{
	  "version": "tei.ael/v0",
	  "name": "fixture",
	  "roots": ["."],
	  "components": [
	    {"id": "core", "layer": "core", "paths": ["core"]},
	    {"id": "domain", "layer": "domain", "paths": ["domain"]},
	    {"id": "tools", "layer": "tooling", "paths": ["tools"]}
	  ],
	  "dependencies": {
	    "layers": [
	      {"id": "core", "mayDependOn": []},
	      {"id": "domain", "mayDependOn": ["core"]},
	      {"id": "tooling", "mayDependOn": ["core", "domain"]}
	    ]
	  },
	  "constraints": [
	    {"id": "product-does-not-depend-on-development-tools", "kind": "forbidden-import",
	     "scope": {"components": ["core", "domain"]}, "import": "tei/tools", "importPrefix": true,
	     "reason": "development tools are not product dependencies"}
	  ]
	}`)
	graph, err := Scan(root, declaration)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	report := Check(declaration, "ael/fixture.json", "sha256:00", graph)
	if len(findingsWithCode(report, "AEL_FORBIDDEN_DEPENDENCY")) != 1 {
		t.Fatalf("want the layer finding, got %+v", report.Findings)
	}
	if len(findingsWithCode(report, "AEL_FORBIDDEN_IMPORT")) != 1 {
		t.Fatalf("want the constraint finding, got %+v", report.Findings)
	}
	if report.Summary.Errors != 2 {
		t.Fatalf("errors = %d, want both rules to report the same import", report.Summary.Errors)
	}

	// Each rule alone must still catch the import, so "the other rule covers
	// this" is never a reason to delete one of them.
	withoutConstraint := parseDeclaration(t, `{
	  "version": "tei.ael/v0",
	  "name": "fixture",
	  "roots": ["."],
	  "components": [
	    {"id": "core", "layer": "core", "paths": ["core"]},
	    {"id": "domain", "layer": "domain", "paths": ["domain"]},
	    {"id": "tools", "layer": "tooling", "paths": ["tools"]}
	  ],
	  "dependencies": {
	    "layers": [
	      {"id": "core", "mayDependOn": []},
	      {"id": "domain", "mayDependOn": ["core"]},
	      {"id": "tooling", "mayDependOn": ["core", "domain"]}
	    ]
	  }
	}`)
	graph, err = Scan(root, withoutConstraint)
	if err != nil {
		t.Fatalf("scan without the constraint: %v", err)
	}
	report = Check(withoutConstraint, "ael/fixture.json", "sha256:00", graph)
	if len(findingsWithCode(report, "AEL_FORBIDDEN_DEPENDENCY")) != 1 || report.Summary.Errors != 1 {
		t.Fatalf("the layer rule alone stopped catching the import: %+v", report.Findings)
	}

	// A widened layer plus the constraint must still refuse: that is the
	// resilience the overlap buys.
	wideLayer := parseDeclaration(t, `{
	  "version": "tei.ael/v0",
	  "name": "fixture",
	  "roots": ["."],
	  "components": [
	    {"id": "core", "layer": "core", "paths": ["core"]},
	    {"id": "domain", "layer": "domain", "paths": ["domain"]},
	    {"id": "tools", "layer": "tooling", "paths": ["tools"]}
	  ],
	  "dependencies": {
	    "layers": [
	      {"id": "core", "mayDependOn": []},
	      {"id": "domain", "mayDependOn": ["core", "tooling"]},
	      {"id": "tooling", "mayDependOn": ["core", "domain"]}
	    ]
	  },
	  "constraints": [
	    {"id": "product-does-not-depend-on-development-tools", "kind": "forbidden-import",
	     "scope": {"components": ["core", "domain"]}, "import": "tei/tools", "importPrefix": true,
	     "reason": "development tools are not product dependencies"}
	  ]
	}`)
	graph, err = Scan(root, wideLayer)
	if err != nil {
		t.Fatalf("scan with a widened layer: %v", err)
	}
	report = Check(wideLayer, "ael/fixture.json", "sha256:00", graph)
	if len(findingsWithCode(report, "AEL_FORBIDDEN_DEPENDENCY")) != 0 {
		t.Fatalf("the widened layer still reported a layer finding: %+v", report.Findings)
	}
	if len(findingsWithCode(report, "AEL_FORBIDDEN_IMPORT")) != 1 || report.Summary.Errors != 1 {
		t.Fatalf("the constraint did not survive a widened layer: %+v", report.Findings)
	}
}
