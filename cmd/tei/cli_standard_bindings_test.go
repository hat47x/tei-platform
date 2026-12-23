package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/standardcomponent"
)

func standardBindingFixturePaths(t *testing.T) (workspacePath, componentsPath, bindingsPath string) {
	t.Helper()
	root := filepath.Join("..", "..", "tools", "reference-standard-component-binding", "testdata")
	return filepath.Join(root, "workspace"), filepath.Join(root, "components.json"), filepath.Join(root, "bindings.json")
}

func TestStandardBindingsCommandResolvesTheReferenceFixture(t *testing.T) {
	workspacePath, componentsPath, bindingsPath := standardBindingFixturePaths(t)
	var out bytes.Buffer
	code, err := runStandardBindingsCommand(workspacePath, componentsPath, bindingsPath, "", false, true, &out)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if code != 0 {
		t.Fatalf("exit=%d, want resolved; report=%s", code, out.String())
	}
	var report standardcomponent.Report
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatalf("report is not JSON: %v\n%s", err, out.String())
	}
	if len(report.Applications) != 4 || len(report.Diagnostics) != 0 {
		t.Fatalf("applications=%d diagnostics=%+v", len(report.Applications), report.Diagnostics)
	}
	for _, app := range report.Applications {
		if app.Status != standardcomponent.StatusResolved {
			t.Fatalf("%s status=%s", app.Component, app.Status)
		}
		if app.PluginAssociation.State != standardcomponent.PluginDeclared {
			t.Fatalf("%s plugin state=%s, want declared", app.Component, app.PluginAssociation.State)
		}
		if !app.PluginAssociation.Selected || len(app.PluginAssociation.SelectedEnvironments) != 1 ||
			app.PluginAssociation.SelectedEnvironments[0] != "development" {
			t.Fatalf("%s plugin selection=%+v", app.Component, app.PluginAssociation)
		}
	}
}

func TestStandardBindingsCommandReadsWorkspaceDeclarationsByDefault(t *testing.T) {
	workspacePath := filepath.Join("..", "..", "internal", "workspace", "testdata", "standard-binding-workspace")
	var out bytes.Buffer
	code, err := runStandardBindingsCommand(workspacePath, "", "", "", false, true, &out)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if code != 0 {
		t.Fatalf("exit=%d; report=%s", code, out.String())
	}
	var report standardcomponent.Report
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if len(report.Applications) != 1 || report.Applications[0].Component != "tei.std.login" {
		t.Fatalf("applications=%+v", report.Applications)
	}
	if report.Applications[0].Status != standardcomponent.StatusResolved {
		t.Fatalf("status=%s diagnostics=%+v", report.Applications[0].Status, report.Diagnostics)
	}
}

func TestStandardBindingsCommandReturnsUnresolvedForAnUnboundRequiredItem(t *testing.T) {
	workspacePath, componentsPath, bindingsPath := standardBindingFixturePaths(t)
	content, err := os.ReadFile(bindingsPath)
	if err != nil {
		t.Fatal(err)
	}
	// Drop the workflow case state binding by rewriting the exact fixture.
	broken := strings.Replace(string(content),
		`{"group": "case", "item": "state", "attribute": "workflow.case.state"},`,
		"", 1)
	if broken == string(content) {
		t.Fatal("fixture did not contain the workflow case state binding")
	}
	path := filepath.Join(t.TempDir(), "bindings.json")
	if err := os.WriteFile(path, []byte(broken), 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	code, err := runStandardBindingsCommand(workspacePath, componentsPath, path, "", false, false, &out)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if code != 1 {
		t.Fatalf("exit=%d, want unresolved exit 1", code)
	}
	var report standardcomponent.Report
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), standardcomponent.DiagRequiredItemUnbound) {
		t.Fatalf("report does not name the required-item diagnostic: %s", out.String())
	}
}

func TestStandardBindingsCommandReadsTheIndividualizationExample(t *testing.T) {
	workspacePath := filepath.Join("..", "..", "examples", "standard-components")
	var out bytes.Buffer
	code, err := runStandardBindingsCommand(workspacePath, "", "", "", false, true, &out)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if code != 0 {
		t.Fatalf("exit=%d, want 0 because partial is not unresolved; report=%s", code, out.String())
	}
	var report standardcomponent.Report
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if len(report.Applications) != 2 || len(report.Diagnostics) != 0 {
		t.Fatalf("applications=%d diagnostics=%+v", len(report.Applications), report.Diagnostics)
	}
	statuses := map[string]string{}
	for _, app := range report.Applications {
		statuses[string(app.Application)] = app.Status
	}
	if statuses["portal"] != standardcomponent.StatusResolved {
		t.Fatalf("portal status=%s", statuses["portal"])
	}
	if statuses["back_office"] != standardcomponent.StatusPartial {
		t.Fatalf("back_office status=%s", statuses["back_office"])
	}
}

func TestStandardBindingsCommandReadsTheCompositionExample(t *testing.T) {
	workspacePath := filepath.Join("..", "..", "examples", "standard-component-composition")
	var out bytes.Buffer
	code, err := runStandardBindingsCommand(workspacePath, "", "", "", false, true, &out)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if code != 0 {
		t.Fatalf("exit=%d, want 0; report=%s", code, out.String())
	}
	var report standardcomponent.Report
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if len(report.Diagnostics) != 0 {
		t.Fatalf("diagnostics=%+v", report.Diagnostics)
	}
	if len(report.Applications) != 3 {
		t.Fatalf("applications=%d, want login, organization and approval", len(report.Applications))
	}
	for _, app := range report.Applications {
		switch app.Component {
		case "tei.std.login":
			if app.Status != standardcomponent.StatusResolved {
				t.Fatalf("login status=%s", app.Status)
			}
		case "tei.std.organization":
			if app.Status != standardcomponent.StatusPartial {
				t.Fatalf("organization status=%s, want partial for the unbound optional validTo", app.Status)
			}
			if len(app.Requires) != 1 || app.Requires[0].Status != standardcomponent.StatusResolved ||
				app.Requires[0].Binding != "case_workbench->tei.std.login@1.0.0" {
				t.Fatalf("organization requires=%+v", app.Requires)
			}
		case "tei.std.approval":
			// The approval component is a new standard business area expressed
			// only through the existing item-group/Data, requires, capability,
			// pattern and validation declarations. It must resolve without
			// widening the meaning of any of them.
			if app.Status != standardcomponent.StatusResolved {
				t.Fatalf("approval status=%s, want resolved", app.Status)
			}
			if len(app.Requires) != 2 {
				t.Fatalf("approval requires=%+v, want organization and login", app.Requires)
			}
			for _, required := range app.Requires {
				switch required.Component {
				case "tei.std.organization", "tei.std.login":
				default:
					t.Fatalf("approval requires unexpected component %q", required.Component)
				}
				if required.Status != standardcomponent.StatusResolved {
					t.Fatalf("approval requirement %q status=%s", required.Component, required.Status)
				}
			}
			for _, group := range app.ItemGroups {
				if group.Status != standardcomponent.StatusResolved {
					t.Fatalf("approval item-group %q status=%s", group.Name, group.Status)
				}
			}
			var decide *standardcomponent.FunctionReport
			for i := range app.Functions {
				if app.Functions[i].ID == "approval.decide" {
					decide = &app.Functions[i]
				}
			}
			if decide == nil {
				t.Fatalf("approval.decide is missing from the report")
			}
			// Eligibility is not a grant: the decide function reads the
			// existing declarations by name only. Self-approval is not a
			// validation here because TEI has no predicate for a subject_ref
			// mismatch; orgaccess.DecideApproval enforces it and
			// execution.OrgAccessPreconditions reads that decision.
			kinds := map[string]core.CanonicalID{}
			for _, composition := range decide.Composition {
				kinds[composition.Kind] = composition.ID
				if composition.Status != "declared" {
					t.Fatalf("approval.decide composition=%+v", composition)
				}
			}
			if len(decide.Composition) != 2 || kinds["capability"] != "org.approval.decide" ||
				kinds["pattern"] != "case_workbench.approve" {
				t.Fatalf("approval.decide composition names=%+v", kinds)
			}
			if decide.Injection != "injected" {
				t.Fatalf("approval.decide injection=%q", decide.Injection)
			}
		default:
			t.Fatalf("unexpected component %s", app.Component)
		}
		for _, fn := range app.Functions {
			if fn.Injection != "injected" {
				t.Fatalf("%s/%s not injected: %+v", app.Component, fn.ID, fn)
			}
			if len(fn.Composition) == 0 {
				t.Fatalf("%s/%s names no composition", app.Component, fn.ID)
			}
			for _, composition := range fn.Composition {
				if composition.Status != "declared" {
					t.Fatalf("%s/%s composition=%+v", app.Component, fn.ID, composition)
				}
			}
		}
	}
	// The optional validTo is unbound and carries candidates that are not
	// bindings.
	var org *standardcomponent.ApplicationBinding
	for i := range report.Applications {
		if report.Applications[i].Component == "tei.std.organization" {
			org = &report.Applications[i]
			break
		}
	}
	if org == nil {
		t.Fatalf("organization application is missing from the report")
	}
	proposals := 0
	for _, group := range org.ItemGroups {
		for _, item := range group.Items {
			if !item.Bound && len(item.Proposals) > 0 {
				proposals++
			}
		}
	}
	if proposals != 1 {
		t.Fatalf("proposals on unbound items=%d, want the optional validTo only", proposals)
	}
}

func TestStandardBindingsCommandRequiresAWorkspace(t *testing.T) {
	if _, err := runStandardBindingsCommand("", "", "", "", false, true, &bytes.Buffer{}); err == nil {
		t.Fatal("missing workspace must be refused")
	}
}

func TestStandardBindingsCommandRequiresBothJsonFilesOrNeither(t *testing.T) {
	workspacePath, componentsPath, _ := standardBindingFixturePaths(t)
	if _, err := runStandardBindingsCommand(workspacePath, componentsPath, "", "", false, true, &bytes.Buffer{}); err == nil {
		t.Fatal("one JSON file must be refused")
	}
}

func TestStandardBindingsCommandResolvesAnOmittedSingleVersion(t *testing.T) {
	workspacePath, componentsPath, bindingsPath := standardBindingFixturePaths(t)
	content, err := os.ReadFile(bindingsPath)
	if err != nil {
		t.Fatal(err)
	}
	var bindings []map[string]json.RawMessage
	if err := json.Unmarshal(content, &bindings); err != nil {
		t.Fatal(err)
	}
	for _, binding := range bindings {
		delete(binding, "version")
	}
	raw, err := json.Marshal(bindings)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "bindings.json")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	code, err := runStandardBindingsCommand(workspacePath, componentsPath, path, "", false, true, &out)
	if err != nil || code != 0 {
		t.Fatalf("exit=%d err=%v report=%s", code, err, out.String())
	}
	var report standardcomponent.Report
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if len(report.Applications) != 4 || len(report.Diagnostics) != 0 {
		t.Fatalf("unexpected report: %+v", report)
	}
	for _, app := range report.Applications {
		if app.Status != standardcomponent.StatusResolved || app.ComponentVersion != "1.0.0" {
			t.Fatalf("unexpected binding result: %+v", app)
		}
	}
}

// Sharing one component across two applications is the point of standard
// business components: the second application does not re-declare the
// component's functions or item groups, it binds them. This test pins that
// sharing by identity, not by status: both applications must bind the SAME
// component and expose the SAME function IDs and item-group names. A change
// that quietly gives each application its own copy of the component would keep
// the status assertions above green while removing the reuse.
func TestStandardBindingsCommandSharesOneComponentAcrossTwoApplications(t *testing.T) {
	workspacePath := filepath.Join("..", "..", "examples", "standard-components")
	var out bytes.Buffer
	code, err := runStandardBindingsCommand(workspacePath, "", "", "", false, true, &out)
	if err != nil || code != 0 {
		t.Fatalf("exit=%d err=%v report=%s", code, err, out.String())
	}
	var report standardcomponent.Report
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if len(report.Applications) != 2 {
		t.Fatalf("applications=%d, want 2", len(report.Applications))
	}
	first := report.Applications[0]
	for _, app := range report.Applications[1:] {
		if app.Component != first.Component || app.ComponentVersion != first.ComponentVersion {
			t.Fatalf("the two applications bind different components: %s@%s and %s@%s",
				first.Component, first.ComponentVersion, app.Component, app.ComponentVersion)
		}
	}
	// The functions and item groups are the component's, and they are the same
	// names in both applications.
	wantFunctions := []string{"auth.current_subject", "auth.login"}
	wantGroups := []string{"principal", "session", "subject"}
	for _, app := range report.Applications {
		var gotFunctions []string
		for _, function := range app.Functions {
			gotFunctions = append(gotFunctions, string(function.ID))
		}
		var gotGroups []string
		for _, group := range app.ItemGroups {
			gotGroups = append(gotGroups, group.Name)
		}
		if strings.Join(sortedStrings(gotFunctions), ",") != strings.Join(wantFunctions, ",") {
			t.Fatalf("%s functions=%v, want %v", app.Application, gotFunctions, wantFunctions)
		}
		// The applications may bind a different subset of the component's item
		// groups: `portal` also binds the `subject` alias, `back_office` does not.
		// What must hold is that every bound group is one the component declares,
		// and that the functions (the component's behaviour) are identical.
		for _, group := range gotGroups {
			if !standardBindingHoldsGroup(wantGroups, group) {
				t.Fatalf("%s binds item group %q, which the component does not declare (%v)", app.Application, group, wantGroups)
			}
		}
	}
}

// sortedStrings sorts a copy by byte order, so the comparison above states its
// own order instead of depending on how a report happens to be built.
func sortedStrings(values []string) []string {
	out := append([]string(nil), values...)
	sort.Strings(out)
	return out
}

// standardBindingHoldsGroup reports whether the component declares target as one
// of its item-group names.
func standardBindingHoldsGroup(groups []string, target string) bool {
	for _, group := range groups {
		if group == target {
			return true
		}
	}
	return false
}
