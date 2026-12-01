package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/inspectoradapter"
	"tei/internal/operations"
)

type testRuleDependencyReader func(core.CanonicalID, string) (operations.RuleDependencyInspection, error)

func (f testRuleDependencyReader) Read(id core.CanonicalID, expected string) (operations.RuleDependencyInspection, error) {
	return f(id, expected)
}

func decodeRuleDependencyReport(t *testing.T, out *bytes.Buffer) cliRuleDependencyReport {
	t.Helper()
	dec := json.NewDecoder(out)
	var report cliRuleDependencyReport
	if err := dec.Decode(&report); err != nil {
		t.Fatal(err)
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		t.Fatalf("expected one JSON document: %v", err)
	}
	return report
}

func TestRuleDependencyCLISelectedHost(t *testing.T) {
	root := filepath.Join("..", "..", "reference", "workspace")
	id := "sales.order.lines.line_number_unique"
	var out bytes.Buffer
	code, err := ruleDependenciesJSONFromHost(&out, inspectoradapter.NewLocalInspectorHost, root, "", "semantic-validation", id, "", 0)
	if err != nil || code != 0 {
		t.Fatalf("selected read: %d %v %s", code, err, out.String())
	}
	for _, hidden := range []string{`"canonical"`, `"operatorDeclaration"`, `"inspection"`, `"hostRoot"`, `"sources"`, `"workspace"`} {
		if strings.Contains(out.String(), hidden) {
			t.Fatalf("internal field exposed: %s", hidden)
		}
	}
	report := decodeRuleDependencyReport(t, &out)
	if !report.OK || report.Error != nil || report.Result == nil || report.SchemaVersion != "tei.cli.inspect-rule-dependencies/v0" {
		t.Fatalf("wrong envelope: %+v", report)
	}
	result := report.Result
	if result.Effect != "read-only" || result.Reads.Rule != core.CanonicalID(id) ||
		result.Reads.Attribute != "sales.order_line.line_number" || result.Reads.Relation != "sales.order.lines" ||
		result.DependencyScope != "declared-direct-only" || result.TransitiveStatus != "unknown" ||
		result.SourcePath != "semantic/sales/validation.tei" || result.SourceLine < 1 ||
		result.ModelRevision == "" || result.SnapshotFingerprint == "" {
		t.Fatalf("wrong declared dependencies: %+v", result)
	}
	code, err = ruleDependenciesJSONFromHost(&out, inspectoradapter.NewLocalInspectorHost, root, "", "semantic-validation", id, "sha256:old", 0)
	if err != nil || code != 2 {
		t.Fatalf("stale exit: %d %v", code, err)
	}
	report = decodeRuleDependencyReport(t, &out)
	if report.OK || report.Result != nil || report.Error == nil || report.Error.Code != operations.InspectionStaleSnapshot {
		t.Fatalf("stale projection escaped: %+v", report)
	}
}

func TestRuleDependencyCLIFailuresAreMaskedAndDoNotFallBack(t *testing.T) {
	root := filepath.Join("..", "..", "reference", "workspace")
	id := "sales.order.lines.line_number_unique"
	cases := []struct {
		name string
		err  error
		code string
		exit int
	}{
		{"missing", &operations.InspectionError{Code: operations.InspectionNotFound, Message: "PRIVATE"}, operations.InspectionNotFound, 1},
		{"stale", &operations.InspectionError{Code: operations.InspectionStaleSnapshot, Message: "PRIVATE"}, operations.InspectionStaleSnapshot, 2},
		{"unsupported", &operations.InspectionError{Code: operations.InspectionSnapshotUnsupported, Message: "PRIVATE"}, operations.InspectionSnapshotUnsupported, 2},
		{"forged code", &operations.InspectionError{Code: "PRIVATE", Message: "PRIVATE"}, "INSPECTION_FAILED", 2},
		{"unknown", errors.New("PRIVATE"), "INSPECTION_FAILED", 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			calls := 0
			reader := testRuleDependencyReader(func(core.CanonicalID, string) (operations.RuleDependencyInspection, error) {
				calls++
				return operations.RuleDependencyInspection{}, tc.err
			})
			code, err := ruleDependenciesJSONWithService(&out, root, "", "semantic-validation", id, "", 0, reader)
			if err != nil || code != tc.exit || calls != 1 || strings.Contains(out.String(), "PRIVATE") {
				t.Fatalf("unmasked or repeated failure: %d %v %s", code, err, out.String())
			}
			report := decodeRuleDependencyReport(t, &out)
			if report.OK || report.Result != nil || report.Error == nil || report.Error.Code != tc.code {
				t.Fatalf("wrong failure envelope: %+v", report)
			}
		})
	}
	var out bytes.Buffer
	calls := 0
	compose := func() (*inspectoradapter.LocalInspectorHost, error) {
		calls++
		return nil, errors.New("PRIVATE")
	}
	code, err := ruleDependenciesJSONFromHost(&out, compose, root, "", "semantic-data", id, "", 0)
	if err != nil || code != 2 || calls != 0 {
		t.Fatalf("invalid arguments reached Host: %d %v calls=%d", code, err, calls)
	}
	_ = decodeRuleDependencyReport(t, &out)
	code, err = ruleDependenciesJSONFromHost(&out, compose, root, "", "semantic-validation", id, "", 0)
	if err != nil || code != 2 || calls != 1 || strings.Contains(out.String(), "PRIVATE") {
		t.Fatalf("unavailable Host fell back or leaked: %d %v %s", code, err, out.String())
	}
	report := decodeRuleDependencyReport(t, &out)
	if report.OK || report.Result != nil || report.Error == nil || report.Error.Code != "INSPECTION_PROVIDER_UNAVAILABLE" {
		t.Fatalf("wrong unavailable report: %+v", report)
	}
}

func TestRuleDependencyCLIRejectsInconsistentProjection(t *testing.T) {
	root := filepath.Join("..", "..", "reference", "workspace")
	id := core.CanonicalID("sales.order.lines.line_number_unique")
	value, err := operations.ReadWorkspaceRuleDependencies(root, id, operations.InspectOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name     string
		expected string
		mutate   bool
		want     string
	}{
		{"lost relation", "", true, "INSPECTION_PROVIDER_INVALID"},
		{"ignored snapshot", "sha256:old", false, operations.InspectionStaleSnapshot},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := value
			if tc.mutate {
				v.Direct.Reads.Relation = ""
			}
			reader := testRuleDependencyReader(func(core.CanonicalID, string) (operations.RuleDependencyInspection, error) { return v, nil })
			var out bytes.Buffer
			code, err := ruleDependenciesJSONWithService(&out, root, "", "semantic-validation", string(id), tc.expected, 0, reader)
			if err != nil || code != 2 {
				t.Fatalf("invalid projection returned success: %d %v", code, err)
			}
			report := decodeRuleDependencyReport(t, &out)
			if report.OK || report.Result != nil || report.Error == nil || report.Error.Code != tc.want {
				t.Fatalf("invalid projection escaped: %+v", report)
			}
		})
	}
}

func TestRuleDependencyCLIRejectsPrivateSourcePath(t *testing.T) {
	root := filepath.Join("..", "..", "reference", "workspace")
	id := core.CanonicalID("sales.order.lines.line_number_unique")
	value, err := operations.ReadWorkspaceRuleDependencies(root, id, operations.InspectOptions{})
	if err != nil {
		t.Fatal(err)
	}
	original := value.Direct.Declaration.ArtifactPath
	private := "/PRIVATE/validation.tei"
	value.Direct.Declaration.ArtifactPath = private
	for i := range value.Inspection.Sources.References {
		if value.Inspection.Sources.References[i].ArtifactPath == original {
			value.Inspection.Sources.References[i].ArtifactPath = private
		}
	}
	for i := range value.Inspection.Sources.Artifacts {
		if value.Inspection.Sources.Artifacts[i].Path == original {
			value.Inspection.Sources.Artifacts[i].Path = private
		}
	}
	reader := testRuleDependencyReader(func(core.CanonicalID, string) (operations.RuleDependencyInspection, error) {
		return value, nil
	})
	var out bytes.Buffer
	code, err := ruleDependenciesJSONWithService(&out, root, "", "semantic-validation", string(id), "", 0, reader)
	if err != nil || code != 2 || strings.Contains(out.String(), "PRIVATE") {
		t.Fatalf("private Source path escaped: %d %v %s", code, err, out.String())
	}
	report := decodeRuleDependencyReport(t, &out)
	if report.OK || report.Result != nil || report.Error == nil || report.Error.Code != "INSPECTION_PROVIDER_INVALID" {
		t.Fatalf("invalid path projection escaped: %+v", report)
	}
}

func TestRuleDependencyCLIProcessAndDiscovery(t *testing.T) {
	binary := filepath.Join(t.TempDir(), "tei")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	if output, err := exec.Command("go", "build", "-o", binary, ".").CombinedOutput(); err != nil {
		t.Fatalf("build CLI: %v\n%s", err, output)
	}
	run := func(args ...string) (int, string, string) {
		t.Helper()
		cmd := exec.Command(binary, args...)
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		code := 0
		if err := cmd.Run(); err != nil {
			var exit *exec.ExitError
			if !errors.As(err, &exit) {
				t.Fatal(err)
			}
			code = exit.ExitCode()
		}
		return code, stdout.String(), stderr.String()
	}
	const command = "inspect-rule-dependencies"
	root := filepath.Join("..", "..", "reference", "workspace")
	id := "sales.order.lines.line_number_unique"
	args := []string{command, "-workspace", root, "-subject-kind", "semantic-validation", "-subject-id", id}
	code, stdout, stderr := run(args...)
	report := decodeRuleDependencyReport(t, bytes.NewBufferString(stdout))
	if code != 0 || stderr != "" || !report.OK || report.Result == nil ||
		report.SchemaVersion != cliRuleDependencySchema || report.Result.Reads.Relation != "sales.order.lines" {
		t.Fatalf("wrong process response: %d %q %+v", code, stderr, report)
	}
	fingerprint := report.Result.SnapshotFingerprint
	code, stdout, stderr = run(append(append([]string{}, args...), "-expected-fingerprint", fingerprint)...)
	report = decodeRuleDependencyReport(t, bytes.NewBufferString(stdout))
	if code != 0 || stderr != "" || !report.OK {
		t.Fatalf("matching fingerprint rejected: %d %q %+v", code, stderr, report)
	}
	for _, extra := range [][]string{
		{"-expected-fingerprint", ""},
		{"-subject-id", id},
		{"-world", "unused"},
		{"-unknown-flag", "x"},
		{"positional"},
	} {
		code, stdout, stderr := run(append(append([]string{}, args...), extra...)...)
		report = decodeRuleDependencyReport(t, bytes.NewBufferString(stdout))
		if code != 2 || stderr != "" || report.OK || report.Result != nil ||
			report.SchemaVersion != cliRuleDependencySchema || report.Error == nil ||
			report.Error.Code != "INVALID_ARGUMENT" {
			t.Fatalf("argv %q: %d %q %+v", extra, code, stderr, report)
		}
	}
	code, stdout, stderr = run("inspect", "-workspace", root, "-subject-kind", "semantic-validation", "-subject-id", id)
	var ordinary cliInspectionReport
	if code != 0 || stderr != "" || json.Unmarshal([]byte(stdout), &ordinary) != nil ||
		!ordinary.OK || ordinary.SchemaVersion != "tei.cli.inspect/v0" {
		t.Fatalf("ordinary inspect changed: %d %q %s", code, stderr, stdout)
	}
	code, stdout, stderr = run(command, "-h")
	if code != 0 || stderr != "" || !strings.Contains(stdout, "semantic-validation") ||
		!strings.Contains(stdout, "-expected-fingerprint") || strings.Contains(stdout, "-world") {
		t.Fatalf("wrong help: %d %q %s", code, stderr, stdout)
	}
	code, stdout, stderr = run("commands")
	var catalog cliCommandCatalog
	if code != 0 || stderr != "" || json.Unmarshal([]byte(stdout), &catalog) != nil {
		t.Fatalf("wrong discovery: %d %q %s", code, stderr, stdout)
	}
	for _, record := range catalog.Commands {
		if record.Name != command {
			continue
		}
		if record.SchemaVersion != cliRuleDependencySchema || record.Effect != "read-only" ||
			record.JSONContract != "enveloped" || strings.Join(record.ArgumentValues["subject-kind"], ",") != "semantic-validation" ||
			strings.Join(record.RequiredFlags, ",") != "workspace,subject-kind,subject-id" ||
			strings.Join(record.OptionalFlags, ",") != "expected-fingerprint" {
			t.Fatalf("wrong discovery entry: %+v", record)
		}
		return
	}
	t.Fatal("rule dependency command is not discoverable")
}
