package targetgen_test

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"tei/internal/targetgen"
	"tei/internal/workspace"
)

// The Workspace's standard business parts are declarations the view, `tei
// standard-bindings` and the operation surface already resolve. Before this the
// generator never looked at them, so a Workspace that declared injected
// functions got an application that carried neither them nor the checks they
// name, and nothing said so.
//
// These tests fix the sentence the generator now owes a caller: which functions
// the Workspace declares, what they resolved to, and that this target does not
// carry them. The fixture is the shipped standard-components example, copied so
// an edit here never reaches the checked-in bytes.
const standardComponentExample = "standard-components"

// standardComponentTargetWorkspace copies the example and adds the one Rule
// the Go application target can lower, so the generation has something it
// carries beside the standard functions it does not.
func standardComponentTargetWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	copyTree(t, filepath.Join(repositoryRoot(t), "examples", standardComponentExample), root)

	// The example declares no numeric attribute, so a positive Rule has
	// nothing to constrain. One is added, with the Rule beside it.
	authPath := filepath.Join(root, "semantic", "auth", "auth.tei")
	auth, err := os.ReadFile(authPath)
	if err != nil {
		t.Fatal(err)
	}
	const anchor = "    attribute startedAt type std.datetime"
	if strings.Count(string(auth), anchor) != 1 {
		t.Fatalf("the example's Session has no unique startedAt attribute")
	}
	edited := strings.Replace(string(auth), anchor,
		anchor+"\n    attribute attemptCount type std.integer", 1)
	if err := os.WriteFile(authPath, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	rule := "# auth rules\n\n```tei\nnamespace auth\n\nrule auth.session.attempts_positive:\n  auth.session.attempt_count is positive\n```\n"
	if err := os.WriteFile(filepath.Join(root, "semantic", "auth", "rules.tei.md"), []byte(rule), 0o644); err != nil {
		t.Fatal(err)
	}
	// A `.tei.md` source must have a selected language or the loader refuses to
	// ignore it silently, which is itself the behaviour this file relies on.
	manifestPath := filepath.Join(root, "tei.workspace.yaml")
	manifest, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(manifest), "languages:") {
		manifest = append(manifest, []byte("\nlanguages:\n  - tei.authoring/v1\n")...)
	}
	if err := os.WriteFile(manifestPath, manifest, 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// unbound-binding drops one required item from an Application's binding, so
// the function it fills cannot resolve as injected.
func unboundBinding(t *testing.T, root, bindingFile, item string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(bindingFile))
	binding, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	line := "    item " + item + " -> "
	index := strings.Index(string(binding), line)
	if index < 0 {
		t.Fatalf("%s does not bind %q", bindingFile, item)
	}
	end := strings.Index(string(binding)[index:], "\n")
	if end < 0 {
		t.Fatalf("%s has no newline after %q", bindingFile, item)
	}
	edited := string(binding)[:index] + string(binding)[index+end+1:]
	if err := os.WriteFile(path, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
}

// The default generation reports every standard function the Workspace declares,
// with the state it resolved to and the code saying this target does not carry
// it, instead of leaving a caller to discover their absence after the build.
func TestStandardFunctionsAreReportedRatherThanSilent(t *testing.T) {
	root := standardComponentTargetWorkspace(t)
	app, err := targetgen.Generate(targetgen.Options{Root: root})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if len(app.StandardFunctions) != 4 {
		t.Fatalf("reported %d standard functions, the example declares four: %+v",
			len(app.StandardFunctions), app.StandardFunctions)
	}
	for _, function := range app.StandardFunctions {
		if function.Component != "tei.std.login" || function.ComponentVersion != "1.0.0" {
			t.Fatalf("function does not name the component it belongs to: %+v", function)
		}
		if function.Injection != "injected" {
			t.Fatalf("the example's functions resolve as injected: %+v", function)
		}
		if function.Code != targetgen.StandardFunctionNotCarried {
			t.Fatalf("%s code=%q, want %q", function.Function, function.Code, targetgen.StandardFunctionNotCarried)
		}
		if !strings.Contains(function.Reason, "not injected standard functions") {
			t.Fatalf("%s reason does not say why the target has none: %q", function.Function, function.Reason)
		}
	}
	// Each function names the Validation it carries, and the generation says
	// whether that Rule reached this application.
	for _, function := range app.StandardFunctions {
		if len(function.Validations) != 1 {
			continue
		}
		for _, validation := range function.Validations {
			if validation.ID != "auth.session.attempts_positive" {
				continue
			}
			if !validation.Carried || validation.Code != targetgen.StandardValidationCarried {
				t.Fatalf("%s names %s as not carried, but this generation lowered it: %+v",
					function.Function, validation.ID, validation)
			}
		}
	}
	// The provenance is in the input record through the existing external input
	// shape, so a later reader can see which standard components were resolved
	// without a new record field.
	found := false
	for _, input := range app.Input.ExternalInputs {
		if input.ID == "standard-components" && input.Digest != "" {
			found = true
		}
	}
	if !found {
		t.Fatalf("the input record does not name the standard component reading: %+v", app.Input.ExternalInputs)
	}
}

// A valid rebind changes the observed input even when the Go target's
// function disposition and lowered rule bytes stay exactly the same.
func TestStandardBindingRebindChangesGenerationInput(t *testing.T) {
	root := standardComponentTargetWorkspace(t)
	authPath := filepath.Join(root, "semantic", "auth", "auth.tei")
	auth, err := os.ReadFile(authPath)
	if err != nil {
		t.Fatal(err)
	}
	const anchor = "    attribute startedAt type std.datetime"
	if strings.Count(string(auth), anchor) != 1 {
		t.Fatal("expected one Session.startedAt declaration")
	}
	auth = []byte(strings.Replace(string(auth), anchor, anchor+"\n    attribute alternateStartedAt type std.datetime", 1))
	if err := os.WriteFile(authPath, auth, 0o644); err != nil {
		t.Fatal(err)
	}
	generate := func() (targetgen.Application, string) {
		t.Helper()
		app, err := targetgen.Generate(targetgen.Options{Root: root})
		if err != nil {
			t.Fatal(err)
		}
		for _, function := range app.StandardFunctions {
			if function.Injection != "injected" || function.Code != targetgen.StandardFunctionNotCarried {
				t.Fatalf("both bindings must resolve without adding a generated function: %+v", function)
			}
		}
		for _, input := range app.Input.ExternalInputs {
			if input.ID == "standard-components" && input.Digest != "" {
				return app, input.Digest
			}
		}
		t.Fatal("missing standard component input pin")
		return app, ""
	}
	before, beforeDigest := generate()
	bindingPath := filepath.Join(root, "standard-bindings", "portal-login.tei")
	binding, err := os.ReadFile(bindingPath)
	if err != nil {
		t.Fatal(err)
	}
	const previous = "item session.startedAt -> auth.session.started_at"
	if strings.Count(string(binding), previous) != 1 {
		t.Fatal("expected one startedAt binding")
	}
	binding = []byte(strings.Replace(string(binding), previous, "item session.startedAt -> auth.session.alternate_started_at", 1))
	if err := os.WriteFile(bindingPath, binding, 0o644); err != nil {
		t.Fatal(err)
	}
	after, afterDigest := generate()
	if !reflect.DeepEqual(before.StandardFunctions, after.StandardFunctions) || !reflect.DeepEqual(before.Files, after.Files) {
		t.Fatal("this rebind must leave function dispositions and generated member bytes unchanged")
	}
	if beforeDigest == afterDigest {
		t.Fatalf("a valid rebind silently kept the standard-components digest %s", beforeDigest)
	}
	_, repeatedDigest := generate()
	if afterDigest != repeatedDigest {
		t.Fatalf("the same binding did not reproduce its digest: %s != %s", afterDigest, repeatedDigest)
	}
}

// A function can name more than one Validation, and each one reports its own
// carried state. A function that lowers one Rule but cannot lower another is
// not a whole-function yes or no: the missing check must be named per Rule, or
// a reader sees the carried one and assumes the other is there too.
func TestAFunctionReportsEachNamedValidationIndependently(t *testing.T) {
	root := standardComponentTargetWorkspace(t)
	// The operator's Rule the Go target cannot lower, beside the lowerable
	// Rule the helper already added.
	operatorDoc := "# capped\n\n```tei\nnamespace auth\n\noperator auth.at_most_label:\n  takes value: number of each row\n  takes limit: text\n  refutes on some rows\n\nrule auth.session.attempts_capped:\n  auth.attempt.attempt_count is auth.at_most_label limit: \"abc\" per auth.session.attempts\n```\n"
	if err := os.WriteFile(filepath.Join(root, "semantic", "auth", "capped.tei.md"), []byte(operatorDoc), 0o644); err != nil {
		t.Fatal(err)
	}
	authPath := filepath.Join(root, "semantic", "auth", "auth.tei")
	auth, err := os.ReadFile(authPath)
	if err != nil {
		t.Fatal(err)
	}
	const sessionAnchor = "data Session {"
	if strings.Count(string(auth), sessionAnchor) != 1 {
		t.Fatal("the example declares no unique Session data")
	}
	auth = []byte(strings.Replace(string(auth), sessionAnchor,
		"data Attempt {\n    attribute attemptId type std.identifier\n    attribute attemptCount type std.integer\n}\n\n"+sessionAnchor, 1))
	auth = []byte(strings.Replace(string(auth),
		"    attribute startedAt type std.datetime\n    attribute attemptCount type std.integer",
		"    attribute startedAt type std.datetime\n    attribute attemptCount type std.integer\n    relation attempts to auth.attempt many", 1))
	if err := os.WriteFile(authPath, auth, 0o644); err != nil {
		t.Fatal(err)
	}
	// Name both from the same function: one lowers, one does not.
	componentPath := filepath.Join(root, "standard-components", "login.tei")
	component, err := os.ReadFile(componentPath)
	if err != nil {
		t.Fatal(err)
	}
	const anchor = "    function auth.login {"
	if strings.Count(string(component), anchor) != 1 {
		t.Fatal("the example declares no unique auth.login function")
	}
	edited := strings.Replace(string(component), anchor,
		anchor+"\n        validation auth.session.attempts_positive\n        validation auth.session.attempts_capped", 1)
	if err := os.WriteFile(componentPath, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}

	app, err := targetgen.Generate(targetgen.Options{Root: root})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	var login *targetgen.StandardFunctionReport
	for i := range app.StandardFunctions {
		if app.StandardFunctions[i].Function == "auth.login" {
			login = &app.StandardFunctions[i]
		}
	}
	if login == nil {
		t.Fatalf("the generation does not report auth.login: %+v", app.StandardFunctions)
	}
	if len(login.Validations) != 2 {
		t.Fatalf("auth.login names two Validations but reported %d: %+v", len(login.Validations), login.Validations)
	}
	got := map[string]targetgen.StandardValidationReport{}
	for _, validation := range login.Validations {
		got[validation.ID] = validation
	}
	lowered := got["auth.session.attempts_positive"]
	if !lowered.Carried || lowered.Code != targetgen.StandardValidationCarried {
		t.Fatalf("the lowerable Rule is not reported carried: %+v", lowered)
	}
	notLowered := got["auth.session.attempts_capped"]
	if notLowered.Carried || notLowered.Code != targetgen.StandardValidationNotCarried {
		t.Fatalf("the Rule this target cannot lower is not reported separately: %+v", notLowered)
	}
}

// A function that did not resolve as injected is reported as unresolved, and a
// Rule the caller names is refused before anything is generated: the Workspace
// states the function reads an item that is unbound, so the meaning the Rule
// belongs to is not settled and the generator will not claim it.
func TestANamedRuleAnUnresolvedFunctionAlsoNamesIsRefused(t *testing.T) {
	root := standardComponentTargetWorkspace(t)
	// The rule is named by the login command's function, and its binding drops
	// a required item, so the function cannot resolve.
	unboundBinding(t, root, "standard-bindings/portal-login.tei", "session.startedAt")
	componentPath := filepath.Join(root, "standard-components", "login.tei")
	component, err := os.ReadFile(componentPath)
	if err != nil {
		t.Fatal(err)
	}
	const anchor = "    function auth.login {"
	if strings.Count(string(component), anchor) != 1 {
		t.Fatalf("the example declares no unique auth.login function")
	}
	edited := strings.Replace(string(component), anchor,
		anchor+"\n        validation auth.session.attempts_positive", 1)
	if err := os.WriteFile(componentPath, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}

	// The default generation reports the unresolved state rather than hiding
	// it: an unbound required item must not silently produce an injected
	// function.
	app, genErr := targetgen.Generate(targetgen.Options{Root: root})
	if genErr != nil {
		t.Fatalf("the default generation failed: %v", genErr)
	}
	reportedUnresolved := false
	for _, function := range app.StandardFunctions {
		if function.Code == targetgen.StandardFunctionUnresolved {
			reportedUnresolved = true
		}
	}
	if !reportedUnresolved {
		t.Fatalf("the unbound binding was not reported as an unresolved function: %+v", app.StandardFunctions)
	}
	// Naming the rule the unresolved function names is a refusal.
	_, err = targetgen.Generate(targetgen.Options{
		Root:  root,
		Rules: []string{"auth.session.attempts_positive"},
	})
	if err == nil {
		t.Fatal("naming the Rule an unresolved standard function names succeeded")
	}
	var refused targetgen.RuleNotLowerableError
	if !errors.As(err, &refused) {
		t.Fatalf("the refusal is not a RuleNotLowerableError: %v", err)
	}
	if refused.Code != targetgen.StandardFunctionUnresolved {
		t.Fatalf("code=%q, want %q", refused.Code, targetgen.StandardFunctionUnresolved)
	}
	if refused.ID != "auth.session.attempts_positive" {
		t.Fatalf("the refusal names %q, not the Rule", refused.ID)
	}
	if !strings.Contains(refused.Reason, "auth.login") || !strings.Contains(refused.Reason, "tei.std.login") {
		t.Fatalf("the refusal does not name the function and component: %q", refused.Reason)
	}
}

// A Workspace that declares no standard component is unaffected: no function
// list and no extra input, so the reading is additive and not a new required
// part of every generation.
func TestAWorkspaceWithoutStandardComponentsIsUnchanged(t *testing.T) {
	root := fixtureRoot(t, "within")
	app, err := targetgen.Generate(targetgen.Options{Root: root})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if len(app.StandardFunctions) != 0 {
		t.Fatalf("a Workspace without standard components reports %+v", app.StandardFunctions)
	}
	for _, input := range app.Input.ExternalInputs {
		if input.ID == "standard-components" {
			t.Fatalf("a Workspace without standard components recorded one: %+v", input)
		}
	}
	// The Load still exposes the declaration lists; the reading must not be
	// triggered by an empty list pair.
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	components, bindings, err := workspace.ReadStandardDeclarations(loaded)
	if err != nil {
		t.Fatal(err)
	}
	if len(components) != 0 || len(bindings) != 0 {
		t.Fatalf("the fixture declares standard components after all")
	}
}

// A Validation a standard function names is reported with whether this
// generation carries it. A Rule this target cannot lower is not silently
// assumed present because a standard function names it.
func TestAValidationThisTargetDoesNotLowerIsReportedNotCarried(t *testing.T) {
	root := standardComponentTargetWorkspace(t)
	// An operator whose implementation the manifest does not select: the Rule
	// validates, the Go target cannot lower it, so the default selection
	// reports it as skipped with its code.
	manifestPath := filepath.Join(root, "tei.workspace.yaml")
	operatorDoc := "# capped\n\n```tei\nnamespace auth\n\noperator auth.at_most_label:\n  takes value: number of each row\n  takes limit: text\n  refutes on some rows\n\nrule auth.session.attempts_capped:\n  auth.attempt.attempt_count is auth.at_most_label limit: \"abc\" per auth.session.attempts\n```\n"
	if err := os.WriteFile(filepath.Join(root, "semantic", "auth", "capped.tei.md"), []byte(operatorDoc), 0o644); err != nil {
		t.Fatal(err)
	}
	// The rule's relation needs a Data to run over, so a small one is added
	// beside the example's Session.
	authPath := filepath.Join(root, "semantic", "auth", "auth.tei")
	auth, err := os.ReadFile(authPath)
	if err != nil {
		t.Fatal(err)
	}
	const sessionAnchor = "data Session {"
	if strings.Count(string(auth), sessionAnchor) != 1 {
		t.Fatal("the example declares no unique Session data")
	}
	edited := strings.Replace(string(auth), sessionAnchor,
		"data Attempt {\n    attribute attemptId type std.identifier\n    attribute attemptCount type std.integer\n}\n\n"+sessionAnchor, 1)
	edited = strings.Replace(edited, "    attribute startedAt type std.datetime\n    attribute attemptCount type std.integer",
		"    attribute startedAt type std.datetime\n    attribute attemptCount type std.integer\n    relation attempts to auth.attempt many", 1)
	if err := os.WriteFile(authPath, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	manifest, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(manifestPath, manifest, 0o644); err != nil {
		t.Fatal(err)
	}
	// The login command names that Validation, so the function reports it.
	componentPath := filepath.Join(root, "standard-components", "login.tei")
	component, err := os.ReadFile(componentPath)
	if err != nil {
		t.Fatal(err)
	}
	const anchor = "    function auth.login {"
	if strings.Count(string(component), anchor) != 1 {
		t.Fatal("the example declares no unique auth.login function")
	}
	edited = strings.Replace(string(component), anchor,
		anchor+"\n        validation auth.session.attempts_capped", 1)
	if err := os.WriteFile(componentPath, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}

	app, err := targetgen.Generate(targetgen.Options{Root: root})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	found := false
	for _, function := range app.StandardFunctions {
		if function.Function != "auth.login" {
			continue
		}
		for _, validation := range function.Validations {
			if validation.ID != "auth.session.attempts_capped" {
				continue
			}
			found = true
			if validation.Carried {
				t.Fatalf("%s is reported carried, but this target does not lower it", validation.ID)
			}
			if validation.Code != targetgen.StandardValidationNotCarried {
				t.Fatalf("code=%q, want %q", validation.Code, targetgen.StandardValidationNotCarried)
			}
		}
	}
	if !found {
		t.Fatalf("the function does not report the Validation it names: %+v", app.StandardFunctions)
	}
}
