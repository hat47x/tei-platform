package ael

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestScanCoversTheWholeTreeWhenRootsNameTheRepositoryRoot fixes the coverage
// guarantee: with roots ["."] the scan reads every Go package the tree holds,
// including trees the product does not own, so the component rule — not a
// remembered list of roots — is what says nothing is left out.
func TestScanCoversTheWholeTreeWhenRootsNameTheRepositoryRoot(t *testing.T) {
	root := writeRepo(t, map[string]string{
		"internal/product/product.go": "package product\n",
		"reference/probe/probe.go":    "package probe\n\nimport \"tei/internal/product\"\n\nvar _ = product.X\n",
	})
	document := parseDeclaration(t, `{
	  "version": "tei.ael/v0",
	  "name": "fixture",
	  "roots": ["."],
	  "components": [
	    {"id": "product", "layer": "product", "paths": ["internal"]},
	    {"id": "reference", "layer": "reference", "paths": ["reference"]}
	  ],
	  "dependencies": {
	    "layers": [
	      {"id": "product", "mayDependOn": []},
	      {"id": "reference", "mayDependOn": ["product"]}
	    ]
	  }
	}`)
	graph, err := Scan(root, document)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	if len(graph.Packages) != 2 {
		t.Fatalf("scanned packages = %d (%v), want both internal/product and reference/probe", len(graph.Packages), graph.Packages)
	}
	report := Check(document, "ael/fixture.json", "sha256:00", graph)
	if report.Summary.Packages != 2 || len(report.Findings) != 0 {
		t.Fatalf("report = %+v, want both packages owned and no findings", report)
	}

	// The same repository declared with a narrower root must not pretend the
	// unowned tree is fine: it is unowned, which is an error, not an omission
	// the report hides.
	narrow := parseDeclaration(t, `{
	  "version": "tei.ael/v0",
	  "name": "fixture",
	  "roots": ["internal"],
	  "components": [
	    {"id": "product", "layer": "product", "paths": ["internal"]},
	    {"id": "reference", "layer": "reference", "paths": ["reference"]}
	  ],
	  "dependencies": {
	    "layers": [
	      {"id": "product", "mayDependOn": []},
	      {"id": "reference", "mayDependOn": ["product"]}
	    ]
	  }
	}`)
	graph, err = Scan(root, narrow)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	report = Check(narrow, "ael/fixture.json", "sha256:00", graph)
	if got := findingsWithCode(report, "AEL_COMPONENT_EMPTY"); len(got) != 1 {
		t.Fatalf("empty-component findings = %+v, want the reference component to report that it owns nothing", got)
	}
}

// TestAllowedEdgesPermitAnActualProductionImport proves the allowance is used
// by a scanned production file, not just accepted as an unused declaration.
func TestAllowedEdgesPermitAnActualProductionImport(t *testing.T) {
	root := writeRepo(t, map[string]string{
		"product/product.go":     "package product\n",
		"witness/witness.go":     "package witness\n\nfunc Value() int { return 1 }\n",
		"product/use_witness.go": "package product\n\nimport \"tei/witness\"\n\nvar _ = witness.Value\n",
	})
	declaration := parseDeclaration(t, `{
	  "version": "tei.ael/v0",
	  "name": "fixture",
	  "roots": ["."],
	  "components": [
	    {"id": "product", "layer": "low", "paths": ["product"]},
	    {"id": "witness", "layer": "high", "paths": ["witness"]}
	  ],
	  "dependencies": {
	    "layers": [
	      {"id": "low", "mayDependOn": []},
	      {"id": "high", "mayDependOn": []}
	    ],
	    "allowedEdges": [{"from": "product", "to": "witness", "reason": "production witness"}]
	  }
	}`)
	graph, err := Scan(root, declaration)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	report := Check(declaration, "ael/fixture.json", "sha256:00", graph)
	if got := findingsWithCode(report, "AEL_FORBIDDEN_DEPENDENCY"); len(got) != 0 {
		t.Fatalf("allowed production import was rejected: %+v", got)
	}
	if report.Summary.Packages != 2 || report.Status != "clean" {
		t.Fatalf("report = %+v, want clean report for both owned packages", report)
	}

	// Negative control: the same scanned import must be rejected when its
	// explicit allowance is removed.
	blocked := *declaration
	blocked.Dependencies.AllowedEdges = nil
	refused := Check(&blocked, "ael/fixture.json", "sha256:00", graph)
	violations := findingsWithCode(refused, "AEL_FORBIDDEN_DEPENDENCY")
	if len(violations) != 1 || violations[0].File != "product/use_witness.go" || violations[0].Line != 3 {
		t.Fatalf("negative control findings = %+v, want the concrete production import", violations)
	}
}

// TestAllowedEdgesPermitOneNamedPairAcrossLayers holds the narrow escape
// hatch: a layer order that forbids a pair can still allow one component pair,
// and the pair stays narrow rather than widening the layer.
func TestAllowedEdgesPermitOneNamedPairAcrossLayers(t *testing.T) {
	root := writeRepo(t, map[string]string{
		"product/product.go": "package product\n",
		"witness/witness.go": "package witness\n\nfunc Value() int { return 1 }\n",
		"other/other.go":     "package other\n\nimport \"tei/witness\"\n\nvar _ = witness.Value\n",
		"allowed/allowed.go": "package allowed\n\nimport \"tei/witness\"\n\nvar _ = witness.Value\n",
		"blocked/blocked.go": "package blocked\n\nimport \"tei/witness\"\n\nvar _ = witness.Value\n",
	})
	document := parseDeclaration(t, `{
	  "version": "tei.ael/v0",
	  "name": "fixture",
	  "roots": ["."],
	  "components": [
	    {"id": "allowed", "layer": "low", "paths": ["allowed"]},
	    {"id": "blocked", "layer": "low", "paths": ["blocked"]},
	    {"id": "other", "layer": "low", "paths": ["other"]},
	    {"id": "witness", "layer": "high", "paths": ["witness"]}
	  ],
	  "dependencies": {
	    "layers": [
	      {"id": "low", "mayDependOn": []},
	      {"id": "high", "mayDependOn": []}
	    ],
	    "allowedEdges": [{"from": "allowed", "to": "witness", "reason": "narrow pair"}]
	  }
	}`)
	graph, err := Scan(root, document)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	report := Check(document, "ael/fixture.json", "sha256:00", graph)
	got := findingsWithCode(report, "AEL_FORBIDDEN_DEPENDENCY")
	if len(got) != 2 {
		t.Fatalf("forbidden dependencies = %+v, want exactly blocked and other", got)
	}
	for _, finding := range got {
		if finding.File != "blocked/blocked.go" && finding.File != "other/other.go" {
			t.Fatalf("unexpected forbidden dependency at %s", finding.File)
		}
	}
	for _, run := range report.Findings {
		if run.File == "allowed/allowed.go" {
			t.Fatalf("the declared allowed pair was reported as forbidden: %+v", run)
		}
	}
}

// TestConstraintTestInclusionDefaultDependsOnKind fixes the two different
// defaults: an import constraint is about a library a consumer compiles, so it
// reads the tests' imports; a symbol constraint is about an authoring decision,
// so tests decide nothing.
func TestConstraintTestInclusionDefaultDependsOnKind(t *testing.T) {
	importConstraint := Constraint{ID: "no-tools", Kind: "forbidden-import", Import: "tei/tools"}
	if !importConstraint.includesTests() {
		t.Fatal("forbidden-import includes tests by default; a test import still compiles into the package test binary")
	}
	symbolConstraint := Constraint{ID: "no-exit", Kind: "forbidden-symbol", Symbol: "os.Exit"}
	if symbolConstraint.includesTests() {
		t.Fatal("forbidden-symbol excludes tests by default; a test does not decide the library's behaviour")
	}
	explicit := false
	optOut := Constraint{ID: "no-tools-lib", Kind: "forbidden-import", Import: "tei/tools", IncludeTests: &explicit}
	if optOut.includesTests() {
		t.Fatal("an explicit includeTests=false was ignored")
	}
}

// TestConstraintIncludeTestsFalseIgnoresTheTestFile proves the opt-out end to
// end: the same forbidden import is reported in the library file and not in the
// test file.
func TestConstraintIncludeTestsFalseIgnoresTheTestFile(t *testing.T) {
	root := writeRepo(t, map[string]string{
		"pkg/pkg.go":      "package pkg\n\nimport \"tei/tools\"\n\nvar _ = tools.X\n",
		"pkg/pkg_test.go": "package pkg\n\nimport \"tei/tools\"\n\nvar _ = tools.X\n",
	})
	base := `{
	  "version": "tei.ael/v0",
	  "name": "fixture",
	  "components": [{"id": "pkg-component", "layer": "base", "paths": ["pkg"]}],
	  "dependencies": {"layers": [{"id": "base", "mayDependOn": []}]},
	  "constraints": [%s]
	}`
	strict := parseDeclaration(t, strings.Replace(base, "%s",
		`{"id": "no-tools", "kind": "forbidden-import", "import": "tei/tools"}`, 1))
	graph, err := Scan(root, strict)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	report := Check(strict, "ael/fixture.json", "sha256:00", graph)
	if got := findingsWithCode(report, "AEL_FORBIDDEN_IMPORT"); len(got) != 2 {
		t.Fatalf("strict findings = %+v, want both the library and the test file", got)
	}

	libraryOnly := parseDeclaration(t, strings.Replace(base, "%s",
		`{"id": "no-tools", "kind": "forbidden-import", "import": "tei/tools", "includeTests": false}`, 1))
	graph, err = Scan(root, libraryOnly)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	report = Check(libraryOnly, "ael/fixture.json", "sha256:00", graph)
	got := findingsWithCode(report, "AEL_FORBIDDEN_IMPORT")
	if len(got) != 1 || got[0].File != "pkg/pkg.go" {
		t.Fatalf("library-only findings = %+v, want only pkg/pkg.go", got)
	}
}

// TestScanSkipsANestedModuleInADevTree keeps the nested-module rule working
// when the declaration scanned the whole tree: a directory with its own go.mod
// is another build unit, not a package of this module.
func TestScanSkipsANestedModuleInADevTree(t *testing.T) {
	root := writeRepo(t, map[string]string{
		"reference/probe/probe.go": "package probe\n",
		"nested/go.mod":            "module example.com/nested\n\ngo 1.26.0\n",
		"nested/nested.go":         "package nested\n",
	})
	document := parseDeclaration(t, `{
	  "version": "tei.ael/v0",
	  "name": "fixture",
	  "roots": ["."],
	  "components": [
	    {"id": "reference", "layer": "reference", "paths": ["reference"]}
	  ],
	  "dependencies": {"layers": [{"id": "reference", "mayDependOn": []}]}
	}`)
	graph, err := Scan(root, document)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	for _, pkg := range graph.Packages {
		if pkg.Dir == "nested" {
			t.Fatalf("scan read a nested module's package: %s", pkg.Dir)
		}
	}
	if len(graph.Scope.NestedModules) != 1 || graph.Scope.NestedModules[0] != "nested" {
		t.Fatalf("nested modules = %v, want [nested] declared so the omission is visible", graph.Scope.NestedModules)
	}
}

// TestParseAcceptsAllowedEdgesWithAReason keeps the reason-bearing edge shape:
// a reader of the declaration sees why the layer order could not express it.
func TestParseAcceptsAllowedEdgesWithAReason(t *testing.T) {
	document, err := Parse([]byte(`{
	  "version": "tei.ael/v0",
	  "name": "fixture",
	  "components": [
	    {"id": "from", "layer": "low", "paths": ["from"]},
	    {"id": "to", "layer": "high", "paths": ["to"]}
	  ],
	  "dependencies": {
	    "layers": [
	      {"id": "low", "mayDependOn": []},
	      {"id": "high", "mayDependOn": []}
	    ],
	    "allowedEdges": [{"from": "from", "to": "to", "reason": "narrow pair"}]
	  }
	}`))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(document.Dependencies.AllowedEdges) != 1 {
		t.Fatalf("allowed edges = %+v, want one", document.Dependencies.AllowedEdges)
	}
	if document.Dependencies.AllowedEdges[0].Reason != "narrow pair" {
		t.Fatalf("edge reason = %q, want narrow pair", document.Dependencies.AllowedEdges[0].Reason)
	}
}

// TestParseRejectsAnEdgeWithoutBothEnds keeps a half-written edge from
// reading as an allowance for a component that does not exist.
func TestParseRejectsAnEdgeWithoutBothEnds(t *testing.T) {
	if _, err := Parse([]byte(`{
	  "version": "tei.ael/v0",
	  "name": "fixture",
	  "components": [{"id": "from", "layer": "low", "paths": ["from"]}],
	  "dependencies": {
	    "layers": [{"id": "low", "mayDependOn": []}],
	    "allowedEdges": [{"from": "from", "to": "undeclared"}]
	  }
	}`)); err == nil {
		t.Fatal("an edge naming an undeclared component was accepted")
	}
}

// TestConventionFindingsNameTheirComponent keeps the warning filterable: a
// package read of the JSON report needs to know which component a convention
// finding came from without re-deriving it from the path.
func TestConventionFindingsNameTheirComponent(t *testing.T) {
	root := writeRepo(t, map[string]string{
		"undocumented/pkg.go": "package undocumented\n",
	})
	document := parseDeclaration(t, `{
	  "version": "tei.ael/v0",
	  "name": "fixture",
	  "components": [{"id": "documented", "layer": "base", "paths": ["undocumented"]}],
	  "dependencies": {"layers": [{"id": "base", "mayDependOn": []}]},
	  "conventions": [
	    {"id": "package-documentation", "kind": "package-documentation", "scope": {"components": ["documented"]}},
	    {"id": "test-file-presence", "kind": "test-file-presence", "scope": {"components": ["documented"]}}
	  ]
	}`)
	graph, err := Scan(root, document)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	report := Check(document, "ael/fixture.json", "sha256:00", graph)
	for _, code := range []string{"AEL_PACKAGE_DOC_MISSING", "AEL_TEST_FILE_MISSING"} {
		got := findingsWithCode(report, code)
		if len(got) != 1 {
			t.Fatalf("%s findings = %+v, want exactly one", code, got)
		}
		if got[0].Component != "documented" {
			t.Fatalf("%s finding component = %q, want documented", code, got[0].Component)
		}
	}
}

// TestScanReportsTheRootTreeItRead confirms the scope line names the root the
// declaration asked for, so a report from roots ["."] is distinguishable from
// one produced by a narrower root set.
func TestScanReportsTheRootTreeItRead(t *testing.T) {
	root := writeRepo(t, map[string]string{"pkg/pkg.go": "package pkg\n"})
	document := parseDeclaration(t, `{
	  "version": "tei.ael/v0",
	  "name": "fixture",
	  "roots": ["."],
	  "components": [{"id": "pkg-component", "layer": "base", "paths": ["pkg"]}],
	  "dependencies": {"layers": [{"id": "base", "mayDependOn": []}]}
	}`)
	graph, err := Scan(root, document)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	if len(graph.Scope.Roots) != 1 || graph.Scope.Roots[0] != "." {
		t.Fatalf("scope roots = %v, want [.]", graph.Scope.Roots)
	}
	if _, err := os.Stat(filepath.Join(root, "pkg", "pkg.go")); err != nil {
		t.Fatalf("fixture is not readable: %v", err)
	}
}
