package main

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/standardcomponent"
)

// fixture returns the flags the shipped reference fixture needs. The expected
// values below are written from the fixture declarations, not from a run.
func fixtureArgs(t *testing.T) []string {
	t.Helper()
	return []string{
		"-workspace", filepath.Join("testdata", "workspace"),
		"-components", filepath.Join("testdata", "components.json"),
		"-bindings", filepath.Join("testdata", "bindings.json"),
	}
}

func TestReferenceFixtureResolvesAllFourComponents(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run(fixtureArgs(t), &stdout, &stderr)
	if code != exitResolved {
		t.Fatalf("exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var report standardcomponent.Report
	if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
		t.Fatalf("report is not JSON: %v\n%s", err, stdout.String())
	}
	if report.SchemaVersion != standardcomponent.SchemaVersion {
		t.Fatalf("schemaVersion=%s", report.SchemaVersion)
	}
	if len(report.Diagnostics) != 0 {
		t.Fatalf("diagnostics=%+v", report.Diagnostics)
	}
	if len(report.Applications) != 4 {
		t.Fatalf("applications=%d, want 4", len(report.Applications))
	}
	// Eight standard functions are declared across the four components.
	functions := 0
	for _, app := range report.Applications {
		if app.Status != standardcomponent.StatusResolved {
			t.Fatalf("%s status=%s", app.Component, app.Status)
		}
		functions += len(app.Functions)
	}
	if functions != 8 {
		t.Fatalf("functions=%d, want 8", functions)
	}
	if report.WorldFingerprint == "" || !strings.HasPrefix(report.WorldFingerprint, "sha256:") {
		t.Fatalf("worldFingerprint=%q", report.WorldFingerprint)
	}
}

func TestReferenceFixtureInjectsLoginWithContextAndItems(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run(fixtureArgs(t), &stdout, &stderr); code != exitResolved {
		t.Fatalf("exit=%d stderr=%s", code, stderr.String())
	}
	var report standardcomponent.Report
	if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	var login *standardcomponent.ApplicationBinding
	for i := range report.Applications {
		if report.Applications[i].Component == "tei.std.login" {
			login = &report.Applications[i]
		}
	}
	if login == nil {
		t.Fatal("login binding missing")
	}
	if login.Plugin != "tei.auth.standard" || login.PluginVersion != "1.0.0" {
		t.Fatalf("plugin identity=%+v", login)
	}
	loginFn := login.Functions[0]
	if loginFn.ID != "auth.login" || loginFn.Injection != "injected" {
		t.Fatalf("login function=%+v", loginFn)
	}
	if len(loginFn.Inputs) != 2 || len(loginFn.Outputs) != 3 {
		t.Fatalf("inputs=%+v outputs=%+v", loginFn.Inputs, loginFn.Outputs)
	}
	if loginFn.Inputs[1].Attribute != "auth.credential.secret" {
		t.Fatalf("credential not bound to its declared attribute: %+v", loginFn.Inputs[1])
	}
	if len(loginFn.Context) != 3 {
		t.Fatalf("context=%+v", loginFn.Context)
	}
	if loginFn.Context[1].Name != "database-alias" || loginFn.Context[1].Value != "main" {
		t.Fatalf("database alias context=%+v", loginFn.Context[1])
	}
}

func TestMissingBindingsFileIsUsageError(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{
		"-workspace", filepath.Join("testdata", "workspace"),
		"-components", filepath.Join("testdata", "components.json"),
		"-bindings", filepath.Join("testdata", "absent.json"),
	}, &stdout, &stderr)
	if code != exitUsage {
		t.Fatalf("exit=%d, want usage error", code)
	}
	if stdout.Len() != 0 {
		t.Fatalf("usage error must not print a report: %s", stdout.String())
	}
	if !strings.Contains(stderr.String(), "absent.json") {
		t.Fatalf("error must name the file: %s", stderr.String())
	}
}

func TestUnknownFlagIsUsageError(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"-nonsense"}, &stdout, &stderr)
	if code != exitUsage {
		t.Fatalf("exit=%d, want usage error", code)
	}
}
