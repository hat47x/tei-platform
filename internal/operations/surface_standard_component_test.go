package operations_test

import (
	"encoding/json"
	"strings"
	"testing"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/database"
	"tei/internal/database/persistence"
	"tei/internal/ir"
	"tei/internal/operations"
	"tei/internal/semantic"
	"tei/internal/standardcomponent"
)

// standardComponentWorld is one synthetic Workspace: an application with its
// own semantic attributes, two persistence mappings and one browse Pattern,
// plus two standard components the application binds. The expectations below
// are written from these declarations, never from a run.
func standardComponentWorld() ir.World {
	return ir.World{
		Semantics: []semantic.Namespace{
			{ID: "std", Types: []semantic.Type{
				{ID: "std.identifier", Symbol: "identifier", Kind: semantic.TypePrimitive},
				{ID: "std.text", Symbol: "text", Kind: semantic.TypePrimitive},
			}},
			{ID: "auth", Data: []semantic.Data{
				{ID: "auth.principal", Attributes: []semantic.Attribute{
					{ID: "auth.principal.principal_id", Symbol: "principalId", TypeRef: "std.identifier"},
					{ID: "auth.principal.display_name", Symbol: "displayName", TypeRef: "std.text"},
				}},
				{ID: "auth.session", Attributes: []semantic.Attribute{
					{ID: "auth.session.session_id", Symbol: "sessionId", TypeRef: "std.identifier"},
					{ID: "auth.session.principal_id", Symbol: "principalId", TypeRef: "std.identifier"},
				}},
			}, Capabilities: []semantic.Capability{
				{ID: "auth.session.start", Inputs: []semantic.Parameter{{Name: "session", Type: "auth.session"}}, Output: "auth.session", Effect: &semantic.DataEffect{Kind: semantic.DataEffectCreate, Data: "auth.session"}},
			}},
			{ID: "workflow", Data: []semantic.Data{
				{ID: "workflow.case", Attributes: []semantic.Attribute{
					{ID: "workflow.case.case_id", Symbol: "caseId", TypeRef: "std.identifier"},
					{ID: "workflow.case.state", Symbol: "state", TypeRef: "std.text"},
				}},
			}},
		},
		Applications: []application.Application{{
			ID:           "case_workbench",
			SemanticUses: []core.CanonicalID{"auth", "workflow"},
			Databases: []application.DatabaseRequirement{
				{Alias: "main", TargetDatabase: "case_core", Access: database.AccessReadWrite},
			},
			Patterns: []application.Pattern{
				{ID: "case_workbench.subjects", Kind: application.PatternBrowse, Data: "auth.principal"},
			},
		}},
		Persistence: []persistence.Mapping{{
			ID: "case_core.principal", Database: "case_core", SemanticData: "auth.principal",
			Table: "principal", PrimaryKey: []core.CanonicalID{"auth.principal.principal_id"},
			Columns: []persistence.ColumnMapping{
				{Attribute: "auth.principal.principal_id", Column: "principal_id", Nullability: persistence.Required},
				{Attribute: "auth.principal.display_name", Column: "display_name", Nullability: persistence.Optional},
			},
		}},
	}
}

func standardComponents() []standardcomponent.Component {
	return []standardcomponent.Component{{
		ID: "tei.std.login", Version: "1.0.0", Plugin: "tei.auth.standard", PluginVersion: "1.0.0", Kind: "login",
		ItemGroups: []standardcomponent.ItemGroup{
			{Name: "principal", Data: "auth.principal", Items: []standardcomponent.Item{
				{Name: "principalId", Type: "std.identifier", Required: true},
				{Name: "displayName", Type: "std.text"},
			}},
			{Name: "session", Data: "auth.session", Items: []standardcomponent.Item{
				{Name: "sessionId", Type: "std.identifier", Required: true},
				{Name: "principalId", Type: "std.identifier", Required: true},
			}},
		},
		Context: []standardcomponent.ContextItem{{Name: "application"}},
		Functions: []standardcomponent.Function{
			{ID: "auth.current_subject", Intent: "query", Output: "principal", Pattern: "case_workbench.subjects"},
			{ID: "auth.login", Intent: "command", Output: "session", Capability: "auth.session.start"},
		},
	}}
}

func standardBindings() []standardcomponent.Binding {
	return []standardcomponent.Binding{{
		Application: "case_workbench", Component: "tei.std.login", Version: "1.0.0",
		Items: []standardcomponent.ItemBinding{
			{Group: "principal", Item: "principalId", Attribute: "auth.principal.principal_id"},
			{Group: "principal", Item: "displayName", Attribute: "auth.principal.display_name"},
			{Group: "session", Item: "sessionId", Attribute: "auth.session.session_id"},
			{Group: "session", Item: "principalId", Attribute: "auth.session.principal_id"},
		},
	}}
}

// TestStandardComponentsAppearBesideDerivedOperations fixes that an injected
// standard function becomes an operation of the application, kept apart from
// the derived CRUD operations by its origin.
func TestStandardComponentsAppearBesideDerivedOperations(t *testing.T) {
	surface := operations.DeriveOperationSurfaceWithStandardComponents(
		standardComponentWorld(), "case_workbench", standardComponents(), standardBindings())

	injected := map[string]operations.Operation{}
	derived := 0
	for _, operation := range surface.Operations {
		switch operation.Origin {
		case operations.OriginStandardComponent:
			if _, duplicate := injected[operation.ID]; duplicate {
				t.Fatalf("operation %s appears twice", operation.ID)
			}
			injected[operation.ID] = operation
		case "derived":
			derived++
		}
	}
	// The two standard functions are injected; the derived list/read
	// operations for auth.principal still exist.
	if len(injected) != 2 {
		t.Fatalf("injected=%d, want auth.current_subject and auth.login", len(injected))
	}
	if derived == 0 {
		t.Fatal("the derived operations disappeared beside the standard ones")
	}
	if surface.Summary.Injected != 2 {
		t.Fatalf("summary.Injected=%d, want 2", surface.Summary.Injected)
	}
	if surface.Summary.Operations != len(surface.Operations) {
		t.Fatalf("summary.Operations=%d, have %d", surface.Summary.Operations, len(surface.Operations))
	}
}

// TestStandardFunctionAutonomyComesFromThePatternItComposes fixes that a query
// composed with a browse Pattern is unattended and a command stays
// human-gated. The autonomy is read from the Pattern kind, never assumed from
// the function's name.
func TestStandardFunctionAutonomyComesFromThePatternItComposes(t *testing.T) {
	surface := operations.DeriveOperationSurfaceWithStandardComponents(
		standardComponentWorld(), "case_workbench", standardComponents(), standardBindings())
	byID := map[string]operations.Operation{}
	for _, operation := range surface.Operations {
		if operation.Origin == operations.OriginStandardComponent {
			byID[operation.ID] = operation
		}
	}
	subject, ok := byID["auth.current_subject"]
	if !ok {
		t.Fatal("auth.current_subject is missing")
	}
	if subject.Autonomy != "unattended" {
		t.Fatalf("query autonomy=%s, want unattended", subject.Autonomy)
	}
	if subject.Kind != "standard-function" {
		t.Fatalf("kind=%s, want standard-function", subject.Kind)
	}
	if subject.Target != "tei.std.login" {
		t.Fatalf("target=%s, want the component identity", subject.Target)
	}
	// The derived read on the same data is unattended too, so a reader can
	// tell the two origins apart without a new field.
	if len(subject.Inputs) != 0 {
		t.Fatalf("query inputs=%v", subject.Inputs)
	}

	login, ok := byID["auth.login"]
	if !ok {
		t.Fatal("auth.login is missing")
	}
	if login.Autonomy != "human-gated" {
		t.Fatalf("command autonomy=%s, want human-gated", login.Autonomy)
	}
	// The operation names the capability it composes and the effect that
	// capability declares; it does not execute either.
	if login.Binding != "auth.session.start" {
		t.Fatalf("binding=%s, want the composed capability", login.Binding)
	}
	if len(login.Effects) != 1 || login.Effects[0] != "create auth.session" {
		t.Fatalf("effects=%v, want the composed capability's declared effect", login.Effects)
	}
}

// TestStandardComponentFunctionsCarryTheirBoundInputs fixes that a function
// consuming an input group shows which of the application's own attributes it
// consumes, so a reader never re-derives the binding.
func TestStandardComponentFunctionsCarryTheirBoundInputs(t *testing.T) {
	components := standardComponents()
	components[0].Functions = append(components[0].Functions, standardcomponent.Function{
		ID: "auth.refresh", Intent: "command", Input: "session", Capability: "auth.session.start",
	})
	bindings := standardBindings()
	surface := operations.DeriveOperationSurfaceWithStandardComponents(
		standardComponentWorld(), "case_workbench", components, bindings)
	var refresh operations.Operation
	found := false
	for _, operation := range surface.Operations {
		if operation.ID == "auth.refresh" {
			refresh = operation
			found = true
		}
	}
	if !found {
		t.Fatal("auth.refresh is missing")
	}
	want := []string{"auth.session.principal_id", "auth.session.session_id"}
	if strings.Join(refresh.Inputs, ",") != strings.Join(want, ",") {
		t.Fatalf("inputs=%v, want the session group's bound attributes", refresh.Inputs)
	}
}

// TestStandardComponentGapsReportWhatCouldNotBeInjected fixes that a component
// binding that does not resolve is reported as a gap. standardcomponent marks
// the whole ApplicationBinding unresolved when a required Context cannot be
// bound, so the surface reports that state rather than inventing a partial
// operation.
func TestStandardComponentGapsReportWhatCouldNotBeInjected(t *testing.T) {
	components := standardComponents()
	// A second function names a Context the binding never resolves.
	components[0].Context = append(components[0].Context, standardcomponent.ContextItem{Name: "clock"})
	components[0].Functions = append(components[0].Functions, standardcomponent.Function{
		ID: "auth.expire", Intent: "command", Output: "session", Context: []string{"clock"},
	})
	surface := operations.DeriveOperationSurfaceWithStandardComponents(
		standardComponentWorld(), "case_workbench", components, standardBindings())
	if len(surface.Gaps) == 0 {
		t.Fatal("a component that cannot be bound produced no gap")
	}
	found := false
	for _, gap := range surface.Gaps {
		if gap.Kind == "standard-function" && gap.Target == "tei.std.login" && gap.Reason == "unresolved" {
			found = true
		}
	}
	if !found {
		t.Fatalf("gaps=%+v, want the unresolved tei.std.login binding", surface.Gaps)
	}
	// No operation is injected from a component whose binding does not resolve.
	for _, operation := range surface.Operations {
		if operation.Origin == operations.OriginStandardComponent {
			t.Fatalf("operation %s injected from an unresolved component", operation.ID)
		}
	}
	if surface.Summary.Injected != 0 {
		t.Fatalf("summary.Injected=%d, want none", surface.Summary.Injected)
	}
}

// TestDeriveOperationSurfaceWithoutComponentsIsUnchanged fixes that the
// existing callers of DeriveOperationSurface see exactly the same surface as
// before: the standard-component projection adds nothing when no component is
// declared.
func TestDeriveOperationSurfaceWithoutComponentsIsUnchanged(t *testing.T) {
	world := standardComponentWorld()
	plain, err := json.Marshal(operations.DeriveOperationSurface(world, "case_workbench"))
	if err != nil {
		t.Fatal(err)
	}
	withNil, err := json.Marshal(operations.DeriveOperationSurfaceWithStandardComponents(world, "case_workbench", nil, nil))
	if err != nil {
		t.Fatal(err)
	}
	if string(plain) != string(withNil) {
		t.Fatal("passing nil components changed the published surface")
	}
	for _, operation := range operations.DeriveOperationSurface(world, "case_workbench").Operations {
		if operation.Origin == operations.OriginStandardComponent {
			t.Fatalf("a surface without components carries operation %s", operation.ID)
		}
	}
}

// TestStandardComponentSurfaceIsDeterministic fixes the same rule the rest of
// the surface holds: the same World yields the same bytes.
func TestStandardComponentSurfaceIsDeterministic(t *testing.T) {
	world := standardComponentWorld()
	components := standardComponents()
	bindings := standardBindings()
	first, err := json.Marshal(operations.DeriveOperationSurfaceWithStandardComponents(world, "", components, bindings))
	if err != nil {
		t.Fatal(err)
	}
	second, err := json.Marshal(operations.DeriveOperationSurfaceWithStandardComponents(world, "", components, bindings))
	if err != nil {
		t.Fatal(err)
	}
	if string(first) != string(second) {
		t.Fatal("the standard-component surface is not deterministic")
	}
}
