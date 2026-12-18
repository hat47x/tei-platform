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
// package's production-import boundary rules. They overlap on the coarse
// component edges and cannot share code: AEL's own layer rule forbids `tools`
// from importing `internal/ael`, so this package may not call the checker
// library. That leaves policy data as the only coordination point, so this test
// compares the two policies where they answer the same question and fails when
// they drift apart.
//
// This does not add a boundary rule. It keeps one existing rule from being
// restated differently in a second mechanism.

type aelLayerPolicy struct {
	ID          string   `json:"id"`
	MayDependOn []string `json:"mayDependOn"`
}

type aelComponentPolicy struct {
	ID    string   `json:"id"`
	Layer string   `json:"layer"`
	Paths []string `json:"paths"`
}

type aelEdgePolicy struct {
	From   string `json:"from"`
	To     string `json:"to"`
	Reason string `json:"reason"`
}

type aelConstraintPolicy struct {
	ID           string `json:"id"`
	Kind         string `json:"kind"`
	Import       string `json:"import"`
	IncludeTests *bool  `json:"includeTests"`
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

func componentOwningPath(declaration aelDeclarationPolicy, path string) (aelComponentPolicy, bool) {
	for _, component := range declaration.Components {
		for _, owned := range component.Paths {
			if owned == path {
				return component, true
			}
		}
	}
	return aelComponentPolicy{}, false
}

func layerPolicy(declaration aelDeclarationPolicy, id string) (aelLayerPolicy, bool) {
	for _, layer := range declaration.Dependencies.Layers {
		if layer.ID == id {
			return layer, true
		}
	}
	return aelLayerPolicy{}, false
}

func allowsLayer(layer aelLayerPolicy, target string) bool {
	for _, allowed := range layer.MayDependOn {
		if allowed == target {
			return true
		}
	}
	return false
}

func layerOfDeclaredComponent(declaration aelDeclarationPolicy, id string) (string, bool) {
	for _, component := range declaration.Components {
		if component.ID == id {
			return component.Layer, true
		}
	}
	return "", false
}

// TestAELAgreesWithTheCoarseProductionBoundaries is the coordination guard for
// the overlap with this package's boundaryViolation rules. Each case names the
// edge this package forbids and the AEL declaration shape that has to keep
// forbidding it. A change to either policy alone breaks this test, which is the
// point: the two mechanisms must move together.
func TestAELAgreesWithTheCoarseProductionBoundaries(t *testing.T) {
	root := filepath.Join("..", "..")
	declaration := readAELDeclarationPolicy(t, root)

	// boundaryViolation/CoreProductionDependencyBoundaries: the module-root core
	// tree may import only itself, so the component owning "core" must sit on a
	// layer that may depend on nothing else.
	coreComponent, ok := componentOwningPath(declaration, "core")
	if !ok {
		t.Fatal("AEL declares no component owning the module-root core/ tree")
	}
	coreLayer, ok := layerPolicy(declaration, coreComponent.Layer)
	if !ok {
		t.Fatalf("AEL component %q names layer %q, which the declaration does not define", coreComponent.ID, coreComponent.Layer)
	}
	if len(coreLayer.MayDependOn) != 0 {
		t.Fatalf("AEL layer %q now lets module-root core/ depend on %v; this package's core boundary forbids any such import",
			coreLayer.ID, coreLayer.MayDependOn)
	}

	// boundaryViolation: internal sources may not import executable, reference,
	// example or tooling trees. AEL expresses that by keeping those layers out
	// of the layer that owns "internal".
	domainComponent, ok := componentOwningPath(declaration, "internal")
	if !ok {
		t.Fatal("AEL declares no component owning the internal/ tree")
	}
	domainLayer, ok := layerPolicy(declaration, domainComponent.Layer)
	if !ok {
		t.Fatalf("AEL component %q names layer %q, which the declaration does not define", domainComponent.ID, domainComponent.Layer)
	}
	for _, forbidden := range []string{"cmd", "tools", "examples", "reference"} {
		other, declared := layerOfDeclaredComponent(declaration, forbidden)
		if !declared {
			continue
		}
		if allowsLayer(domainLayer, other) {
			t.Fatalf("AEL layer %q now lets the internal/ tree depend on layer %q (%s); this package's boundary rules forbid that production import",
				domainLayer.ID, other, forbidden)
		}
	}

	// ProductionImports excludes *_test.go. AEL may permit the domain->
	// reference edge only because a constraint keeps that allowance out of non
	// test files; if the constraint loses its explicit includeTests=false, the
	// two mechanisms stop agreeing on production sources.
	testScoped := false
	for _, constraint := range declaration.Constraints {
		if constraint.Kind != "forbidden-import" {
			continue
		}
		if !strings.HasPrefix(constraint.Import, "tei/reference") {
			continue
		}
		if constraint.IncludeTests != nil && !*constraint.IncludeTests {
			testScoped = true
		}
	}
	if !testScoped {
		t.Fatal("AEL no longer keeps the reference import out of non-test files with an explicit includeTests=false; this package's production scan would judge a different source set")
	}
}
