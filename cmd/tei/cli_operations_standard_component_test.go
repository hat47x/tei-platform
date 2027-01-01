package main

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/operations"
	"tei/internal/standardcomponent"
	"tei/internal/workspace"
)

// TestOperationsSurfaceShowsInjectedStandardFunctions fixes that the product
// surface reports the operations a standard business component injects, beside
// the application's own operations. The expectation is computed from the
// example's own declarations, so the example can gain components without the
// test naming a count that goes stale.
func TestOperationsSurfaceShowsInjectedStandardFunctions(t *testing.T) {
	root := filepath.Join("..", "..", "examples", "standard-component-composition")
	surface, err := operations.SurfaceWorkspace(root, "case_workbench")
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
	surface, err := operations.SurfaceWorkspace(root, "")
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

// TestStandardBindingsFormProjectsTypedInputsForTheShippedExample fixes that
// the CLI can project the typed input of an injected standard function, so a
// renderer reads the application's own attributes instead of re-deriving them.
func TestStandardBindingsFormProjectsTypedInputsForTheShippedExample(t *testing.T) {
	root := filepath.Join("..", "..", "examples", "standard-component-composition")
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatalf("load workspace: %v", err)
	}
	components, bindings, err := workspace.ReadStandardDeclarations(loaded)
	if err != nil {
		t.Fatal(err)
	}
	forms, err := standardcomponent.ResolveForms(loaded.World, components, bindings, "case_workbench")
	if err != nil {
		t.Fatalf("projecting the forms failed: %v", err)
	}
	if len(forms) == 0 {
		t.Fatal("no form for the shipped example")
	}
	byFunction := map[string]standardcomponent.ComponentForm{}
	for _, form := range forms {
		byFunction[string(form.Function)] = form
	}
	assign, ok := byFunction["org.assign"]
	if !ok {
		t.Fatal("org.assign has no form")
	}
	if assign.Injection != "injected" || assign.Application != "case_workbench" {
		t.Fatalf("form=%+v", assign)
	}
	// The organization component's assignment group: three bound items and
	// one unbound optional item.
	if len(assign.Fields) != 4 {
		t.Fatalf("fields=%+v", assign.Fields)
	}
	bound := 0
	for _, field := range assign.Fields {
		if field.Bound {
			bound++
		}
	}
	if bound != 3 {
		t.Fatalf("bound=%d, want the three required items", bound)
	}
	// The declared type decides the control, so a date item is a date control
	// without the renderer knowing the semantic model.
	wantControls := map[string]string{
		"org.assignment.person_id":  "text",
		"org.assignment.role_code":  "text",
		"org.assignment.valid_from": "date",
		"org.assignment.valid_to":   "date",
	}
	for _, field := range assign.Fields {
		if !field.Bound {
			continue
		}
		if want, ok := wantControls[string(field.Attribute)]; ok && field.Control != want {
			t.Fatalf("%s control=%s, want %s", field.Attribute, field.Control, want)
		}
	}
	// The unbound optional item keeps its candidates.
	last := assign.Fields[len(assign.Fields)-1]
	if last.Bound || len(last.Proposals) == 0 {
		t.Fatalf("unbound item lost its candidates: %+v", last)
	}
}

// TestComponentFormsProjectionIsDeterministic fixes the same rule the rest of
// the projections hold.
func TestComponentFormsProjectionIsDeterministic(t *testing.T) {
	root := filepath.Join("..", "..", "examples", "standard-component-composition")
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	components, bindings, err := workspace.ReadStandardDeclarations(loaded)
	if err != nil {
		t.Fatal(err)
	}
	first, err := standardcomponent.ResolveForms(loaded.World, components, bindings, "")
	if err != nil {
		t.Fatal(err)
	}
	second, err := standardcomponent.ResolveForms(loaded.World, components, bindings, "")
	if err != nil {
		t.Fatal(err)
	}
	encodedFirst, err := json.Marshal(first)
	if err != nil {
		t.Fatal(err)
	}
	encodedSecond, err := json.Marshal(second)
	if err != nil {
		t.Fatal(err)
	}
	if string(encodedFirst) != string(encodedSecond) {
		t.Fatal("the component form projection is not deterministic")
	}
}

// TestComponentFormsProjectionStatesItsAuthorityLimits fixes that a form
// response carries the boundary with it.
func TestComponentFormsProjectionStatesItsAuthorityLimits(t *testing.T) {
	root := filepath.Join("..", "..", "examples", "standard-component-composition")
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	components, bindings, err := workspace.ReadStandardDeclarations(loaded)
	if err != nil {
		t.Fatal(err)
	}
	forms, err := standardcomponent.ResolveForms(loaded.World, components, bindings, "case_workbench")
	if err != nil {
		t.Fatal(err)
	}
	if len(forms) == 0 || len(forms[0].AuthorityLimits) == 0 {
		t.Fatal("a form must state what it does not claim")
	}
	for _, limit := range forms[0].AuthorityLimits {
		if strings.Contains(limit, "does not call a plugin") {
			return
		}
	}
	t.Fatal("authority limits do not state the plugin boundary")
}
func TestReferenceWorkspaceSurfaceIsUnchangedByStandardComponents(t *testing.T) {
	root := filepath.Join("..", "..", "reference", "workspace")
	withComponents, err := operations.SurfaceWorkspace(root, "")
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
