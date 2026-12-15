package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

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
	code, err := runStandardBindingsCommand(workspacePath, componentsPath, bindingsPath, true, &out)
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
	code, err := runStandardBindingsCommand(workspacePath, "", "", true, &out)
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
	code, err := runStandardBindingsCommand(workspacePath, componentsPath, path, false, &out)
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
	code, err := runStandardBindingsCommand(workspacePath, "", "", true, &out)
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
	code, err := runStandardBindingsCommand(workspacePath, "", "", true, &out)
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
	if len(report.Applications) != 2 {
		t.Fatalf("applications=%d, want login and organization", len(report.Applications))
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
	org := report.Applications[0]
	if org.Component != "tei.std.organization" {
		org = report.Applications[1]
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
	if _, err := runStandardBindingsCommand("", "", "", true, &bytes.Buffer{}); err == nil {
		t.Fatal("missing workspace must be refused")
	}
}

func TestStandardBindingsCommandRequiresBothJsonFilesOrNeither(t *testing.T) {
	workspacePath, componentsPath, _ := standardBindingFixturePaths(t)
	if _, err := runStandardBindingsCommand(workspacePath, componentsPath, "", true, &bytes.Buffer{}); err == nil {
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
	code, err := runStandardBindingsCommand(workspacePath, componentsPath, path, true, &out)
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
