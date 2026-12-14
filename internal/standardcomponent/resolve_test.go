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

func attr(id, typ, role string, required bool) semantic.Attribute {
	return semantic.Attribute{ID: core.MustCanonicalID(id), Symbol: id[strings.LastIndex(id, ".")+1:], TypeRef: core.MustCanonicalID(typ), Role: role, Required: required}
}

// bindingWorld is one synthetic Workspace with the four business areas a
// standard business set usually touches: a principal and a session, a person
// and a role assignment, a case and its transition, and a job and its schedule.
// It is deliberately synthetic; no real provider or accepted meaning is implied.
func bindingWorld() ir.World {
	return ir.World{
		Plugins: []plugin.Definition{
			{ID: "tei.auth.standard", Version: "1.0.0"},
			{ID: "tei.org.standard", Version: "1.0.0"},
			{ID: "tei.workflow.standard", Version: "1.0.0"},
			{ID: "tei.job.standard", Version: "1.0.0"},
		},
		Environments: []environment.Environment{{
			ID: "development",
			Plugins: []environment.ExtensionRequirement{
				{ID: "tei.auth.standard", CompatibleMajor: 1},
				{ID: "tei.org.standard", CompatibleMajor: 1},
				{ID: "tei.workflow.standard", CompatibleMajor: 1},
				{ID: "tei.job.standard", CompatibleMajor: 1},
			},
		}},
		Semantics: []semantic.Namespace{
			{ID: "auth", Data: []semantic.Data{
				{ID: "auth.principal", Attributes: []semantic.Attribute{
					attr("auth.principal.principal_id", "std.identifier", "", true),
					attr("auth.principal.display_name", "std.text", "", false),
				}},
				{ID: "auth.credential", Attributes: []semantic.Attribute{
					attr("auth.credential.principal_id", "std.identifier", "", true),
					attr("auth.credential.secret", "std.text", "credential-secret", true),
				}},
				{ID: "auth.session", Attributes: []semantic.Attribute{
					attr("auth.session.session_id", "std.identifier", "", true),
					attr("auth.session.principal_id", "std.identifier", "", true),
					attr("auth.session.started_at", "std.datetime", "", true),
				}},
			}},
			{ID: "org", Data: []semantic.Data{
				{ID: "org.person", Attributes: []semantic.Attribute{
					attr("org.person.person_id", "std.identifier", "", true),
					attr("org.person.name", "std.text", "", true),
				}},
				{ID: "org.role", Attributes: []semantic.Attribute{
					attr("org.role.role_code", "std.identifier", "", true),
				}},
				{ID: "org.assignment", Attributes: []semantic.Attribute{
					attr("org.assignment.person_id", "std.identifier", "", true),
					attr("org.assignment.role_code", "std.identifier", "", true),
					attr("org.assignment.valid_from", "std.date", "", true),
					attr("org.assignment.valid_to", "std.date", "", false),
				}},
			}},
			{ID: "workflow", Data: []semantic.Data{
				{ID: "workflow.case", Attributes: []semantic.Attribute{
					attr("workflow.case.case_id", "std.identifier", "", true),
					attr("workflow.case.state", "std.text", "", true),
					attr("workflow.case.assignee", "std.identifier", "", false),
				}},
				{ID: "workflow.transition", Attributes: []semantic.Attribute{
					attr("workflow.transition.case_id", "std.identifier", "", true),
					attr("workflow.transition.action", "std.text", "", true),
					attr("workflow.transition.occurred_at", "std.datetime", "", true),
				}},
			}},
			{ID: "job", Data: []semantic.Data{
				{ID: "job.job", Attributes: []semantic.Attribute{
					attr("job.job.job_id", "std.identifier", "", true),
					attr("job.job.kind", "std.text", "", true),
					attr("job.job.payload", "std.text", "", false),
				}},
				{ID: "job.schedule", Attributes: []semantic.Attribute{
					attr("job.schedule.job_id", "std.identifier", "", true),
					attr("job.schedule.due_at", "std.datetime", "", true),
				}},
				{ID: "job.outcome", Attributes: []semantic.Attribute{
					attr("job.outcome.job_id", "std.identifier", "", true),
					attr("job.outcome.state", "std.text", "", true),
					attr("job.outcome.finished_at", "std.datetime", "", false),
				}},
			}},
		},
		Applications: []application.Application{{
			ID:           "case_workbench",
			SemanticUses: []core.CanonicalID{"auth", "org", "workflow", "job"},
			Databases: []application.DatabaseRequirement{
				{Alias: "main", TargetDatabase: "case_core", Access: database.AccessReadWrite},
				{Alias: "scheduler", TargetDatabase: "job_core", Access: database.AccessRead},
			},
		}},
	}
}

func components() []standardcomponent.Component {
	return []standardcomponent.Component{
		{
			ID: "tei.std.login", Version: "1.0.0", Plugin: "tei.auth.standard", PluginVersion: "1.0.0", Kind: "login",
			ItemGroups: []standardcomponent.ItemGroup{
				{Name: "principal", Items: []standardcomponent.Item{
					{Name: "principalId", Type: "std.identifier", Required: true},
					{Name: "displayName", Type: "std.text"},
				}},
				{Name: "credential", Items: []standardcomponent.Item{
					{Name: "principalId", Type: "std.identifier", Required: true},
					{Name: "secret", Type: "std.text", Role: "credential-secret", Required: true},
				}},
				{Name: "session", Items: []standardcomponent.Item{
					{Name: "sessionId", Type: "std.identifier", Required: true},
					{Name: "principalId", Type: "std.identifier", Required: true},
					{Name: "startedAt", Type: "std.datetime", Required: true},
				}},
			},
			Context: []standardcomponent.ContextItem{
				{Name: "application"}, {Name: "database-alias"}, {Name: "clock"},
			},
			Functions: []standardcomponent.Function{
				{ID: "auth.login", Intent: "command", Input: "credential", Output: "session", Context: []string{"application", "database-alias", "clock"}},
				{ID: "auth.current_subject", Intent: "query", Output: "principal", Context: []string{"application"}},
			},
		},
		{
			ID: "tei.std.organization", Version: "1.0.0", Plugin: "tei.org.standard", PluginVersion: "1.0.0", Kind: "organization",
			ItemGroups: []standardcomponent.ItemGroup{
				{Name: "person", Items: []standardcomponent.Item{
					{Name: "personId", Type: "std.identifier", Required: true},
					{Name: "name", Type: "std.text", Required: true},
				}},
				{Name: "assignment", Items: []standardcomponent.Item{
					{Name: "personId", Type: "std.identifier", Required: true},
					{Name: "roleCode", Type: "std.identifier", Required: true},
					{Name: "validFrom", Type: "std.date", Required: true},
					{Name: "validTo", Type: "std.date"},
				}},
			},
			Context: []standardcomponent.ContextItem{{Name: "application"}, {Name: "semantic-scope"}},
			Functions: []standardcomponent.Function{
				{ID: "org.assign", Intent: "command", Input: "assignment", Output: "assignment", Context: []string{"application", "semantic-scope"}},
				{ID: "org.person", Intent: "query", Output: "person"},
			},
		},
		{
			ID: "tei.std.workflow", Version: "1.0.0", Plugin: "tei.workflow.standard", PluginVersion: "1.0.0", Kind: "workflow",
			ItemGroups: []standardcomponent.ItemGroup{
				{Name: "case", Items: []standardcomponent.Item{
					{Name: "caseId", Type: "std.identifier", Required: true},
					{Name: "state", Type: "std.text", Required: true},
					{Name: "assignee", Type: "std.identifier"},
				}},
				{Name: "transition", Items: []standardcomponent.Item{
					{Name: "caseId", Type: "std.identifier", Required: true},
					{Name: "action", Type: "std.text", Required: true},
					{Name: "occurredAt", Type: "std.datetime", Required: true},
				}},
			},
			Context: []standardcomponent.ContextItem{{Name: "application"}, {Name: "principal"}},
			Functions: []standardcomponent.Function{
				{ID: "workflow.submit", Intent: "command", Input: "transition", Output: "case", Context: []string{"application", "principal"}},
				{ID: "workflow.case", Intent: "query", Output: "case"},
			},
		},
		{
			ID: "tei.std.job", Version: "1.0.0", Plugin: "tei.job.standard", PluginVersion: "1.0.0", Kind: "job",
			ItemGroups: []standardcomponent.ItemGroup{
				{Name: "job", Items: []standardcomponent.Item{
					{Name: "jobId", Type: "std.identifier", Required: true},
					{Name: "kind", Type: "std.text", Required: true},
					{Name: "payload", Type: "std.text"},
				}},
				{Name: "schedule", Items: []standardcomponent.Item{
					{Name: "jobId", Type: "std.identifier", Required: true},
					{Name: "dueAt", Type: "std.datetime", Required: true},
				}},
				{Name: "outcome", Items: []standardcomponent.Item{
					{Name: "jobId", Type: "std.identifier", Required: true},
					{Name: "state", Type: "std.text", Required: true},
					{Name: "finishedAt", Type: "std.datetime"},
				}},
			},
			Context: []standardcomponent.ContextItem{{Name: "application"}, {Name: "database-alias"}, {Name: "clock"}},
			Functions: []standardcomponent.Function{
				{ID: "job.enqueue", Intent: "job", Input: "job", Output: "schedule", Context: []string{"application", "database-alias", "clock"}},
				{ID: "job.outcome", Intent: "query", Output: "outcome", Context: []string{"application"}},
			},
		},
	}
}

func resolvedBindings() []standardcomponent.Binding {
	return []standardcomponent.Binding{
		{
			Application: "case_workbench", Component: "tei.std.login", Version: "1.0.0",
			Items: []standardcomponent.ItemBinding{
				{Group: "principal", Item: "principalId", Attribute: "auth.principal.principal_id"},
				{Group: "principal", Item: "displayName", Attribute: "auth.principal.display_name"},
				{Group: "credential", Item: "principalId", Attribute: "auth.credential.principal_id"},
				{Group: "credential", Item: "secret", Attribute: "auth.credential.secret"},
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
				{Group: "assignment", Item: "validTo", Attribute: "org.assignment.valid_to"},
			},
		},
		{
			Application: "case_workbench", Component: "tei.std.workflow", Version: "1.0.0",
			Items: []standardcomponent.ItemBinding{
				{Group: "case", Item: "caseId", Attribute: "workflow.case.case_id"},
				{Group: "case", Item: "state", Attribute: "workflow.case.state"},
				{Group: "case", Item: "assignee", Attribute: "workflow.case.assignee"},
				{Group: "transition", Item: "caseId", Attribute: "workflow.transition.case_id"},
				{Group: "transition", Item: "action", Attribute: "workflow.transition.action"},
				{Group: "transition", Item: "occurredAt", Attribute: "workflow.transition.occurred_at"},
			},
			Context: []standardcomponent.ContextBinding{{Name: "principal", Value: "session.principal"}},
		},
		{
			Application: "case_workbench", Component: "tei.std.job", Version: "1.0.0",
			Items: []standardcomponent.ItemBinding{
				{Group: "job", Item: "jobId", Attribute: "job.job.job_id"},
				{Group: "job", Item: "kind", Attribute: "job.job.kind"},
				{Group: "job", Item: "payload", Attribute: "job.job.payload"},
				{Group: "schedule", Item: "jobId", Attribute: "job.schedule.job_id"},
				{Group: "schedule", Item: "dueAt", Attribute: "job.schedule.due_at"},
				{Group: "outcome", Item: "jobId", Attribute: "job.outcome.job_id"},
				{Group: "outcome", Item: "state", Attribute: "job.outcome.state"},
				{Group: "outcome", Item: "finishedAt", Attribute: "job.outcome.finished_at"},
			},
			Context: []standardcomponent.ContextBinding{
				{Name: "database-alias", Value: "scheduler"},
				{Name: "clock", Value: "clock.utc"},
			},
		},
	}
}

func resolve(t *testing.T) standardcomponent.Report {
	t.Helper()
	report, err := standardcomponent.Resolve(bindingWorld(), components(), resolvedBindings())
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	return report
}

func bindingOf(t *testing.T, report standardcomponent.Report, component string) standardcomponent.ApplicationBinding {
	t.Helper()
	for _, app := range report.Applications {
		if string(app.Component) == component {
			return app
		}
	}
	t.Fatalf("no binding for %s in %+v", component, report.Applications)
	return standardcomponent.ApplicationBinding{}
}

func TestResolveBindsFourStandardBusinessComponents(t *testing.T) {
	report := resolve(t)
	if len(report.Applications) != 4 {
		t.Fatalf("applications=%d, want 4", len(report.Applications))
	}
	for _, component := range []string{"tei.std.login", "tei.std.organization", "tei.std.workflow", "tei.std.job"} {
		app := bindingOf(t, report, component)
		if app.Status != standardcomponent.StatusResolved {
			t.Fatalf("%s status=%s groups=%+v context=%+v functions=%+v diagnostics=%+v",
				component, app.Status, app.ItemGroups, app.Context, app.Functions, report.Diagnostics)
		}
		if app.Application != "case_workbench" {
			t.Fatalf("%s application=%s", component, app.Application)
		}
		if len(app.Functions) != 2 {
			t.Fatalf("%s functions=%d, want 2", component, len(app.Functions))
		}
		for _, fn := range app.Functions {
			if fn.Injection != "injected" || fn.Status != standardcomponent.StatusResolved {
				t.Fatalf("%s function %s injection=%s status=%s reason=%s", component, fn.ID, fn.Injection, fn.Status, fn.Reason)
			}
		}
	}
	if len(report.Diagnostics) != 0 {
		t.Fatalf("unexpected diagnostics: %+v", report.Diagnostics)
	}
}

func TestInjectedLoginFunctionCarriesItemGroupsAndContext(t *testing.T) {
	report := resolve(t)
	login := bindingOf(t, report, "tei.std.login")
	loginFn := login.Functions[0]
	if loginFn.ID != "auth.login" || loginFn.Intent != "command" {
		t.Fatalf("login function=%+v", loginFn)
	}
	if len(loginFn.Inputs) != 2 || len(loginFn.Outputs) != 3 {
		t.Fatalf("login inputs=%+v outputs=%+v", loginFn.Inputs, loginFn.Outputs)
	}
	if loginFn.Inputs[1].Attribute != "auth.credential.secret" || loginFn.Inputs[1].Type != "std.text" {
		t.Fatalf("credential item not bound: %+v", loginFn.Inputs[1])
	}
	if len(loginFn.Context) != 3 {
		t.Fatalf("login context=%+v", loginFn.Context)
	}
	if loginFn.Context[1].Name != "database-alias" || loginFn.Context[1].Value != "main" || loginFn.Context[1].Source != "binding" {
		t.Fatalf("database-alias context=%+v", loginFn.Context[1])
	}
	if loginFn.Context[0].Name != "application" || loginFn.Context[0].Value != "case_workbench" || loginFn.Context[0].Source != "application" {
		t.Fatalf("application context=%+v", loginFn.Context[0])
	}
	if loginFn.Context[2].Name != "clock" || loginFn.Context[2].Value != "clock.utc" {
		t.Fatalf("clock context=%+v", loginFn.Context[2])
	}
}

func TestOrganizationUsesTheApplicationSemanticScope(t *testing.T) {
	report := resolve(t)
	org := bindingOf(t, report, "tei.std.organization")
	for _, ctx := range org.Context {
		if ctx.Name == "semantic-scope" {
			if ctx.Value != "auth,org,workflow,job" || ctx.Source != "application" {
				t.Fatalf("semantic scope=%+v", ctx)
			}
			return
		}
	}
	t.Fatal("organization binding has no semantic-scope context")
}

func removeBindingItem(bindings []standardcomponent.Binding, component, group, item string) {
	for i := range bindings {
		if string(bindings[i].Component) != component {
			continue
		}
		kept := bindings[i].Items[:0]
		for _, binding := range bindings[i].Items {
			if binding.Group == group && binding.Item == item {
				continue
			}
			kept = append(kept, binding)
		}
		bindings[i].Items = kept
	}
}

func TestOptionalItemsStayUnboundWithoutBlockingInjection(t *testing.T) {
	world := bindingWorld()
	componentsList := components()
	bindings := resolvedBindings()
	removeBindingItem(bindings, "tei.std.login", "principal", "displayName")
	removeBindingItem(bindings, "tei.std.organization", "assignment", "validTo")
	report, err := standardcomponent.Resolve(world, componentsList, bindings)
	if err != nil {
		t.Fatal(err)
	}
	login := bindingOf(t, report, "tei.std.login")
	if login.Status != standardcomponent.StatusPartial {
		t.Fatalf("login status=%s, want partial after dropping only the optional displayName", login.Status)
	}
	for _, fn := range login.Functions {
		if fn.Injection != "injected" {
			t.Fatalf("optional unbound item blocked login function: %+v", fn)
		}
	}
	org := bindingOf(t, report, "tei.std.organization")
	if org.Status != standardcomponent.StatusPartial {
		t.Fatalf("organization status=%s, want partial after dropping optional validTo", org.Status)
	}
	for _, fn := range org.Functions {
		if fn.Injection != "injected" {
			t.Fatalf("optional unbound item blocked org function: %+v", fn)
		}
	}
}

func TestRequiredItemUnboundIsReportedNotTreatedAsEmpty(t *testing.T) {
	componentsList := components()
	bindings := resolvedBindings()
	removeBindingItem(bindings, "tei.std.workflow", "case", "state")
	report, err := standardcomponent.Resolve(bindingWorld(), componentsList, bindings)
	if err != nil {
		t.Fatal(err)
	}
	workflow := bindingOf(t, report, "tei.std.workflow")
	if workflow.Status != standardcomponent.StatusUnresolved {
		t.Fatalf("workflow status=%s", workflow.Status)
	}
	if !hasDiagnosticCode(report.Diagnostics, standardcomponent.DiagRequiredItemUnbound) {
		t.Fatalf("missing required item diagnostic: %+v", report.Diagnostics)
	}
	for _, fn := range workflow.Functions {
		if fn.ID == "workflow.case" && fn.Injection == "injected" {
			t.Fatalf("query injected with unresolved output group: %+v", fn)
		}
		if fn.ID == "workflow.submit" && fn.Injection == "injected" {
			t.Fatalf("command injected with unresolved output group: %+v", fn)
		}
	}
}

func TestTypeMismatchUsesExactSemanticType(t *testing.T) {
	componentsList := components()
	for i := range componentsList {
		if componentsList[i].ID == "tei.std.job" {
			componentsList[i].ItemGroups[0].Items[1].Type = "std.identifier"
		}
	}
	report, err := standardcomponent.Resolve(bindingWorld(), componentsList, resolvedBindings())
	if err != nil {
		t.Fatal(err)
	}
	job := bindingOf(t, report, "tei.std.job")
	if job.Status != standardcomponent.StatusUnresolved {
		t.Fatalf("job status=%s", job.Status)
	}
	if !hasDiagnosticCode(report.Diagnostics, standardcomponent.DiagItemTypeMismatch) {
		t.Fatalf("missing type mismatch: %+v", report.Diagnostics)
	}
}

func TestAttributeOutsideApplicationScopeIsRejected(t *testing.T) {
	componentsList := components()
	bindings := resolvedBindings()
	for i := range bindings {
		if bindings[i].Component == "tei.std.workflow" {
			bindings[i].Items[0].Attribute = "customer.customer_id" // not in the manifest's World at all
		}
	}
	report, err := standardcomponent.Resolve(bindingWorld(), componentsList, bindings)
	if err != nil {
		t.Fatal(err)
	}
	workflow := bindingOf(t, report, "tei.std.workflow")
	if workflow.Status != standardcomponent.StatusUnresolved {
		t.Fatalf("workflow status=%s", workflow.Status)
	}
	if !hasDiagnosticCode(report.Diagnostics, standardcomponent.DiagUnknownAttribute) {
		t.Fatalf("missing unknown attribute: %+v", report.Diagnostics)
	}
}

func TestContextDatabaseAliasMustBeDeclared(t *testing.T) {
	componentsList := components()
	bindings := resolvedBindings()
	for i := range bindings {
		if bindings[i].Component == "tei.std.login" {
			for j := range bindings[i].Context {
				if bindings[i].Context[j].Name == "database-alias" {
					bindings[i].Context[j].Value = "missing_alias"
				}
			}
		}
	}
	report, err := standardcomponent.Resolve(bindingWorld(), componentsList, bindings)
	if err != nil {
		t.Fatal(err)
	}
	login := bindingOf(t, report, "tei.std.login")
	if login.Status != standardcomponent.StatusUnresolved {
		t.Fatalf("login status=%s", login.Status)
	}
	if !hasDiagnosticCode(report.Diagnostics, standardcomponent.DiagContextAliasUnknown) {
		t.Fatalf("missing alias diagnostic: %+v", report.Diagnostics)
	}
	for _, fn := range login.Functions {
		if fn.ID == "auth.login" && fn.Injection == "injected" {
			t.Fatalf("login command injected with an unknown database alias: %+v", fn)
		}
	}
}

func TestUnknownComponentAndVersionAreNamed(t *testing.T) {
	componentsList := components()
	bindings := []standardcomponent.Binding{{
		Application: "case_workbench", Component: "tei.std.unknown", Version: "1.0.0",
		Items: []standardcomponent.ItemBinding{{Group: "x", Item: "y", Attribute: "auth.principal.principal_id"}},
	}}
	report, err := standardcomponent.Resolve(bindingWorld(), componentsList, bindings)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Applications) != 1 || report.Applications[0].Status != standardcomponent.StatusUnresolved {
		t.Fatalf("applications=%+v", report.Applications)
	}
	if !hasDiagnosticCode(report.Diagnostics, standardcomponent.DiagUnknownComponent) {
		t.Fatalf("missing unknown component: %+v", report.Diagnostics)
	}

	bindings[0].Component = "tei.std.login"
	bindings[0].Version = "2.0.0"
	report, err = standardcomponent.Resolve(bindingWorld(), componentsList, bindings)
	if err != nil {
		t.Fatal(err)
	}
	if !hasDiagnosticCode(report.Diagnostics, standardcomponent.DiagComponentVersionMismatch) {
		t.Fatalf("missing version mismatch: %+v", report.Diagnostics)
	}
}

func TestDuplicateContainerAndItemBindingsAreReported(t *testing.T) {
	componentsList := components()
	bindings := resolvedBindings()
	bindings = append(bindings, bindings[0])
	report, err := standardcomponent.Resolve(bindingWorld(), componentsList, bindings)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Applications) != 4 {
		t.Fatalf("applications=%d, want one report per pair", len(report.Applications))
	}
	if !hasDiagnosticCode(report.Diagnostics, standardcomponent.DiagBindingDuplicate) {
		t.Fatalf("missing duplicate binding: %+v", report.Diagnostics)
	}

	bindings = resolvedBindings()
	for i := range bindings {
		if bindings[i].Component == "tei.std.login" {
			bindings[i].Items = append(bindings[i].Items, bindings[i].Items[0])
		}
	}
	report, err = standardcomponent.Resolve(bindingWorld(), componentsList, bindings)
	if err != nil {
		t.Fatal(err)
	}
	if !hasDiagnosticCode(report.Diagnostics, standardcomponent.DiagBindingDuplicate) {
		t.Fatalf("missing duplicate item binding: %+v", report.Diagnostics)
	}
}

func TestUnknownItemAndGroupAreReportedWithoutInventingBinding(t *testing.T) {
	componentsList := components()
	bindings := resolvedBindings()
	bindings[0].Items = append(bindings[0].Items, standardcomponent.ItemBinding{Group: "principal", Item: "missing", Attribute: "auth.principal.principal_id"})
	bindings[0].Items = append(bindings[0].Items, standardcomponent.ItemBinding{Group: "missing_group", Item: "x", Attribute: "auth.principal.principal_id"})
	report, err := standardcomponent.Resolve(bindingWorld(), componentsList, bindings)
	if err != nil {
		t.Fatal(err)
	}
	if !hasDiagnosticCode(report.Diagnostics, standardcomponent.DiagUnknownGroup) {
		t.Fatalf("missing unknown group: %+v", report.Diagnostics)
	}
	if !hasDiagnosticCode(report.Diagnostics, standardcomponent.DiagUnknownItem) {
		t.Fatalf("missing unknown item: %+v", report.Diagnostics)
	}
	if bindingOf(t, report, "tei.std.login").Status != standardcomponent.StatusUnresolved {
		t.Fatalf("a binding with an unknown item row must not be reported resolved: %+v", bindingOf(t, report, "tei.std.login"))
	}
}

func TestReportIsDeterministic(t *testing.T) {
	first := resolve(t)
	second := resolve(t)
	a, err := json.Marshal(first)
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(second)
	if err != nil {
		t.Fatal(err)
	}
	if string(a) != string(b) {
		t.Fatal("resolution is not deterministic")
	}
}

func TestPluginAssociationIsReadFromDeclarationsNotSelection(t *testing.T) {
	report := resolve(t)
	login := bindingOf(t, report, "tei.std.login")
	if login.PluginAssociation.State != standardcomponent.PluginDeclared {
		t.Fatalf("plugin association=%+v", login.PluginAssociation)
	}
	if !login.PluginAssociation.Selected || len(login.PluginAssociation.SelectedEnvironments) != 1 ||
		login.PluginAssociation.SelectedEnvironments[0] != "development" {
		t.Fatalf("selection=%+v", login.PluginAssociation)
	}
	if login.PluginAssociation.DeclaredVersion != "1.0.0" || login.PluginAssociation.ExpectedVersion != "1.0.0" {
		t.Fatalf("versions=%+v", login.PluginAssociation)
	}
}

func TestAbsentPluginIsReportedWithoutBlockingTheBinding(t *testing.T) {
	world := bindingWorld()
	world.Plugins = world.Plugins[1:] // drop tei.auth.standard
	report, err := standardcomponent.Resolve(world, components(), resolvedBindings())
	if err != nil {
		t.Fatal(err)
	}
	login := bindingOf(t, report, "tei.std.login")
	if login.PluginAssociation.State != standardcomponent.PluginAbsent {
		t.Fatalf("plugin association=%+v", login.PluginAssociation)
	}
	if login.Status != standardcomponent.StatusResolved {
		t.Fatalf("an absent plugin must not turn a declaration-level binding unresolved: %s", login.Status)
	}
}

func TestPluginVersionMismatchIsVisibleWithoutRewritingTheBinding(t *testing.T) {
	componentsList := components()
	for i := range componentsList {
		if componentsList[i].ID == "tei.std.login" {
			componentsList[i].PluginVersion = "2.0.0"
		}
	}
	report, err := standardcomponent.Resolve(bindingWorld(), componentsList, resolvedBindings())
	if err != nil {
		t.Fatal(err)
	}
	login := bindingOf(t, report, "tei.std.login")
	if login.PluginAssociation.State != standardcomponent.PluginVersionMismatch {
		t.Fatalf("plugin association=%+v", login.PluginAssociation)
	}
	if login.PluginAssociation.Selected {
		t.Fatalf("a major-2 component must not read a major-1 environment selection as its own: %+v", login.PluginAssociation)
	}
}

func TestUnresolvedBindingStillKeepsTheEmptyReportSlices(t *testing.T) {
	report, err := standardcomponent.Resolve(bindingWorld(), components(), []standardcomponent.Binding{{
		Application: "absent_application", Component: "tei.std.login", Version: "1.0.0",
		Items: []standardcomponent.ItemBinding{{Group: "principal", Item: "principalId", Attribute: "auth.principal.principal_id"}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Applications) != 1 {
		t.Fatalf("applications=%d", len(report.Applications))
	}
	app := report.Applications[0]
	if app.Status != standardcomponent.StatusUnresolved {
		t.Fatalf("status=%s", app.Status)
	}
	if app.ItemGroups == nil || app.Context == nil || app.Functions == nil {
		t.Fatalf("a report must state empty slices, not null: %+v", app)
	}
}

func TestReportStatesItsAuthorityLimits(t *testing.T) {
	report := resolve(t)
	if len(report.AuthorityLimits) == 0 {
		t.Fatal("report must state what it does not claim")
	}
	for _, want := range []string{"does not select", "not a runtime capability"} {
		found := false
		for _, limit := range report.AuthorityLimits {
			if strings.Contains(limit, want) {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("authority limits do not mention %q: %+v", want, report.AuthorityLimits)
		}
	}
}

func TestComponentValidationRejectsIncompleteDeclarations(t *testing.T) {
	cases := []struct {
		name string
		edit func(*standardcomponent.Component)
		code string
	}{
		{"no-group", func(c *standardcomponent.Component) { c.ItemGroups = nil }, standardcomponent.DiagComponentInvalid},
		{"no-type-or-role", func(c *standardcomponent.Component) {
			c.ItemGroups[0].Items[0].Type = ""
			c.ItemGroups[0].Items[0].Role = ""
		}, standardcomponent.DiagComponentInvalid},
		{"unknown-function-group", func(c *standardcomponent.Component) { c.Functions[0].Input = "absent" }, standardcomponent.DiagComponentInvalid},
		{"bad-version", func(c *standardcomponent.Component) { c.Version = "1.0" }, standardcomponent.DiagComponentInvalid},
		{"bad-kind", func(c *standardcomponent.Component) { c.Kind = "Login" }, standardcomponent.DiagComponentInvalid},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			component := components()[0]
			tc.edit(&component)
			errors := standardcomponent.ValidateComponent(component)
			if len(errors) == 0 {
				t.Fatal("invalid component was accepted")
			}
			found := false
			for _, err := range errors {
				if err.Code == tc.code {
					found = true
				}
			}
			if !found {
				t.Fatalf("want %s, got %+v", tc.code, errors)
			}
		})
	}
}

func TestUnknownKindIsReportedButNotRejected(t *testing.T) {
	component := components()[0]
	component.Kind = "asset-transfer"
	report, err := standardcomponent.Resolve(bindingWorld(), []standardcomponent.Component{component}, resolvedBindings()[:1])
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Diagnostics) != 0 {
		t.Fatalf("unknown kind must not be a validation error: %+v", report.Diagnostics)
	}
	if len(report.Applications) != 1 || !report.Applications[0].UnknownKind {
		t.Fatalf("unknown kind not reported: %+v", report.Applications)
	}
}

func TestMultipleComponentVersionsAreSelectedByTheBindingVersion(t *testing.T) {
	componentsList := components()
	newer := componentsList[0]
	newer.Version = "2.0.0"
	newer.PluginVersion = "2.0.0"
	// A later version may change an optional item without changing the identity.
	// Copy the item-group slice first: a Component value shares its nested slices.
	newer.ItemGroups = append([]standardcomponent.ItemGroup(nil), newer.ItemGroups...)
	newer.ItemGroups[0].Items = append([]standardcomponent.Item(nil), newer.ItemGroups[0].Items...)
	newer.ItemGroups[0].Items[1].Name = "preferredName"
	componentsList = append(componentsList, newer)

	world := bindingWorld()
	world.Plugins = append(world.Plugins, plugin.Definition{ID: "tei.auth.standard", Version: "2.0.0"})

	oldBinding := resolvedBindings()[0]
	oldBinding.Version = "1.0.0"
	report, err := standardcomponent.Resolve(world, componentsList, []standardcomponent.Binding{oldBinding})
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Applications) != 1 || report.Applications[0].Status != standardcomponent.StatusResolved {
		t.Fatalf("version 1 binding did not resolve: %+v diagnostics=%+v", report.Applications, report.Diagnostics)
	}
	if report.Applications[0].ComponentVersion != "1.0.0" {
		t.Fatalf("componentVersion=%s, want 1.0.0", report.Applications[0].ComponentVersion)
	}

	newBinding := oldBinding
	newBinding.Version = "2.0.0"
	newBinding.Items = append([]standardcomponent.ItemBinding(nil), oldBinding.Items...)
	for i := range newBinding.Items {
		if newBinding.Items[i].Group == "principal" && newBinding.Items[i].Item == "displayName" {
			newBinding.Items[i].Item = "preferredName"
		}
	}
	report, err = standardcomponent.Resolve(world, componentsList, []standardcomponent.Binding{newBinding})
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Applications) != 1 || report.Applications[0].Status != standardcomponent.StatusResolved {
		t.Fatalf("version 2 binding did not resolve: %+v diagnostics=%+v", report.Applications, report.Diagnostics)
	}
	if report.Applications[0].ComponentVersion != "2.0.0" {
		t.Fatalf("componentVersion=%s, want 2.0.0", report.Applications[0].ComponentVersion)
	}
}

func TestBindingWithoutAVersionResolvesTheOnlyVersion(t *testing.T) {
	binding := resolvedBindings()[0]
	binding.Version = ""
	report, err := standardcomponent.Resolve(bindingWorld(), components(), []standardcomponent.Binding{binding})
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Applications) != 1 || report.Applications[0].Status != standardcomponent.StatusResolved ||
		report.Applications[0].ComponentVersion != "1.0.0" || len(report.Diagnostics) != 0 {
		t.Fatalf("a single version must resolve without a diagnostic: %+v", report)
	}
}

func TestBindingWithoutAVersionIsRefusedWhenSeveralVersionsExist(t *testing.T) {
	componentsList := components()
	newer := componentsList[0]
	newer.Version = "2.0.0"
	newer.PluginVersion = "2.0.0"
	componentsList = append(componentsList, newer)

	binding := resolvedBindings()[0]
	binding.Version = ""
	report, err := standardcomponent.Resolve(bindingWorld(), componentsList, []standardcomponent.Binding{binding})
	if err != nil {
		t.Fatal(err)
	}
	if !hasDiagnosticCode(report.Diagnostics, standardcomponent.DiagComponentVersionMismatch) {
		t.Fatalf("missing ambiguity diagnostic: %+v", report.Diagnostics)
	}
	if len(report.Applications) != 1 || report.Applications[0].Status != standardcomponent.StatusUnresolved {
		t.Fatalf("ambiguous version must not resolve: %+v", report.Applications)
	}
}

func TestDiagnosticVocabularyIsStable(t *testing.T) {
	codes := []struct {
		name string
		code string
	}{
		{"component invalid", standardcomponent.DiagComponentInvalid},
		{"component duplicate", standardcomponent.DiagComponentDuplicate},
		{"unknown application", standardcomponent.DiagUnknownApplication},
		{"unknown component", standardcomponent.DiagUnknownComponent},
		{"version mismatch", standardcomponent.DiagComponentVersionMismatch},
		{"binding duplicate", standardcomponent.DiagBindingDuplicate},
		{"unknown group", standardcomponent.DiagUnknownGroup},
		{"unknown item", standardcomponent.DiagUnknownItem},
		{"unknown attribute", standardcomponent.DiagUnknownAttribute},
		{"attribute outside scope", standardcomponent.DiagAttributeOutsideScope},
		{"item type mismatch", standardcomponent.DiagItemTypeMismatch},
		{"item role mismatch", standardcomponent.DiagItemRoleMismatch},
		{"required item unbound", standardcomponent.DiagRequiredItemUnbound},
		{"unknown context", standardcomponent.DiagContextUnknown},
		{"required context unbound", standardcomponent.DiagContextRequiredUnbound},
		{"unknown database alias", standardcomponent.DiagContextAliasUnknown},
		{"application mismatch", standardcomponent.DiagContextApplicationMismatch},
		{"semantic scope mismatch", standardcomponent.DiagContextScopeMismatch},
		{"function group unresolved", standardcomponent.DiagFunctionGroupUnresolved},
		{"function context unresolved", standardcomponent.DiagFunctionContextUnresolved},
		{"items unspecified", standardcomponent.DiagBindingItemsUnspecified},
	}
	for _, tc := range codes {
		if tc.code == "" {
			t.Fatalf("%s has an empty code", tc.name)
		}
	}
}

func TestMultiplicityAndStatusVocabulary(t *testing.T) {
	if standardcomponent.MultiplicityOne != "one" ||
		standardcomponent.MultiplicityOptional != "optional" ||
		standardcomponent.MultiplicityList != "list" {
		t.Fatalf("multiplicity vocabulary changed: %v", standardcomponent.Multiplicities)
	}
	for _, m := range standardcomponent.Multiplicities {
		if !m.Valid() {
			t.Fatalf("declared multiplicity %s is not Valid()", m)
		}
	}
	if standardcomponent.StatusResolved != "resolved" ||
		standardcomponent.StatusPartial != "partial" ||
		standardcomponent.StatusUnresolved != "unresolved" {
		t.Fatal("status vocabulary changed")
	}
	if standardcomponent.PluginDeclared != "declared" ||
		standardcomponent.PluginAbsent != "absent" ||
		standardcomponent.PluginVersionMismatch != "version-mismatch" {
		t.Fatal("plugin association vocabulary changed")
	}
}

func TestSchemaVersionIsReportedLiterally(t *testing.T) {
	const want = "tei.standard-components/v0"
	report := resolve(t)
	if report.SchemaVersion != want {
		t.Fatalf("schemaVersion=%q, want %s", report.SchemaVersion, want)
	}
	if standardcomponent.SchemaVersion != want {
		t.Fatalf("declared schemaVersion=%q, want %s", standardcomponent.SchemaVersion, want)
	}
}

func TestDuplicateComponentDeclarationMakesBothUnused(t *testing.T) {
	componentsList := components()
	duplicate := componentsList[0]
	componentsList = append(componentsList, duplicate)
	report, err := standardcomponent.Resolve(bindingWorld(), componentsList, resolvedBindings()[:1])
	if err != nil {
		t.Fatal(err)
	}
	if !hasDiagnosticCode(report.Diagnostics, standardcomponent.DiagComponentDuplicate) {
		t.Fatalf("missing duplicate component: %+v", report.Diagnostics)
	}
	if len(report.Applications) != 1 || report.Applications[0].Status != standardcomponent.StatusUnresolved {
		t.Fatalf("duplicate component must not resolve: %+v", report.Applications)
	}
}

func TestItemRoleMismatchIsRejected(t *testing.T) {
	world := bindingWorld()
	// Give the credential secret a role the component does not ask for.
	for i := range world.Semantics {
		for j := range world.Semantics[i].Data {
			for k := range world.Semantics[i].Data[j].Attributes {
				attr := &world.Semantics[i].Data[j].Attributes[k]
				if attr.ID == "auth.credential.secret" {
					attr.Role = "other-secret"
				}
			}
		}
	}
	report, err := standardcomponent.Resolve(world, components(), resolvedBindings())
	if err != nil {
		t.Fatal(err)
	}
	login := bindingOf(t, report, "tei.std.login")
	if login.Status != standardcomponent.StatusUnresolved {
		t.Fatalf("login status=%s", login.Status)
	}
	if !hasDiagnosticCode(report.Diagnostics, standardcomponent.DiagItemRoleMismatch) {
		t.Fatalf("missing role mismatch: %+v", report.Diagnostics)
	}
}

func TestBindingWithoutItemsIsRefused(t *testing.T) {
	binding := resolvedBindings()[0]
	binding.Items = nil
	report, err := standardcomponent.Resolve(bindingWorld(), components(), []standardcomponent.Binding{binding})
	if err != nil {
		t.Fatal(err)
	}
	if !hasDiagnosticCode(report.Diagnostics, standardcomponent.DiagBindingItemsUnspecified) {
		t.Fatalf("missing items-unspecified: %+v", report.Diagnostics)
	}
}

func TestFunctionContextFailureIsReportedWithTheFunction(t *testing.T) {
	// Remove the workflow principal context: the case groups still resolve,
	// but workflow.submit must not be injected.
	componentsList := components()
	bindings := resolvedBindings()
	for i := range bindings {
		if bindings[i].Component == "tei.std.workflow" {
			bindings[i].Context = nil
		}
	}
	report, err := standardcomponent.Resolve(bindingWorld(), componentsList, bindings)
	if err != nil {
		t.Fatal(err)
	}
	if !hasDiagnosticCode(report.Diagnostics, standardcomponent.DiagFunctionContextUnresolved) {
		t.Fatalf("missing function context diagnostic: %+v", report.Diagnostics)
	}
	for _, fn := range bindingOf(t, report, "tei.std.workflow").Functions {
		if fn.ID == "workflow.submit" && fn.Injection == "injected" {
			t.Fatalf("command injected without its required context: %+v", fn)
		}
	}
}

func TestFunctionGroupFailureIsReportedWithTheFunction(t *testing.T) {
	componentsList := components()
	bindings := resolvedBindings()
	removeBindingItem(bindings, "tei.std.workflow", "case", "state")
	report, err := standardcomponent.Resolve(bindingWorld(), componentsList, bindings)
	if err != nil {
		t.Fatal(err)
	}
	if !hasDiagnosticCode(report.Diagnostics, standardcomponent.DiagFunctionGroupUnresolved) {
		t.Fatalf("missing function group diagnostic: %+v", report.Diagnostics)
	}
}

func hasDiagnosticCode(diagnostics []standardcomponent.Diagnostic, code string) bool {
	for _, diagnostic := range diagnostics {
		if diagnostic.Code == code {
			return true
		}
	}
	return false
}

func hasDiagnostic(diagnostics []standardcomponent.Diagnostic, code, subjectPart string) bool {
	for _, diagnostic := range diagnostics {
		if diagnostic.Code != code {
			continue
		}
		if subjectPart == "" || strings.Contains(diagnostic.Subject, subjectPart) {
			return true
		}
	}
	return false
}

func TestDuplicateBindingsDoNotSelectAnArbitraryVersion(t *testing.T) {
	catalogue := components()
	newer := catalogue[0]
	newer.Version = "2.0.0"
	catalogue = append(catalogue, newer)
	first := resolvedBindings()[0]
	second := resolvedBindings()[0]
	second.Version = "2.0.0"
	for _, bindings := range [][]standardcomponent.Binding{{first, second}, {second, first}} {
		report, err := standardcomponent.Resolve(bindingWorld(), catalogue, bindings)
		if err != nil {
			t.Fatal(err)
		}
		if len(report.Applications) != 1 || !hasDiagnosticCode(report.Diagnostics, standardcomponent.DiagBindingDuplicate) {
			t.Fatalf("expected one refused pair: %+v", report)
		}
		app := report.Applications[0]
		if app.Status != standardcomponent.StatusUnresolved || app.ComponentVersion != "" ||
			app.PluginAssociation != nil || len(app.ItemGroups) != 0 || len(app.Functions) != 0 {
			t.Fatalf("duplicate pair selected a declaration: %+v", app)
		}
	}
}

func TestInvalidBindingStructureCannotInjectFunctions(t *testing.T) {
	for _, tc := range []struct {
		name, code string
		edit       func(*standardcomponent.Binding)
	}{
		{"duplicate item", standardcomponent.DiagBindingDuplicate, func(b *standardcomponent.Binding) {
			item := b.Items[0]
			item.Attribute = "auth.session.session_id"
			b.Items = append(b.Items, item)
		}},
		{"duplicate context", standardcomponent.DiagContextUnknown, func(b *standardcomponent.Binding) {
			b.Context = append(b.Context, standardcomponent.ContextBinding{Name: "clock", Value: "clock.other"})
		}},
		{"empty explicit application", standardcomponent.DiagContextRequiredUnbound, func(b *standardcomponent.Binding) {
			b.Context = append(b.Context, standardcomponent.ContextBinding{Name: "application"})
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			binding := resolvedBindings()[0]
			tc.edit(&binding)
			report, err := standardcomponent.Resolve(bindingWorld(), components(), []standardcomponent.Binding{binding})
			if err != nil {
				t.Fatal(err)
			}
			app := bindingOf(t, report, "tei.std.login")
			if app.Status != standardcomponent.StatusUnresolved || len(app.Functions) != 0 || len(app.ItemGroups) != 0 ||
				!hasDiagnosticCode(report.Diagnostics, tc.code) {
				t.Fatalf("invalid binding was used: %+v", report)
			}
		})
	}
}

func TestRequiredRoleCannotBeInferredFromAnUnlabelledAttribute(t *testing.T) {
	world := bindingWorld()
	for i := range world.Semantics {
		for j := range world.Semantics[i].Data {
			for k := range world.Semantics[i].Data[j].Attributes {
				attr := &world.Semantics[i].Data[j].Attributes[k]
				if attr.ID == "auth.credential.secret" {
					attr.Role = ""
				}
			}
		}
	}
	report, err := standardcomponent.Resolve(world, components(), resolvedBindings()[:1])
	if err != nil {
		t.Fatal(err)
	}
	app := bindingOf(t, report, "tei.std.login")
	if app.Status != standardcomponent.StatusUnresolved || !hasDiagnosticCode(report.Diagnostics, standardcomponent.DiagItemRoleMismatch) {
		t.Fatalf("undeclared role was treated as matched: %+v", report)
	}
	for _, fn := range app.Functions {
		if fn.ID == "auth.login" {
			if fn.Injection != "not-injected" || fn.Status != standardcomponent.StatusUnresolved {
				t.Fatalf("login injected without a declared role: %+v", fn)
			}
			return
		}
	}
	t.Fatal("missing login function report")
}

func TestExplicitSemanticScopeMustMatchTheApplication(t *testing.T) {
	for _, tc := range []struct {
		name, value string
		matches     bool
	}{
		{"same", "auth,org,workflow,job", true},
		{"reordered", "job, workflow, org, auth", true},
		{"subset", "auth,org", false},
		{"superset", "auth,org,workflow,job,foreign", false},
		{"different", "auth,org,workflow,foreign", false},
		{"empty member", "auth,org,workflow,job,", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			binding := resolvedBindings()[1]
			binding.Context = append(binding.Context, standardcomponent.ContextBinding{Name: "semantic-scope", Value: tc.value})
			report, err := standardcomponent.Resolve(bindingWorld(), components(), []standardcomponent.Binding{binding})
			if err != nil {
				t.Fatal(err)
			}
			org := bindingOf(t, report, "tei.std.organization")
			wantStatus, wantInjection := standardcomponent.StatusUnresolved, "not-injected"
			if tc.matches {
				wantStatus, wantInjection = standardcomponent.StatusResolved, "injected"
			}
			if org.Status != wantStatus || hasDiagnosticCode(report.Diagnostics, standardcomponent.DiagContextScopeMismatch) == tc.matches {
				t.Fatalf("unexpected scope resolution: %+v", report)
			}
			foundContext, foundFunction := false, false
			for _, ctx := range org.Context {
				if ctx.Name != "semantic-scope" {
					continue
				}
				foundContext = true
				if tc.matches {
					if ctx.Status != wantStatus || ctx.Source != "application" || ctx.Value != "auth,org,workflow,job" {
						t.Fatalf("matching scope: %+v", ctx)
					}
				} else if ctx.Status != wantStatus || ctx.Source != "binding" || ctx.Value != tc.value || ctx.Reason != "semantic-scope-mismatch" {
					t.Fatalf("conflicting scope was rewritten: %+v", ctx)
				}
			}
			for _, fn := range org.Functions {
				if fn.ID == "org.assign" {
					foundFunction = true
					if fn.Injection != wantInjection || fn.Status != wantStatus {
						t.Fatalf("unexpected function resolution: %+v", fn)
					}
				}
			}
			if !foundContext || !foundFunction {
				t.Fatalf("missing scope or function report: %+v", org)
			}
		})
	}
}

func TestPluginAssociationReadsAllVersionsWithoutChoosingByOrder(t *testing.T) {
	for _, tc := range []struct {
		name, expected, state, declared string
	}{
		{"exact older", "1.0.0", standardcomponent.PluginDeclared, "1.0.0"},
		{"exact newer", "2.0.0", standardcomponent.PluginDeclared, "2.0.0"},
		{"no exact version", "3.0.0", standardcomponent.PluginVersionMismatch, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, versions := range [][]string{{"1.0.0", "2.0.0"}, {"2.0.0", "1.0.0"}} {
				world := bindingWorld()
				world.Plugins = []plugin.Definition{
					{ID: "tei.auth.standard", Version: versions[0]},
					{ID: "tei.auth.standard", Version: versions[1]},
				}
				// Environment requirements are declarations, not actual loaded versions.
				world.Environments[0].Plugins = append(world.Environments[0].Plugins,
					world.Environments[0].Plugins[0])
				catalogue := components()
				catalogue[0].PluginVersion = tc.expected
				report, err := standardcomponent.Resolve(world, catalogue, resolvedBindings()[:1])
				if err != nil {
					t.Fatal(err)
				}
				login := bindingOf(t, report, "tei.std.login")
				a := login.PluginAssociation
				if a == nil || a.State != tc.state || a.DeclaredVersion != tc.declared ||
					strings.Join(a.DeclaredVersions, ",") != "1.0.0,2.0.0" {
					t.Fatalf("unexpected association for %v: %+v", versions, a)
				}
				wantSelected := tc.expected == "1.0.0"
				if a.Selected != wantSelected || (wantSelected && len(a.SelectedEnvironments) != 1) ||
					(!wantSelected && len(a.SelectedEnvironments) != 0) {
					t.Fatalf("unexpected environment requirements: %+v", a)
				}
				if login.Status != standardcomponent.StatusResolved {
					t.Fatalf("plugin declaration reading must not rewrite the binding: %+v", login)
				}
			}
		})
	}
}
