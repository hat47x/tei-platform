package main

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/operations"
)

// TestOperationsSurfaceShowsInjectedStandardFunctions fixes that the product
// surface reports the operations a standard business component injects, beside
// the application's own operations. The expectation is computed from the
// example's own declarations, so the example can gain components without the
// test naming a count that goes stale.
func TestOperationsSurfaceShowsInjectedStandardFunctions(t *testing.T) {
	root := filepath.Join("..", "..", "examples", "standard-component-composition")
	surface, err := operations.SurfaceWorkspaceWithStandardComponents(root, "case_workbench")
	if err != nil {
		t.Fatalf("deriving the surface failed: %v", err)
	}
	injected := map[string]operations.Operation{}
	for _, operation := range surface.Operations {
		if operation.Origin == operations.OriginStandardComponent {
			if _, duplicate := injected[operation.ID]; duplicate {
				t.Fatalf("operation %s appears twice", operation.ID)
			}
			injected[operation.ID] = operation
		}
	}
	if len(injected) == 0 {
		t.Fatal("no standard function became an operation of the application")
	}
	// The example binds tei.std.login, tei.std.organization and whichever
	// components other work adds; their functions become operations of
	// case_workbench.
	for _, want := range []string{"auth.current_subject", "auth.login", "org.assign"} {
		operation, ok := injected[want]
		if !ok {
			t.Fatalf("standard function %s is not an operation of the application", want)
		}
		if operation.Kind != "standard-function" {
			t.Fatalf("%s kind=%s", want, operation.Kind)
		}
		if operation.Target != "tei.std.login" && operation.Target != "tei.std.organization" {
			t.Fatalf("%s target=%s, want the component it came from", want, operation.Target)
		}
		if operation.Autonomy != "human-gated" {
			t.Fatalf("%s autonomy=%s, want human-gated", want, operation.Autonomy)
		}
	}
	if surface.Summary.Injected != len(injected) {
		t.Fatalf("summary.Injected=%d, counted %d", surface.Summary.Injected, len(injected))
	}
}

// TestStandardComponentOriginIsSeparateFromDerived fixes that a reader can
// tell an injected operation from a derived CRUD operation and a declared
// Pattern without a second lookup.
func TestStandardComponentOriginIsSeparateFromDerived(t *testing.T) {
	root := filepath.Join("..", "..", "examples", "standard-components")
	surface, err := operations.SurfaceWorkspaceWithStandardComponents(root, "")
	if err != nil {
		t.Fatalf("deriving the surface failed: %v", err)
	}
	origins := map[string]int{}
	for _, operation := range surface.Operations {
		origins[operation.Origin]++
	}
	if origins[operations.OriginStandardComponent] == 0 {
		t.Fatalf("origins=%v, want the injected example to carry the standard-component origin", origins)
	}
	// The authority limits state the boundary in the response itself.
	found := false
	for _, limit := range surface.AuthorityLimits {
		if strings.Contains(limit, "standard-component-operations-are-injected-declarations-not-runtime-grants") {
			found = true
		}
	}
	if !found {
		t.Fatalf("authorityLimits=%v", surface.AuthorityLimits)
	}
	// The example declares one application for two bindings; both login
	// functions are injected for each.
	if origins[operations.OriginStandardComponent] != 4 {
		t.Fatalf("standard-component operations=%d, want the login functions of both applications", origins[operations.OriginStandardComponent])
	}
}

// TestReferenceWorkspaceSurfaceIsUnchangedByStandardComponents fixes that the
// shipped reference workspace, which declares no standard components, produces
// exactly the same surface as before.
func TestReferenceWorkspaceSurfaceIsUnchangedByStandardComponents(t *testing.T) {
	root := filepath.Join("..", "..", "reference", "workspace")
	withComponents, err := operations.SurfaceWorkspaceWithStandardComponents(root, "")
	if err != nil {
		t.Fatalf("deriving the surface failed: %v", err)
	}
	plain, err := operations.SurfaceWorkspace(root, "")
	if err != nil {
		t.Fatalf("deriving the plain surface failed: %v", err)
	}
	encodedWith, err := json.Marshal(withComponents)
	if err != nil {
		t.Fatal(err)
	}
	encodedPlain, err := json.Marshal(plain)
	if err != nil {
		t.Fatal(err)
	}
	if string(encodedWith) != string(encodedPlain) {
		t.Fatal("a workspace without standard components produced a different surface")
	}
}
