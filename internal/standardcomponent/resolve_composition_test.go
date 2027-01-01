package standardcomponent_test

import (
	"encoding/json"
	"strings"
	"testing"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/database"
	"tei/internal/environment"
	"tei/internal/ir"
	"tei/internal/plugin"
	"tei/internal/semantic"
	"tei/internal/standardcomponent"
)

func compositionWorld() ir.World {
	return ir.World{
		Plugins: []plugin.Definition{
			{ID: "tei.auth.standard", Version: "1.0.0"},
			{ID: "tei.org.standard", Version: "1.0.0"},
		},
		Environments: []environment.Environment{{
			ID: "development",
			Plugins: []environment.ExtensionRequirement{
				{ID: "tei.auth.standard", CompatibleMajor: 1},
				{ID: "tei.org.standard", CompatibleMajor: 1},
			},
		}},
		Semantics: []semantic.Namespace{
			{ID: "std", Types: []semantic.Type{
				{ID: "std.identifier", Symbol: "identifier", Kind: semantic.TypePrimitive},
				{ID: "std.text", Symbol: "text", Kind: semantic.TypePrimitive},
				{ID: "std.date", Symbol: "date", Kind: semantic.TypePrimitive},
				{ID: "std.datetime", Symbol: "datetime", Kind: semantic.TypePrimitive},
			}},
			{ID: "auth", Types: []semantic.Type{
				{ID: "auth.subject_ref", Symbol: "subjectRef", Kind: semantic.TypeAlias, Underlying: "std.identifier"},
			}, Data: []semantic.Data{
				{ID: "auth.principal", Attributes: []semantic.Attribute{
					{ID: "auth.principal.principal_id", Symbol: "principalId", TypeRef: "std.identifier"},
					{ID: "auth.principal.display_name", Symbol: "displayName", TypeRef: "std.text"},
				}},
				{ID: "auth.session", Attributes: []semantic.Attribute{
					{ID: "auth.session.session_id", Symbol: "sessionId", TypeRef: "std.identifier"},
					{ID: "auth.session.principal_id", Symbol: "principalId", TypeRef: "auth.subject_ref"},
					{ID: "auth.session.started_at", Symbol: "startedAt", TypeRef: "std.datetime"},
				}},
			}, Capabilities: []semantic.Capability{
				{ID: "auth.session.start", Inputs: []semantic.Parameter{{Name: "session", Type: "auth.session"}}, Output: "auth.session", Effect: &semantic.DataEffect{Kind: semantic.DataEffectCreate, Data: "auth.session"}},
			}, Validations: []semantic.Validation{
				{ID: "auth.session.started_at_required", Kind: semantic.ValidationRequiredIf, Attribute: "auth.session.started_at"},
				{ID: "auth.principal.display_name_present", Kind: semantic.ValidationRequiredIf, Attribute: "auth.principal.display_name"},
			}},
			{ID: "org", Data: []semantic.Data{
				{ID: "org.person", Attributes: []semantic.Attribute{
					{ID: "org.person.person_id", Symbol: "personId", TypeRef: "std.identifier"},
					{ID: "org.person.name", Symbol: "name", TypeRef: "std.text"},
				}},
				{ID: "org.assignment", Attributes: []semantic.Attribute{
					{ID: "org.assignment.person_id", Symbol: "personId", TypeRef: "auth.subject_ref"},
					{ID: "org.assignment.role_code", Symbol: "roleCode", TypeRef: "std.identifier"},
					{ID: "org.assignment.valid_from", Symbol: "validFrom", TypeRef: "std.date"},
					{ID: "org.assignment.valid_to", Symbol: "validTo", TypeRef: "std.date"},
				}},
			}, Capabilities: []semantic.Capability{
				{ID: "org.assignment.register", Inputs: []semantic.Parameter{{Name: "assignment", Type: "org.assignment"}}, Output: "org.assignment", Effect: &semantic.DataEffect{Kind: semantic.DataEffectCreate, Data: "org.assignment"}},
			}},
		},
		Applications: []application.Application{{
			ID:           "case_workbench",
			SemanticUses: []core.CanonicalID{"auth", "org"},
			Databases: []application.DatabaseRequirement{
				{Alias: "main", TargetDatabase: "case_core", Access: database.AccessReadWrite},
			},
			Patterns: []application.Pattern{
				{ID: "case_workbench.subjects", Kind: application.PatternBrowse, Data: "auth.principal"},
				{ID: "case_workbench.assign", Kind: application.PatternCommand, Capability: "org.assignment.register"},
			},
		}},
	}
}

func compositionComponents() []standardcomponent.Component {
	return []standardcomponent.Component{
		{
			ID: "tei.std.login", Version: "1.0.0", Plugin: "tei.auth.standard", PluginVersion: "1.0.0", Kind: "login",
			ItemGroups: []standardcomponent.ItemGroup{
				{Name: "principal", Data: "auth.principal", Items: []standardcomponent.Item{
					{Name: "principalId", Type: "std.identifier", Required: true},
					{Name: "displayName", Type: "std.text"},
				}},
				{Name: "subject", Data: "auth.principal", Items: []standardcomponent.Item{
					{Name: "subjectId", Type: "std.identifier", Required: true},
				}},
				{Name: "session", Data: "auth.session", Items: []standardcomponent.Item{
					{Name: "sessionId", Type: "std.identifier", Required: true},
					{Name: "principalId", Type: "auth.subject_ref", Required: true},
					{Name: "startedAt", Type: "std.datetime", Required: true},
				}},
			},
			Context: []standardcomponent.ContextItem{
				{Name: "application", Kind: standardcomponent.ContextSemantic},
				{Name: "database-alias"},
				{Name: "clock", Kind: standardcomponent.ContextTime},
			},
			Functions: []standardcomponent.Function{
				{ID: "auth.current_subject", Intent: "query", Output: "principal", Capability: "auth.session.start", Pattern: "case_workbench.subjects"},
				{ID: "auth.login", Intent: "command", Output: "session", Capability: "auth.session.start", Validations: []core.CanonicalID{"auth.session.started_at_required"}, Context: []string{"application", "database-alias", "clock"}},
			},
		},
		{
			ID: "tei.std.organization", Version: "1.0.0", Plugin: "tei.org.standard", PluginVersion: "1.0.0", Kind: "organization",
			Requires: []standardcomponent.ComponentRequirement{{Component: "tei.std.login", Version: "1.0.0"}},
			ItemGroups: []standardcomponent.ItemGroup{
				{Name: "person", Data: "org.person", Items: []standardcomponent.Item{
					{Name: "personId", Type: "std.identifier", Required: true},
					{Name: "name", Type: "std.text", Required: true},
				}},
				{Name: "assignment", Data: "org.assignment", Items: []standardcomponent.Item{
					{Name: "personId", Type: "auth.subject_ref", Required: true},
					{Name: "roleCode", Type: "std.identifier", Required: true},
					{Name: "validFrom", Type: "std.date", Required: true},
					{Name: "validTo", Type: "std.date"},
				}},
				{Name: "principal", Data: "auth.principal", Items: []standardcomponent.Item{
					{Name: "subjectId", Type: "std.identifier", Required: true},
				}},
			},
			Context: []standardcomponent.ContextItem{{Name: "application"}},
			Functions: []standardcomponent.Function{
				{ID: "org.assign", Intent: "command", Input: "assignment", Output: "assignment", Capability: "org.assignment.register", Pattern: "case_workbench.assign"},
			},
		},
	}
}

func compositionBindings() []standardcomponent.Binding {
	return []standardcomponent.Binding{
		{
			Application: "case_workbench", Component: "tei.std.login", Version: "1.0.0",
			Items: []standardcomponent.ItemBinding{
				{Group: "principal", Item: "principalId", Attribute: "auth.principal.principal_id"},
				{Group: "principal", Item: "displayName", Attribute: "auth.principal.display_name"},
				{Group: "subject", Item: "subjectId", Of: "principal.principalId"},
				{Group: "session", Item: "sessionId", Attribute: "auth.session.session_id"},
				{Group: "session", Item: "principalId", Attribute: "auth.session.principal_id"},
				{Group: "session", Item: "startedAt", Attribute: "auth.session.started_at"},
			},
			Context: []standardcomponent.ContextBinding{
				{Name: "database-alias", Value: "main"},
				{Name: "clock", Value: "clock.utc"},
			},
		},
		{
			Application: "case_workbench", Component: "tei.std.organization", Version: "1.0.0",
			Items: []standardcomponent.ItemBinding{
				{Group: "person", Item: "personId", Attribute: "org.person.person_id"},
				{Group: "person", Item: "name", Attribute: "org.person.name"},
				{Group: "assignment", Item: "personId", Attribute: "org.assignment.person_id"},
				{Group: "assignment", Item: "roleCode", Attribute: "org.assignment.role_code"},
				{Group: "assignment", Item: "validFrom", Attribute: "org.assignment.valid_from"},
				{Group: "principal", Item: "subjectId", Of: "tei.std.login/subject.subjectId"},
			},
		},
	}
}

func resolveComposition(t *testing.T) standardcomponent.Report {
	t.Helper()
	report, err := standardcomponent.Resolve(compositionWorld(), compositionComponents(), compositionBindings())
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	return report
}

func appOf(t *testing.T, report standardcomponent.Report, component string) standardcomponent.ApplicationBinding {
	t.Helper()
	for _, app := range report.Applications {
		if string(app.Component) == component {
			return app
		}
	}
	t.Fatalf("no binding for %s in %+v", component, report.Applications)
	return standardcomponent.ApplicationBinding{}
}

func itemOf(t *testing.T, app standardcomponent.ApplicationBinding, group, item string) standardcomponent.ItemReport {
	t.Helper()
	for _, g := range app.ItemGroups {
		if g.Name != group {
			continue
		}
		for _, candidate := range g.Items {
			if candidate.Name == item {
				return candidate
			}
		}
	}
	t.Fatalf("%s has no item %s/%s: %+v", app.Component, group, item, app.ItemGroups)
	return standardcomponent.ItemReport{}
}

func TestAliasWithinAComponentReusesOneAttribute(t *testing.T) {
	report := resolveComposition(t)
	login := appOf(t, report, "tei.std.login")
	if login.Status != standardcomponent.StatusResolved {
		t.Fatalf("login status=%s diagnostics=%+v", login.Status, report.Diagnostics)
	}
	subject := itemOf(t, login, "subject", "subjectId")
	if !subject.Bound || subject.Attribute != "auth.principal.principal_id" {
		t.Fatalf("alias item=%+v", subject)
	}
	if subject.AliasOf != "principal.principalId" {
		t.Fatalf("aliasOf=%q, want the declared alias target", subject.AliasOf)
	}
	if subject.Status != standardcomponent.StatusResolved {
		t.Fatalf("alias item status=%s reason=%s", subject.Status, subject.Reason)
	}
}

func TestCrossComponentAliasResolvesThroughTheOtherBinding(t *testing.T) {
	report := resolveComposition(t)
	org := appOf(t, report, "tei.std.organization")
	if org.Status != standardcomponent.StatusPartial {
		// validTo is the only unbound item, and it is optional.
		t.Fatalf("org status=%s diagnostics=%+v", org.Status, report.Diagnostics)
	}
	principal := itemOf(t, org, "principal", "subjectId")
	if !principal.Bound || principal.Attribute != "auth.principal.principal_id" {
		t.Fatalf("cross alias item=%+v", principal)
	}
	if principal.AliasOf != "tei.std.login/subject.subjectId" {
		t.Fatalf("aliasOf=%q", principal.AliasOf)
	}
	if len(org.Requires) != 1 || org.Requires[0].Status != standardcomponent.StatusResolved ||
		org.Requires[0].Binding != "case_workbench->tei.std.login@1.0.0" {
		t.Fatalf("requires=%+v", org.Requires)
	}
}

func TestTypeAliasMismatchIsNamedAsAliasNotExactType(t *testing.T) {
	// The item requires auth.subject_ref (an alias type of std.identifier), but
	// the bound attribute declares std.identifier. Exact equality fails; the
	// underlying types agree, so the diagnostic names the alias case rather
	// than pretending the exact types matched.
	componentsList := []standardcomponent.Component{{
		ID: "tei.std.login", Version: "1.0.0", Plugin: "tei.auth.standard", PluginVersion: "1.0.0", Kind: "login",
		ItemGroups: []standardcomponent.ItemGroup{
			{Name: "principal", Data: "auth.principal", Items: []standardcomponent.Item{
				{Name: "subjectId", Type: "auth.subject_ref", Required: true},
			}},
		},
		Functions: []standardcomponent.Function{},
	}}
	bindings := []standardcomponent.Binding{{
		Application: "case_workbench", Component: "tei.std.login", Version: "1.0.0",
		Items: []standardcomponent.ItemBinding{
			{Group: "principal", Item: "subjectId", Attribute: "auth.principal.principal_id"},
		},
	}}
	report, err := standardcomponent.Resolve(compositionWorld(), componentsList, bindings)
	if err != nil {
		t.Fatal(err)
	}
	if !hasDiagnosticCode(report.Diagnostics, standardcomponent.DiagItemTypeAliasMismatch) {
		t.Fatalf("missing alias-type diagnostic: %+v", report.Diagnostics)
	}
	if hasDiagnosticCode(report.Diagnostics, standardcomponent.DiagItemTypeMismatch) {
		t.Fatalf("an alias-type difference was reported as an exact mismatch: %+v", report.Diagnostics)
	}
}

func TestAliasCycleIsRejected(t *testing.T) {
	componentsList := []standardcomponent.Component{{
		ID: "tei.std.login", Version: "1.0.0", Plugin: "tei.auth.standard", PluginVersion: "1.0.0", Kind: "login",
		ItemGroups: []standardcomponent.ItemGroup{
			{Name: "principal", Items: []standardcomponent.Item{{Name: "a", Type: "std.identifier", Required: true}}},
			{Name: "session", Items: []standardcomponent.Item{{Name: "b", Type: "std.identifier", Required: true}}},
		},
		Functions: []standardcomponent.Function{},
	}}
	bindings := []standardcomponent.Binding{{
		Application: "case_workbench", Component: "tei.std.login", Version: "1.0.0",
		Items: []standardcomponent.ItemBinding{
			{Group: "principal", Item: "a", Of: "session.b"},
			{Group: "session", Item: "b", Of: "principal.a"},
		},
	}}
	report, err := standardcomponent.Resolve(compositionWorld(), componentsList, bindings)
	if err != nil {
		t.Fatal(err)
	}
	if !hasDiagnosticCode(report.Diagnostics, standardcomponent.DiagBindingAliasCycle) {
		t.Fatalf("missing alias cycle diagnostic: %+v", report.Diagnostics)
	}
	if appOf(t, report, "tei.std.login").Status != standardcomponent.StatusUnresolved {
		t.Fatalf("cycle must not resolve: %+v", report.Applications)
	}
}

func TestCrossComponentAliasNeedsARequiresDeclaration(t *testing.T) {
	componentsList := compositionComponents()
	// Drop the requires clause but keep the alias: the alias target is then
	// undeclared for this component.
	componentsList[1].Requires = nil
	report, err := standardcomponent.Resolve(compositionWorld(), componentsList, compositionBindings())
	if err != nil {
		t.Fatal(err)
	}
	if !hasDiagnosticCode(report.Diagnostics, standardcomponent.DiagBindingAliasUnresolved) {
		t.Fatalf("missing alias-not-required diagnostic: %+v", report.Diagnostics)
	}
	org := appOf(t, report, "tei.std.organization")
	if org.Status != standardcomponent.StatusUnresolved {
		t.Fatalf("org status=%s", org.Status)
	}
}

// TestRequiredComponentChainsResolveThroughTheApplicationBindings fixes that
// a component graph of any depth resolves through the bindings of one
// Application: login is required by organization, organization by approval, and
// each level reads the binding beside it. A broken level is named, and the
// components that depend on it stay unresolved without a second resolver.
func TestRequiredComponentChainsResolveThroughTheApplicationBindings(t *testing.T) {
	login := standardcomponent.Component{
		ID: "tei.std.login", Version: "1.0.0", Plugin: "tei.auth.standard", PluginVersion: "1.0.0", Kind: "login",
		ItemGroups: []standardcomponent.ItemGroup{
			{Name: "principal", Data: "auth.principal", Items: []standardcomponent.Item{
				{Name: "subjectId", Type: "std.identifier", Required: true},
			}},
		},
	}
	organization := standardcomponent.Component{
		ID: "tei.std.organization", Version: "1.0.0", Plugin: "tei.org.standard", PluginVersion: "1.0.0", Kind: "organization",
		Requires: []standardcomponent.ComponentRequirement{{Component: "tei.std.login", Version: "1.0.0"}},
		ItemGroups: []standardcomponent.ItemGroup{
			{Name: "assignment", Data: "org.assignment", Items: []standardcomponent.Item{
				{Name: "roleCode", Type: "std.identifier", Required: true},
			}},
			{Name: "subject", Data: "auth.principal", Items: []standardcomponent.Item{
				{Name: "subjectId", Type: "std.identifier", Required: true},
			}},
		},
	}
	approval := standardcomponent.Component{
		ID: "tei.std.approval", Version: "1.0.0", Plugin: "tei.authz.standard", PluginVersion: "1.0.0", Kind: "approval",
		Requires: []standardcomponent.ComponentRequirement{{Component: "tei.std.organization", Version: "1.0.0"}},
		ItemGroups: []standardcomponent.ItemGroup{
			{Name: "person", Data: "org.person", Items: []standardcomponent.Item{
				{Name: "personId", Type: "std.identifier", Required: true},
			}},
		},
	}
	bindings := []standardcomponent.Binding{
		{
			Application: "case_workbench", Component: "tei.std.login", Version: "1.0.0",
			Items: []standardcomponent.ItemBinding{{Group: "principal", Item: "subjectId", Attribute: "auth.principal.principal_id"}},
		},
		{
			Application: "case_workbench", Component: "tei.std.organization", Version: "1.0.0",
			Items: []standardcomponent.ItemBinding{
				{Group: "assignment", Item: "roleCode", Attribute: "org.assignment.role_code"},
				{Group: "subject", Item: "subjectId", Of: "tei.std.login/principal.subjectId"},
			},
		},
		{
			Application: "case_workbench", Component: "tei.std.approval", Version: "1.0.0",
			Items: []standardcomponent.ItemBinding{{Group: "person", Item: "personId", Attribute: "org.person.person_id"}},
		},
	}

	// The whole chain resolves.
	report, err := standardcomponent.Resolve(compositionWorld(),
		[]standardcomponent.Component{login, organization, approval}, bindings)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Diagnostics) != 0 {
		t.Fatalf("diagnostics=%+v", report.Diagnostics)
	}
	for _, component := range []string{"tei.std.login", "tei.std.organization", "tei.std.approval"} {
		if appOf(t, report, component).Status != standardcomponent.StatusResolved {
			t.Fatalf("%s status=%s", component, appOf(t, report, component).Status)
		}
	}
	// The cross-component alias resolves through two levels of requires.
	subject := itemOf(t, appOf(t, report, "tei.std.organization"), "subject", "subjectId")
	if !subject.Bound || subject.Attribute != "auth.principal.principal_id" {
		t.Fatalf("alias across two levels=%+v", subject)
	}

	// Breaking the middle level makes the organization unresolved. The
	// approval's requires stays resolved: a requires clause says the
	// application binds that component, not that the binding's items resolve.
	// Each binding's own status is its own report.
	organizationBinding := bindings[1]
	organizationBinding.Items = organizationBinding.Items[1:] // drop the alias
	broken := []standardcomponent.Binding{bindings[0], organizationBinding, bindings[2]}
	report, err = standardcomponent.Resolve(compositionWorld(),
		[]standardcomponent.Component{login, organization, approval}, broken)
	if err != nil {
		t.Fatal(err)
	}
	if appOf(t, report, "tei.std.login").Status != standardcomponent.StatusResolved {
		t.Fatal("the level nobody depends on should stay resolved")
	}
	organizationReport := appOf(t, report, "tei.std.organization")
	if organizationReport.Status != standardcomponent.StatusUnresolved {
		t.Fatalf("organization status=%s, want unresolved after losing its alias", organizationReport.Status)
	}
	approvalReport := appOf(t, report, "tei.std.approval")
	if len(approvalReport.Requires) != 1 || approvalReport.Requires[0].Status != standardcomponent.StatusResolved {
		t.Fatalf("approval requires=%+v, want the organization binding to stay bound", approvalReport.Requires)
	}
	if approvalReport.Requires[0].Binding != "case_workbench->tei.std.organization@1.0.0" {
		t.Fatalf("approval requires=%+v", approvalReport.Requires)
	}
	if !hasDiagnosticCode(report.Diagnostics, standardcomponent.DiagBindingAliasUnresolved) &&
		!hasDiagnosticCode(report.Diagnostics, standardcomponent.DiagRequiredItemUnbound) {
		t.Fatalf("the broken level is not named: %+v", report.Diagnostics)
	}
}

func TestRequiredComponentMustBeBoundForTheSameApplication(t *testing.T) {
	orgComponent := standardcomponent.Component{
		ID: "tei.std.organization", Version: "1.0.0", Plugin: "tei.org.standard", PluginVersion: "1.0.0", Kind: "organization",
		Requires: []standardcomponent.ComponentRequirement{{Component: "tei.std.login", Version: "1.0.0"}},
		ItemGroups: []standardcomponent.ItemGroup{
			{Name: "person", Data: "org.person", Items: []standardcomponent.Item{
				{Name: "personId", Type: "std.identifier", Required: true},
			}},
		},
		Functions: []standardcomponent.Function{},
	}
	orgBinding := standardcomponent.Binding{
		Application: "case_workbench", Component: "tei.std.organization", Version: "1.0.0",
		Items: []standardcomponent.ItemBinding{
			{Group: "person", Item: "personId", Attribute: "org.person.person_id"},
		},
	}
	report, err := standardcomponent.Resolve(compositionWorld(), []standardcomponent.Component{orgComponent}, []standardcomponent.Binding{orgBinding})
	if err != nil {
		t.Fatal(err)
	}
	org := appOf(t, report, "tei.std.organization")
	if len(org.Requires) != 1 || org.Requires[0].Status != standardcomponent.StatusUnresolved {
		t.Fatalf("requires=%+v", org.Requires)
	}
	if org.Status != standardcomponent.StatusUnresolved {
		t.Fatalf("a required component without a binding must not resolve: %s", org.Status)
	}
	if !hasDiagnosticCode(report.Diagnostics, standardcomponent.DiagComponentRequiredUnbound) {
		t.Fatalf("missing required-component diagnostic: %+v", report.Diagnostics)
	}

	// An optional requirement is visible but does not block the binding.
	orgComponent.Requires[0].Optional = true
	report, err = standardcomponent.Resolve(compositionWorld(), []standardcomponent.Component{orgComponent}, []standardcomponent.Binding{orgBinding})
	if err != nil {
		t.Fatal(err)
	}
	org = appOf(t, report, "tei.std.organization")
	if org.Requires[0].Status != "optional-absent" {
		t.Fatalf("requires=%+v", org.Requires)
	}
	if org.Status != standardcomponent.StatusResolved {
		t.Fatalf("optional requirement must not block resolution: %s %+v", org.Status, report.Diagnostics)
	}

	// A version requirement that the binding does not satisfy is named.
	orgComponent.Requires[0].Optional = false
	orgComponent.Requires[0].Version = "2.0.0"
	loginComponent := compositionComponents()[0]
	report, err = standardcomponent.Resolve(compositionWorld(), []standardcomponent.Component{loginComponent, orgComponent}, []standardcomponent.Binding{compositionBindings()[0], orgBinding})
	if err != nil {
		t.Fatal(err)
	}
	if !hasDiagnosticCode(report.Diagnostics, standardcomponent.DiagComponentRequiredVersion) {
		t.Fatalf("missing required-version diagnostic: %+v", report.Diagnostics)
	}
}

func TestItemGroupDataScopesTheBinding(t *testing.T) {
	componentsList := compositionComponents()
	bindings := compositionBindings()
	for i := range bindings {
		if bindings[i].Component == "tei.std.organization" {
			bindings[i].Items[2].Attribute = "org.person.name" // assignment.roleCode points at person
		}
	}
	report, err := standardcomponent.Resolve(compositionWorld(), componentsList, bindings)
	if err != nil {
		t.Fatal(err)
	}
	if !hasDiagnosticCode(report.Diagnostics, standardcomponent.DiagBindingGroupDataMismatch) {
		t.Fatalf("missing group-data diagnostic: %+v", report.Diagnostics)
	}
}

func TestFunctionCapabilityAndPatternCompositionIsRead(t *testing.T) {
	report := resolveComposition(t)
	login := appOf(t, report, "tei.std.login")
	subjectFn := login.Functions[0]
	if subjectFn.ID != "auth.current_subject" {
		t.Fatalf("function=%+v", subjectFn)
	}
	if subjectFn.Injection != "injected" {
		t.Fatalf("function not injected: %+v", subjectFn)
	}
	if len(subjectFn.Composition) != 2 {
		t.Fatalf("composition=%+v", subjectFn.Composition)
	}
	for _, composition := range subjectFn.Composition {
		if composition.Status != "declared" {
			t.Fatalf("composition=%+v", composition)
		}
	}
}

func TestFunctionWithUnknownCapabilityIsNotInjected(t *testing.T) {
	componentsList := compositionComponents()
	componentsList[0].Functions[1].Capability = "auth.session.enqueue"
	report, err := standardcomponent.Resolve(compositionWorld(), componentsList, compositionBindings())
	if err != nil {
		t.Fatal(err)
	}
	if !hasDiagnosticCode(report.Diagnostics, standardcomponent.DiagFunctionCapabilityUnknown) {
		t.Fatalf("missing capability diagnostic: %+v", report.Diagnostics)
	}
	login := appOf(t, report, "tei.std.login")
	for _, fn := range login.Functions {
		if fn.ID == "auth.login" && fn.Injection == "injected" {
			t.Fatalf("function injected with an undeclared capability: %+v", fn)
		}
	}
}

func TestFunctionPatternIntentMismatchIsNamed(t *testing.T) {
	componentsList := compositionComponents()
	// auth.login is a command; the admin pattern it names is a browse pattern.
	componentsList[0].Functions[1].Pattern = "case_workbench.subjects"
	report, err := standardcomponent.Resolve(compositionWorld(), componentsList, compositionBindings())
	if err != nil {
		t.Fatal(err)
	}
	if !hasDiagnosticCode(report.Diagnostics, standardcomponent.DiagFunctionPatternMismatch) {
		t.Fatalf("missing pattern mismatch: %+v", report.Diagnostics)
	}
}

func TestFunctionValidationAttributeMustBeBound(t *testing.T) {
	componentsList := compositionComponents()
	// Point the validation at an attribute the function's output group does
	// not bind: display_name is optional and unbound in this fixture.
	componentsList[0].Functions[1].Validations = []core.CanonicalID{"auth.principal.display_name_present"}
	report, err := standardcomponent.Resolve(compositionWorld(), componentsList, compositionBindings())
	if err != nil {
		t.Fatal(err)
	}
	if !hasDiagnosticCode(report.Diagnostics, standardcomponent.DiagFunctionValidationUnbound) {
		t.Fatalf("missing validation-unbound: %+v", report.Diagnostics)
	}
}

func TestProposalsAreCandidatesWithoutBinding(t *testing.T) {
	report := resolveComposition(t)
	org := appOf(t, report, "tei.std.organization")
	validTo := itemOf(t, org, "assignment", "validTo")
	if validTo.Bound || len(validTo.Proposals) == 0 {
		t.Fatalf("validTo=%+v", validTo)
	}
	if validTo.Status != standardcomponent.StatusPartial {
		t.Fatalf("an unbound optional item must stay partial: %+v", validTo)
	}
	for _, proposal := range validTo.Proposals {
		if proposal.Data != "org.assignment" {
			t.Fatalf("proposal outside the group data: %+v", proposal)
		}
		if proposal.Type != "std.date" {
			t.Fatalf("proposal with wrong type: %+v", proposal)
		}
	}
}

func TestReportIsDeterministicWithComposition(t *testing.T) {
	a, err := json.Marshal(resolveComposition(t))
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(resolveComposition(t))
	if err != nil {
		t.Fatal(err)
	}
	if string(a) != string(b) {
		t.Fatal("composition resolution is not deterministic")
	}
}

func TestContextKindVocabularyIsStable(t *testing.T) {
	kinds := []struct {
		name string
		kind string
	}{
		{"static", standardcomponent.ContextStatic},
		{"semantic", standardcomponent.ContextSemantic},
		{"request", standardcomponent.ContextRequest},
		{"selection", standardcomponent.ContextSelection},
		{"operation", standardcomponent.ContextOperation},
		{"time", standardcomponent.ContextTime},
		{"range", standardcomponent.ContextRange},
		{"granularity", standardcomponent.ContextGranularity},
	}
	for _, tc := range kinds {
		if tc.kind == "" || tc.name != tc.kind {
			t.Fatalf("context kind %q is not its declared word %q", tc.kind, tc.name)
		}
	}
	if len(standardcomponent.ContextKinds) != len(kinds) {
		t.Fatalf("ContextKinds=%v", standardcomponent.ContextKinds)
	}
	// An omitted kind reads as static; it does not become a new vocabulary word.
	if (standardcomponent.ContextItem{}).EffectiveKind() != standardcomponent.ContextStatic {
		t.Fatalf("empty kind did not read as %s", standardcomponent.ContextStatic)
	}
}

func TestCompositionDiagnosticVocabularyIsStable(t *testing.T) {
	codes := []string{
		standardcomponent.DiagBindingAliasUnknown,
		standardcomponent.DiagBindingAliasCycle,
		standardcomponent.DiagBindingAliasUnresolved,
		standardcomponent.DiagBindingAliasAndAttribute,
		standardcomponent.DiagBindingGroupDataMismatch,
		standardcomponent.DiagComponentRequiredUnbound,
		standardcomponent.DiagComponentRequiredVersion,
		standardcomponent.DiagFunctionCapabilityUnknown,
		standardcomponent.DiagFunctionPatternUnknown,
		standardcomponent.DiagFunctionPatternMismatch,
		standardcomponent.DiagFunctionValidationUnknown,
		standardcomponent.DiagFunctionValidationUnbound,
		standardcomponent.DiagItemTypeAliasMismatch,
	}
	for _, code := range codes {
		if code == "" || !strings.HasPrefix(code, "STANDARD_") {
			t.Fatalf("code %q is not in the standard diagnostic namespace", code)
		}
	}
}

func TestAliasCannotUseAnUndeclaredItem(t *testing.T) {
	for _, tc := range []struct {
		name  string
		group string
		item  string
	}{
		{"unknown group", "ghost", "principalId"},
		{"unknown item", "principal", "ghost"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, cross := range []bool{false, true} {
				components := compositionComponents()
				bindings := compositionBindings()
				// A stray binding has the right attribute and type, but its
				// name does not exist in the component declaration.
				bindings[0].Items = append(bindings[0].Items, standardcomponent.ItemBinding{
					Group: tc.group, Item: tc.item, Attribute: "auth.principal.principal_id",
				})
				component, group, item := "tei.std.login", "subject", "subjectId"
				if cross {
					bindings[1].Items[5].Of = "tei.std.login/" + tc.group + "." + tc.item
					component, group, item = "tei.std.organization", "principal", "subjectId"
				} else {
					bindings[0].Items[2].Of = tc.group + "." + tc.item
				}
				report, err := standardcomponent.Resolve(compositionWorld(), components, bindings)
				if err != nil {
					t.Fatal(err)
				}
				got := itemOf(t, appOf(t, report, component), group, item)
				if got.Bound || got.Status != standardcomponent.StatusUnresolved ||
					!hasDiagnosticCode(report.Diagnostics, standardcomponent.DiagBindingAliasUnknown) {
					t.Errorf("cross=%t: undeclared alias target accepted: %+v; diagnostics=%+v", cross, got, report.Diagnostics)
				}
			}
		})
	}
}
