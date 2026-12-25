package architecturecheck

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The repository answers "may this package import that one?" in two places:
// AEL's declaration (ael/tei.ael.json, checked by internal/ael) and this
// package's production-import boundary rules. They cannot share code — AEL's
// layer rule keeps `tooling` from depending on the `architecture-checker`
// component, and only cmd/tei imports tei/internal/ael — so the declaration
// data is the coordination point. This test evaluates the declaration's
// production-import policy itself and compares it with this package's
// classification on the same synthetic edges.
//
// It adds no boundary rule. It stops one existing rule from being restated
// with a different answer in the second mechanism.

type aelLayerPolicy struct {
	ID          string   `json:"id"`
	MayDependOn []string `json:"mayDependOn"`
}

type aelComponentPolicy struct {
	ID      string   `json:"id"`
	Layer   string   `json:"layer"`
	Paths   []string `json:"paths"`
	Exclude []string `json:"exclude"`
}

type aelEdgePolicy struct {
	From string `json:"from"`
	To   string `json:"to"`
}

type aelConstraintPolicy struct {
	ID           string `json:"id"`
	Kind         string `json:"kind"`
	Import       string `json:"import"`
	ImportPrefix bool   `json:"importPrefix"`
	IncludeTests *bool  `json:"includeTests"`
	IncludeMain  bool   `json:"includeMainPackages"`
	IncludeGen   bool   `json:"includeGenerated"`
	Scope        struct {
		Components []string `json:"components"`
	} `json:"scope"`
}

type aelDeclarationPolicy struct {
	Components   []aelComponentPolicy `json:"components"`
	Dependencies struct {
		Layers       []aelLayerPolicy `json:"layers"`
		AllowedEdges []aelEdgePolicy  `json:"allowedEdges"`
	} `json:"dependencies"`
	Constraints []aelConstraintPolicy `json:"constraints"`
}

func readAELDeclarationPolicy(t *testing.T, root string) aelDeclarationPolicy {
	t.Helper()
	body, err := os.ReadFile(filepath.Join(root, "ael", "tei.ael.json"))
	if err != nil {
		t.Fatalf("read the AEL declaration: %v", err)
	}
	var declaration aelDeclarationPolicy
	if err := json.Unmarshal(body, &declaration); err != nil {
		t.Fatalf("parse the AEL declaration: %v", err)
	}
	if len(declaration.Components) == 0 || len(declaration.Dependencies.Layers) == 0 {
		t.Fatal("AEL declaration has no components or layers; this comparison would be vacuous")
	}
	return declaration
}

// componentFor resolves the component that owns a directory, honouring the
// declaration's exclude list. It fails closed: an unowned directory is an
// error, not a skipped row, because a skipped row is a comparison that
// silently proves nothing.
func (d aelDeclarationPolicy) componentFor(t *testing.T, dir string) aelComponentPolicy {
	t.Helper()
	var found *aelComponentPolicy
	matches := 0
	for index := range d.Components {
		component := d.Components[index]
		owned := false
		for _, declared := range component.Paths {
			if dir == declared || strings.HasPrefix(dir, declared+"/") {
				owned = true
				break
			}
		}
		if !owned {
			continue
		}
		for _, excluded := range component.Exclude {
			if dir == excluded || strings.HasPrefix(dir, excluded+"/") {
				owned = false
				break
			}
		}
		if owned {
			found = &d.Components[index]
			matches++
		}
	}
	if matches == 0 {
		t.Fatalf("declaration has no component owning %q", dir)
	}
	if matches > 1 {
		t.Fatalf("declaration has %d components owning %q; ownership must be unambiguous", matches, dir)
	}
	return *found
}

func (d aelDeclarationPolicy) layerFor(t *testing.T, id string) aelLayerPolicy {
	t.Helper()
	for _, layer := range d.Dependencies.Layers {
		if layer.ID == id {
			return layer
		}
	}
	t.Fatalf("declaration names layer %q, which it does not define", id)
	return aelLayerPolicy{}
}

func (d aelDeclarationPolicy) allowsLayer(layer aelLayerPolicy, target string) bool {
	for _, allowed := range layer.MayDependOn {
		if allowed == target {
			return true
		}
	}
	return false
}

func (d aelDeclarationPolicy) allowsEdge(from, to string) bool {
	for _, edge := range d.Dependencies.AllowedEdges {
		if edge.From == from && edge.To == to {
			return true
		}
	}
	return false
}

func (c aelConstraintPolicy) matches(path string) bool {
	if c.ImportPrefix {
		return path == c.Import || strings.HasPrefix(path, c.Import+"/")
	}
	return path == c.Import
}

func (c aelConstraintPolicy) scopesComponent(id string) bool {
	for _, scoped := range c.Scope.Components {
		if scoped == id {
			return true
		}
	}
	return false
}

// aelProductionPermits answers the declaration's question for one production
// import. The dependency rule and the constraint rules are independent findings
// in internal/ael: an allowed edge clears the layer-order finding, and a
// forbidden-import constraint that scopes the source component still denies the
// import. A production import is permitted only when neither fires. The target
// is resolved after stripping the module prefix, because components own
// directories while imports carry the module path.
func (d aelDeclarationPolicy) aelProductionPermits(t *testing.T, module, sourceDir, importPath string) bool {
	t.Helper()
	from := d.componentFor(t, sourceDir)
	toDir := strings.TrimPrefix(importPath, module+"/")
	to := d.componentFor(t, toDir)

	dependencyPermitted := from.ID == to.ID ||
		d.allowsEdge(from.ID, to.ID) ||
		d.allowsLayer(d.layerFor(t, from.Layer), to.Layer)

	constraintDenied := false
	for _, constraint := range d.Constraints {
		if constraint.Kind != "forbidden-import" || !constraint.scopesComponent(from.ID) {
			continue
		}
		// includeTests only decides whether *_test.go files are also checked.
		// A production file is neither a test nor excluded by the other scope
		// flags, so every matching constraint denies it either way.
		if constraint.matches(importPath) {
			constraintDenied = true
			break
		}
	}
	return dependencyPermitted && !constraintDenied
}

// architectureForbids is the repository's actual answer for one production
// import: two independent classifiers run, boundaryViolation for the internal
// tree and coreBoundaryViolation for the module-root core tree. A row is
// forbidden when either one fires, so a regression in the core classifier
// cannot hide behind the other.
func architectureForbids(edge importEdge, module string) bool {
	return boundaryViolation(edge, module) != "" || coreBoundaryViolation(edge, module) != ""
}

// TestAELAndArchitectureCheckAgreeOnProductionImports compares the two
// mechanisms on the same edges. Each row states the expected answer independently
// of both implementations, then asserts that this package's classifiers and the
// declaration's policy both produce it. A one-sided policy change fails the row.
//
// The rows model a production file that is not generated and not in package main.
// That is the scope the constraints' includeGenerated and includeMainPackages
// flags gate, and internal/ael honours them; a generated archive or a main
// package needs its own rows before this comparison covers it.
func TestAELAndArchitectureCheckAgreeOnProductionImports(t *testing.T) {
	root := filepath.Join("..", "..")
	declaration := readAELDeclarationPolicy(t, root)
	module, err := readModulePath(root)
	if err != nil {
		t.Fatalf("read the module path: %v", err)
	}

	for _, tc := range []struct {
		name         string
		source       string
		imported     string
		architecture bool // this package forbids the production import
		ael          bool // the declaration forbids the production import
	}{
		{"core cannot reach a product package", "core/generation", module + "/internal/plugin", true, true},
		{"core cannot reach the binary", "core/generation", module + "/cmd/tei", true, true},
		{"core cannot reach a plugin package", "core/generation", module + "/plugins/reference-order-quote", true, true},
		{"core may reach itself", "core/generation", module + "/core/effect", false, false},
		{"internal cannot reach the binary", "internal/composition", module + "/cmd/tei", true, true},
		{"internal cannot reach tooling", "internal/semantic", module + "/tools/diagnostics", true, true},
		{"internal production cannot reach the reference tree", "internal/workspace", module + "/reference/tei-md-graph-reader", true, true},
		{"internal production cannot reach the examples tree", "internal/workspace", module + "/examples/process-plugin", true, true},
		{"internal may reach core", "internal/semantic", module + "/core", false, false},
		{"internal groups are not judged by this shared rule", "internal/plugin", module + "/internal/core", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			edge := importEdge{source: tc.source, path: tc.imported, file: tc.source + "/probe.go"}
			if got := architectureForbids(edge, module); got != tc.architecture {
				t.Errorf("%s: architecture-check forbids=%v, want %v", tc.name, got, tc.architecture)
			}
			if got := !declaration.aelProductionPermits(t, module, tc.source, tc.imported); got != tc.ael {
				t.Errorf("%s: AEL declaration forbids=%v, want %v; the two mechanisms answer the same question and must not disagree", tc.name, got, tc.ael)
			}
		})
	}
}

// TestAELKeepsTheReferenceWitnessTestScoped pins the other half of the
// agreement. The witness is legal because two declaration pieces coexist: the
// component-level domain->reference allowed edge, which this package's boundary
// rules do not share, and a forbidden-import constraint that defaults to
// checking tests as well. Only an explicit includeTests=false keeps the test
// witness legal while still denying the production import. Dropping either piece
// breaks the witness, so both are asserted.
func TestAELKeepsTheReferenceWitnessTestScoped(t *testing.T) {
	root := filepath.Join("..", "..")
	declaration := readAELDeclarationPolicy(t, root)

	witnessEdge := false
	for _, edge := range declaration.Dependencies.AllowedEdges {
		if edge.From == "domain" && edge.To == "reference" {
			witnessEdge = true
		}
	}
	if !witnessEdge {
		t.Fatalf("the domain->reference allowed edge is gone; the test witness internal/workspace/tei_md_selected_source_pressure_test.go would now be a forbidden production dependency")
	}

	for _, want := range []string{"tei/reference", "tei/examples"} {
		found := false
		for _, constraint := range declaration.Constraints {
			if constraint.Kind != "forbidden-import" || !constraint.matches(want) {
				continue
			}
			if constraint.IncludeTests == nil || *constraint.IncludeTests {
				t.Fatalf("constraint %q no longer excludes test files from the %q ban; a test-only witness would start failing", constraint.ID, want)
			}
			found = true
		}
		if !found {
			t.Fatalf("the declaration has no forbidden-import constraint covering %q; the production answer for that tree would diverge from architecture-check", want)
		}
	}
}

// TestAELAgreementGuardFailsClosed keeps the comparison from degrading into
// skipped rows: an unowned source or target must be an error. It uses the real
// declaration, so a component that stops owning a path is caught here rather
// than silently dropping rows above.
func TestAELAgreementGuardFailsClosed(t *testing.T) {
	root := filepath.Join("..", "..")
	declaration := readAELDeclarationPolicy(t, root)
	module, err := readModulePath(root)
	if err != nil {
		t.Fatalf("read the module path: %v", err)
	}
	for _, dir := range []string{"core/generation", "internal/semantic", "plugins/reference-order-quote", "tools/repository-architecture-check", "cmd/tei"} {
		declaration.componentFor(t, dir)
	}
	_ = declaration.aelProductionPermits(t, module, "core/generation", module+"/core/effect")
}
