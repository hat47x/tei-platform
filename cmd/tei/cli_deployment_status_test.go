package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// runDeploymentStatus runs the command in-process and returns the envelope and
// exit code, so an argument failure is observable without a process boundary.
func runDeploymentStatus(t *testing.T, argv ...string) (cliResultEnvelope, int) {
	t.Helper()
	var out bytes.Buffer
	code, err := runDeploymentStatusCommand(argv, &out)
	if err != nil {
		t.Fatalf("argv=%v: %v", argv, err)
	}
	var envelope cliResultEnvelope
	if out.Len() == 0 {
		t.Fatalf("argv=%v: no envelope on stdout", argv)
	}
	if unmarshalErr := json.Unmarshal(out.Bytes(), &envelope); unmarshalErr != nil {
		t.Fatalf("argv=%v: not JSON: %v (%s)", argv, unmarshalErr, out.String())
	}
	return envelope, code
}

// deploymentStatusReportOf decodes the result of a successful read.
func deploymentStatusReportOf(t *testing.T, envelope cliResultEnvelope) deploymentStatusReport {
	t.Helper()
	raw, err := json.Marshal(envelope.Result)
	if err != nil {
		t.Fatal(err)
	}
	var report deploymentStatusReport
	if err := json.Unmarshal(raw, &report); err != nil {
		t.Fatalf("decode report: %v", err)
	}
	return report
}

// The command's own schemaVersion is asserted here, and the discovery catalogue
// must advertise the same value.
func TestDeploymentStatusSchemaVersionIsAsserted(t *testing.T) {
	envelope, code := runDeploymentStatus(t,
		"-workspace", filepath.Join("..", "..", "reference", "workspace"),
		"-environment", "production")
	if code != 0 || !envelope.OK {
		t.Fatalf("code=%d envelope=%+v", code, envelope)
	}
	if envelope.SchemaVersion != "tei.cli.deployment-status/v0" {
		t.Fatalf("schemaVersion=%q", envelope.SchemaVersion)
	}
	assertAdvertisedVersion(t, "deployment-status", envelope.SchemaVersion)
}

// Without -run the command reads only the declaration, so a caller can tell "this
// environment is not configured for deployment" from "this run cannot proceed".
func TestDeploymentStatusWithoutARunReadsOnlyTheDeclaration(t *testing.T) {
	envelope, code := runDeploymentStatus(t,
		"-workspace", filepath.Join("..", "..", "reference", "workspace"),
		"-environment", "production")
	if code != 0 {
		t.Fatalf("code=%d: %+v", code, envelope)
	}
	report := deploymentStatusReportOf(t, envelope)
	if report.Status != nil {
		t.Fatalf("status=%+v, want none without -run", report.Status)
	}
	// Decided by hand from the reference workspace declaration: production binds
	// five executors, two observation providers, one evidence provider, three
	// application database bindings, and two database instances.
	if report.Configuration.Executors != 5 || report.Configuration.Observations != 2 ||
		report.Configuration.Evidence != 1 || report.Configuration.Applications != 3 ||
		report.Configuration.Instances != 2 {
		t.Fatalf("configuration=%+v, want the counts the reference declaration states", report.Configuration)
	}
	if len(report.Configuration.Gaps) != 0 {
		t.Fatalf("gaps=%v, want none for the reference declaration", report.Configuration.Gaps)
	}
}

// With a durable run the command names the executor each ready action resolves to.
func TestDeploymentStatusWithARunNamesTheRoutedExecutors(t *testing.T) {
	envelope, code := runDeploymentStatus(t,
		"-workspace", filepath.Join("..", "..", "reference", "workspace"),
		"-environment", "production",
		"-run", filepath.Join("..", "..", "reference", "order_rollout.durable-run.m0.21.start.json"))
	if code != 0 {
		t.Fatalf("code=%d: %+v", code, envelope)
	}
	report := deploymentStatusReportOf(t, envelope)
	if report.Status == nil {
		t.Fatal("no status was returned for a named run")
	}
	if report.Status.Step != "dispatch-ready-commands" {
		t.Fatalf("step=%q, want dispatch-ready-commands (why=%s)", report.Status.Step, report.Status.Why)
	}
	if len(report.Status.ReadyCommands) != 1 {
		t.Fatalf("readyCommands=%+v, want one routed command", report.Status.ReadyCommands)
	}
	if report.Status.ReadyCommands[0].ExecutorID != "migration.atlas" {
		t.Fatalf("executor=%q, want migration.atlas", report.Status.ReadyCommands[0].ExecutorID)
	}
	if len(report.Status.Unchecked) == 0 {
		t.Fatal("the status did not name what it left unchecked")
	}
}

// A declaration with no executor is reported as a configuration defect, and the
// exit code stays 0: the command read what it was asked to read.
func TestDeploymentStatusReportsAConfigurationGapWithoutFailingTheProcess(t *testing.T) {
	root := t.TempDir()
	writeWorkspaceFile(t, root, "tei.workspace.yaml", "workspace: deployment_status\nformatVersion: 1\nsources:\n  - semantic\n  - environments\n")
	writeWorkspaceFile(t, root, "semantic/sales/empty.tei", "namespace sales\n")
	// An environment is declared under environments/<environment>/, not inside a
	// semantic namespace. This one binds nothing, which is the case under test.
	writeWorkspaceFile(t, root, "environments/bare/environment.tei", strings.Join([]string{
		"environment bare {",
		"}",
		"",
	}, "\n"))
	envelope, code := runDeploymentStatus(t, "-workspace", root, "-environment", "bare")
	if code != 0 || !envelope.OK {
		t.Fatalf("code=%d envelope=%+v, want a successful read", code, envelope)
	}
	report := deploymentStatusReportOf(t, envelope)
	if len(report.Configuration.Gaps) == 0 {
		t.Fatal("a declaration with no executor reported no gap")
	}
	found := false
	for _, gap := range report.Configuration.Gaps {
		if strings.Contains(gap, "executor") {
			found = true
		}
	}
	if !found {
		t.Fatalf("gaps=%v do not name the missing executor", report.Configuration.Gaps)
	}
}

// Naming no environment is an argument failure: which declaration to read is not
// inferred from the run, the workspace, or a default.
func TestDeploymentStatusRequiresAnExplicitEnvironment(t *testing.T) {
	envelope, code := runDeploymentStatus(t, "-workspace", filepath.Join("..", "..", "reference", "workspace"))
	if code != 2 || envelope.Error == nil || envelope.Error.Code != "INVALID_ARGUMENT" {
		t.Fatalf("code=%d envelope=%+v, want INVALID_ARGUMENT", code, envelope)
	}
	if !strings.Contains(envelope.Error.Message, "-environment") {
		t.Fatalf("message=%q does not name the missing flag", envelope.Error.Message)
	}
}

// Both -workspace and -world, or neither, is an argument failure.
func TestDeploymentStatusRequiresExactlyOneWorldSource(t *testing.T) {
	for _, argv := range [][]string{
		{"-environment", "production"},
		{"-environment", "production", "-workspace", "x", "-world", "y"},
	} {
		envelope, code := runDeploymentStatus(t, argv...)
		if code != 2 || envelope.Error == nil || envelope.Error.Code != "INVALID_ARGUMENT" {
			t.Fatalf("argv=%v code=%d envelope=%+v, want INVALID_ARGUMENT", argv, code, envelope)
		}
	}
}

// An environment the workspace does not declare is reported by name, and it is
// not silently treated as an empty declaration.
func TestDeploymentStatusRejectsAnUnknownEnvironment(t *testing.T) {
	envelope, code := runDeploymentStatus(t,
		"-workspace", filepath.Join("..", "..", "reference", "workspace"),
		"-environment", "staging")
	if code != 2 || envelope.Error == nil || envelope.Error.Code != "UNKNOWN_ENVIRONMENT" {
		t.Fatalf("code=%d envelope=%+v, want UNKNOWN_ENVIRONMENT", code, envelope)
	}
	if !strings.Contains(envelope.Error.Message, "staging") {
		t.Fatalf("message=%q does not name the environment", envelope.Error.Message)
	}
}

// A run file that is not a run is an input error, not a status about nothing.
func TestDeploymentStatusRejectsAnUnreadableRun(t *testing.T) {
	path := filepath.Join(t.TempDir(), "run.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	envelope, code := runDeploymentStatus(t,
		"-workspace", filepath.Join("..", "..", "reference", "workspace"),
		"-environment", "production", "-run", path)
	if code != 2 || envelope.Error == nil || envelope.Error.Code != "INVALID_ARGUMENT" {
		t.Fatalf("code=%d envelope=%+v, want INVALID_ARGUMENT", code, envelope)
	}
}

// The help listing and the parser come from one FlagSet, so a flag cannot be
// described in one and refused by the other.
func TestDeploymentStatusHelpListsItsOwnFlags(t *testing.T) {
	var args deploymentStatusArgs
	fs := deploymentStatusFlagSet(&args)
	want := map[string]bool{"environment": true, "run": true, "current": true, "plugin-lock": true, "workspace": true, "world": true}
	seen := map[string]bool{}
	fs.VisitAll(func(f *flag.Flag) {
		seen[f.Name] = true
		if !want[f.Name] {
			t.Fatalf("the grammar declares -%s, which is not in the advertised set", f.Name)
		}
	})
	for name := range want {
		if !seen[name] {
			t.Fatalf("the grammar does not declare -%s", name)
		}
	}
	var out bytes.Buffer
	printHelp(&out, fs, "deployment-status")
	for name := range want {
		if !strings.Contains(out.String(), "-"+name) {
			t.Fatalf("the help listing does not name -%s:\n%s", name, out.String())
		}
	}
}

// The command is self-parsed, so it must reject a flag it does not read.
func TestDeploymentStatusRejectsAnUnrelatedFlag(t *testing.T) {
	envelope, code := runDeploymentStatus(t,
		"-workspace", filepath.Join("..", "..", "reference", "workspace"),
		"-environment", "production", "-solution", "order_solution")
	if code != 2 || envelope.Error == nil || envelope.Error.Code != "INVALID_ARGUMENT" {
		t.Fatalf("code=%d envelope=%+v, want INVALID_ARGUMENT", code, envelope)
	}
}
