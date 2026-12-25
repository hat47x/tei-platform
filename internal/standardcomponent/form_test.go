package standardcomponent_test

import (
	"encoding/json"
	"strings"
	"testing"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/ir"
	"tei/internal/semantic"
	"tei/internal/standardcomponent"
)

func formWorld() ir.World {
	return ir.World{
		Semantics: []semantic.Namespace{
			{ID: "std", Types: []semantic.Type{
				{ID: "std.identifier", Symbol: "identifier", Kind: semantic.TypePrimitive},
				{ID: "std.text", Symbol: "text", Kind: semantic.TypePrimitive},
				{ID: "std.date", Symbol: "date", Kind: semantic.TypePrimitive},
			}},
			{ID: "auth", Types: []semantic.Type{
				{ID: "auth.subject_ref", Symbol: "subjectRef", Kind: semantic.TypeAlias, Underlying: "std.identifier"},
			}, Data: []semantic.Data{
				{ID: "auth.session", Attributes: []semantic.Attribute{
					{ID: "auth.session.session_id", Symbol: "sessionId", Display: "Session", TypeRef: "std.identifier"},
					{ID: "auth.session.principal_id", Symbol: "principalId", Display: "Principal", TypeRef: "auth.subject_ref"},
					{ID: "auth.session.started_at", Symbol: "startedAt", TypeRef: "std.date"},
				}},
			}},
		},
		Applications: []application.Application{{
			ID:           "case_workbench",
			SemanticUses: []core.CanonicalID{"auth"},
		}},
	}
}

func formComponents() []standardcomponent.Component {
	return []standardcomponent.Component{{
		ID: "tei.std.login", Version: "1.0.0", Plugin: "tei.auth.standard", PluginVersion: "1.0.0", Kind: "login",
		ItemGroups: []standardcomponent.ItemGroup{
			{Name: "session", Data: "auth.session", Items: []standardcomponent.Item{
				{Name: "sessionId", Type: "std.identifier", Required: true},
				{Name: "principalId", Type: "auth.subject_ref", Required: true},
				{Name: "startedAt", Type: "std.date"},
			}},
		},
		Context: []standardcomponent.ContextItem{
			{Name: "application", Kind: standardcomponent.ContextSemantic},
			{Name: "clock", Kind: standardcomponent.ContextTime},
		},
		Functions: []standardcomponent.Function{
			{ID: "auth.login", Intent: "command", Input: "session", Context: []string{"application", "clock"}},
		},
	}}
}

func formBindings() []standardcomponent.Binding {
	return []standardcomponent.Binding{{
		Application: "case_workbench", Component: "tei.std.login", Version: "1.0.0",
		Items: []standardcomponent.ItemBinding{
			{Group: "session", Item: "sessionId", Attribute: "auth.session.session_id"},
			{Group: "session", Item: "principalId", Attribute: "auth.session.principal_id"},
		},
		Context: []standardcomponent.ContextBinding{{Name: "clock", Value: "clock.utc"}},
	}}
}

func formOf(t *testing.T, forms []standardcomponent.ComponentForm, function string) standardcomponent.ComponentForm {
	t.Helper()
	for _, form := range forms {
		if string(form.Function) == function {
			return form
		}
	}
	t.Fatalf("no form for %s", function)
	return standardcomponent.ComponentForm{}
}

func TestResolveFormsDeclaresItsSchemaVersion(t *testing.T) {
	const want = "tei.standard-component-forms/v0"
	forms, err := standardcomponent.ResolveForms(formWorld(), formComponents(), formBindings(), "case_workbench")
	if err != nil {
		t.Fatal(err)
	}
	if len(forms) == 0 || forms[0].SchemaVersion != want {
		t.Fatalf("schemaVersion=%q, want %s", string(schemaVersionOf(forms)), want)
	}
	if standardcomponent.ComponentFormSchemaVersion != want {
		t.Fatalf("declared schema version=%q, want %s", standardcomponent.ComponentFormSchemaVersion, want)
	}
}

func schemaVersionOf(forms []standardcomponent.ComponentForm) string {
	if len(forms) == 0 {
		return ""
	}
	return forms[0].SchemaVersion
}

func TestResolveFormsProjectsBoundAndUnboundInputs(t *testing.T) {
	forms, err := standardcomponent.ResolveForms(formWorld(), formComponents(), formBindings(), "case_workbench")
	if err != nil {
		t.Fatal(err)
	}
	if len(forms) != 1 {
		t.Fatalf("forms=%d", len(forms))
	}
	form := forms[0]
	if form.Function != "auth.login" || form.Injection != "injected" {
		t.Fatalf("form=%+v", form)
	}
	// The application Context resolves from the application itself, and the
	// binding declares the clock, so the function is injected.
	if form.Component != "tei.std.login" || form.Application != "case_workbench" {
		t.Fatalf("form=%+v", form)
	}
	if len(form.Fields) != 3 {
		t.Fatalf("fields=%+v", form.Fields)
	}
	first := form.Fields[0]
	if first.Item != "sessionId" || !first.Bound || first.Label != "Session" {
		t.Fatalf("first field=%+v", first)
	}
	if first.Attribute != "auth.session.session_id" || first.Type != "std.identifier" || first.Control != "text" {
		t.Fatalf("first field=%+v", first)
	}
	if !first.Required {
		t.Fatal("sessionId is a required item")
	}
	// The alias-resolved control: auth.subject_ref denotes std.identifier, so
	// the control is the primitive's, not a fallback.
	second := form.Fields[1]
	if second.Control != "text" || second.Attribute != "auth.session.principal_id" {
		t.Fatalf("second field=%+v", second)
	}
	// The unbound optional item stays visible, with its candidates.
	third := form.Fields[2]
	if third.Item != "startedAt" || third.Bound || third.Required {
		t.Fatalf("third field=%+v", third)
	}
	if len(third.Proposals) == 0 {
		t.Fatalf("an unbound item must carry its candidates: %+v", third)
	}
	for _, proposal := range third.Proposals {
		if proposal.Type != "std.date" {
			t.Fatalf("candidate outside the item's type: %+v", proposal)
		}
	}
}

func TestResolveFormsControlComesFromTheDeclaredType(t *testing.T) {
	components := formComponents()
	components[0].ItemGroups[0].Items[2].Type = "std.date"
	bindings := formBindings()
	bindings[0].Context = append(bindings[0].Context, standardcomponent.ContextBinding{Name: "application", Value: "case_workbench"})
	forms, err := standardcomponent.ResolveForms(formWorld(), components, bindings, "case_workbench")
	if err != nil {
		t.Fatal(err)
	}
	form := formOf(t, forms, "auth.login")
	if form.Injection != "injected" {
		t.Fatalf("the binding resolves both contexts now: %+v", form)
	}
	third := form.Fields[2]
	if third.Control != "date" {
		t.Fatalf("control=%s, want date from the declared type", third.Control)
	}
	// The Context order follows the function's declaration; the clock comes from
	// the binding and the application from the application itself.
	if len(form.Context) != 2 {
		t.Fatalf("context=%+v", form.Context)
	}
	byName := map[string]standardcomponent.FormContextValue{}
	for _, value := range form.Context {
		byName[value.Name] = value
	}
	if clock, ok := byName["clock"]; !ok || clock.Value != "clock.utc" || clock.Source != "binding" || clock.Kind != "time" {
		t.Fatalf("clock context=%+v", byName["clock"])
	}
	if app, ok := byName["application"]; !ok || app.Value != "case_workbench" || app.Source != "application" {
		t.Fatalf("application context=%+v", byName["application"])
	}
}

func TestResolveFormsIsEmptyForAnUnboundComponent(t *testing.T) {
	forms, err := standardcomponent.ResolveForms(formWorld(), formComponents(), nil, "case_workbench")
	if err != nil {
		t.Fatal(err)
	}
	if len(forms) != 0 {
		t.Fatalf("forms=%+v, want none for a component nobody binds", forms)
	}
}

func TestResolveFormsIsDeterministic(t *testing.T) {
	first, err := json.Marshal(mustForms(t, "case_workbench"))
	if err != nil {
		t.Fatal(err)
	}
	second, err := json.Marshal(mustForms(t, "case_workbench"))
	if err != nil {
		t.Fatal(err)
	}
	if string(first) != string(second) {
		t.Fatal("the form projection is not deterministic")
	}
}

func TestResolveFormsUsesTheWorldOwnDeclarations(t *testing.T) {
	forms, err := standardcomponent.ResolveForms(formWorld(), formComponents(), formBindings(), "")
	if err != nil {
		t.Fatal(err)
	}
	if len(forms) != 1 || forms[0].Application != "case_workbench" {
		t.Fatalf("forms=%+v", forms)
	}
}

func TestResolveFormsStatesAuthorityLimits(t *testing.T) {
	forms, err := standardcomponent.ResolveForms(formWorld(), formComponents(), formBindings(), "case_workbench")
	if err != nil {
		t.Fatal(err)
	}
	limits := forms[0].AuthorityLimits
	if len(limits) == 0 {
		t.Fatal("a form must state what it does not claim")
	}
	for _, want := range []string{"does not call a plugin", "not a runtime check", "does not choose one"} {
		found := false
		for _, limit := range limits {
			if strings.Contains(limit, want) {
				found = true
			}
		}
		if !found {
			t.Fatalf("authority limits do not mention %q", want)
		}
	}
}

func mustForms(t *testing.T, application string) []standardcomponent.ComponentForm {
	t.Helper()
	forms, err := standardcomponent.ResolveForms(formWorld(), formComponents(), formBindings(), application)
	if err != nil {
		t.Fatal(err)
	}
	return forms
}
