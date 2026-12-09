package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestCLIProcessJSONContract(t *testing.T) {
	// Exercise the actual argv/exit/stdout boundary, not just helper functions.
	binary := sharedCLIBinary(t)

	run := func(expectedCode int, args ...string) []byte {
		t.Helper()
		cmd := exec.Command(binary, args...)
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		err := cmd.Run()
		got := 0
		if err != nil {
			var exit *exec.ExitError
			if !errors.As(err, &exit) {
				t.Fatalf("CLI execution: %v", err)
			}
			got = exit.ExitCode()
		}
		if got != expectedCode {
			t.Fatalf("argv=%q exit=%d want=%d stdout=%q stderr=%q", args, got, expectedCode, stdout.String(), stderr.String())
		}
		if stderr.Len() > 0 {
			t.Fatalf("argv=%q emitted stderr in the JSON/test path: %q", args, stderr.String())
		}
		return stdout.Bytes()
	}

	var catalog cliCommandCatalog
	if err := json.Unmarshal(run(0, "commands"), &catalog); err != nil {
		t.Fatalf("commands must return JSON: %v", err)
	}
	if catalog.Scope != "selected-read-only-commands" || len(catalog.Commands) == 0 {
		t.Fatalf("unexpected command catalogue: %+v", catalog)
	}

	root := t.TempDir()
	writeWorkspaceFile(t, root, "tei.workspace.yaml", "workspace: cli_contract\nformatVersion: 1\nsources:\n  - semantic\n")
	writeWorkspaceFile(t, root, "semantic/sales/empty.tei", "namespace sales\n")
	if got := string(run(0, "validate", "-workspace", root)); got != "ok\n" {
		t.Fatalf("text output compatibility: %q", got)
	}
	var report cliValidationReport
	if err := json.Unmarshal(run(0, "validate", "-workspace", root, "-json"), &report); err != nil {
		t.Fatal(err)
	}
	if !report.OK || report.Error != nil {
		t.Fatalf("unexpected valid report: %+v", report)
	}
	for _, args := range [][]string{
		{"validate", "-json"},
		{"validate", "-workspace", root, "-world", "other.json", "-json"},
		{"validate", "-workspace", root, "-json", "unexpected"},
		// The opt-in JSON contract survives FlagSet.Parse failures, including
		// a malformed flag that appears before -json on the argv line.
		{"validate", "-unknown-flag", "-json"},
		{"validate", "-limit", "not-an-integer", "-json"},
		{"validate", "-json", "-scope", "wrong-command"},
		{"validate", "-json", "-limit", "1"},
		{"validate", "-json", "-world="},
		{"validate", "-json=not-a-bool"},
	} {
		var invalid cliValidationReport
		if err := json.Unmarshal(run(2, args...), &invalid); err != nil {
			t.Fatalf("invalid args %q did not produce JSON: %v", args, err)
		}
		if invalid.OK || invalid.Error == nil || invalid.Error.Code != "INVALID_ARGUMENT" {
			t.Fatalf("wrong invalid argument result: %+v", invalid)
		}
	}

	// Inspect operates over the same normalized Canonical World and Source
	// Index, but reports not-found and invalid requests as structured JSON.
	reference := filepath.Join("..", "..", "reference", "workspace")
	var inspected cliInspectionReport
	if err := json.Unmarshal(run(0, "inspect", "-workspace", reference, "-subject-kind", "semantic-data", "-subject-id", "sales.order"), &inspected); err != nil {
		t.Fatalf("inspect success must be JSON: %v", err)
	}
	if !inspected.OK || inspected.Result == nil || inspected.Result.SourceStatus != "indexed" ||
		inspected.Result.Subject.Kind != "semantic-data" || inspected.Result.Subject.ID != "sales.order" {
		t.Fatalf("unexpected inspect success: %+v", inspected)
	}
	var absent cliInspectionReport
	if err := json.Unmarshal(run(1, "inspect", "-workspace", reference, "-subject-kind", "semantic-data", "-subject-id", "sales.not_found"), &absent); err != nil {
		t.Fatalf("inspect missing subject not JSON: %v", err)
	}
	if absent.OK || absent.Error == nil || absent.Error.Code != "SUBJECT_NOT_FOUND" {
		t.Fatalf("wrong missing subject result: %+v", absent)
	}
	// A Source Index trace is not canonical existence. Verify the actual
	// process argv, JSON envelope and exit code agree with inspect on
	// a missing Subject, while an existing Query remains usable.
	var missingSource cliResultEnvelope
	if err := json.Unmarshal(run(1, "source-index", "-workspace", reference,
		"-subject-kind", "semantic-data", "-subject-id", "sales.not_found"), &missingSource); err != nil {
		t.Fatalf("source-index missing subject must be JSON: %v", err)
	}
	if missingSource.OK || missingSource.Error == nil ||
		missingSource.Error.Code != "SUBJECT_NOT_FOUND" || missingSource.Result != nil {
		t.Fatalf("source-index falsely qualified missing Subject: %+v", missingSource)
	}
	t.Run("trace and graph agree on a missing subject", func(t *testing.T) {
		for _, tc := range []struct {
			args   []string
			schema string
		}{
			{[]string{"trace"}, "tei.cli.trace/v0"},
			{[]string{"graph", "-graph-op", "neighborhood"}, "tei.cli.graph/v1"},
		} {
			args := append(tc.args, "-workspace", reference, "-scope", "reference-observation",
				"-subject-kind", "semantic-data", "-subject-id", "sales.not_found")
			var failure cliResultEnvelope
			if err := json.Unmarshal(run(1, args...), &failure); err != nil {
				t.Fatalf("argv=%q must return JSON: %v", args, err)
			}
			if failure.SchemaVersion != tc.schema || failure.OK || failure.Error == nil ||
				failure.Error.Code != "SUBJECT_NOT_FOUND" || failure.Result != nil {
				t.Fatalf("argv=%q missing subject envelope: %+v", args, failure)
			}
		}
	})
	t.Run("graph selector grammar", func(t *testing.T) {
		var success struct {
			SchemaVersion string          `json:"schemaVersion"`
			OK            bool            `json:"ok"`
			Result        graphWalkReport `json:"result"`
		}
		if err := json.Unmarshal(run(0, "graph", "-workspace", reference, "-graph-op", "induced",
			"-nodes", "semantic-relation:sales.order.customer,semantic-data:sales.order",
			"-nodes", "semantic-data:sales.order"), &success); err != nil {
			t.Fatal(err)
		}
		wantNodes := []string{"semantic-relation:sales.order.customer", "semantic-data:sales.order", "semantic-data:sales.order"}
		if success.SchemaVersion != "tei.cli.graph/v1" || !success.OK || !slices.Equal(success.Result.Nodes, wantNodes) {
			t.Fatalf("induced selector order or schema changed: %+v", success)
		}

		missing := filepath.Join(t.TempDir(), "absent")
		for _, args := range [][]string{
			{"-graph-op", "neighborhood", "-from", "sales.order"},
			{"-graph-op", "paths", "-to", "sales.order"},
			{"-graph-op", "induced", "-nodes", "sales.order"},
			{"-graph-op", "induced", "-nodes", "semantic-data:sales.order,"},
			{"-graph-op", "induced", "-nodes", ":sales.order"},
			{"-graph-op", "induced", "-nodes", "semantic-data:"},
			{"-graph-op", "induced", "-nodes", "three-element-data:sales.order"},
			{"-graph-op", "neighborhood", "-subject-kind", "not-a-kind", "-subject-id", "sales.order"},
			{"-graph-op", "neighborhood", "-subject-id", "sales.order"},
			{"-graph-op", "neighborhood", "-subject-kind", "semantic-data", "-subject-id", "sales.order",
				"-depth", "not-a-number"},
			{"-graph-op", "degrees", "-subject-id="},
			{"-graph-op", "degrees", "-subject-kind", "semantic-data"},
			{"-graph-op", "degrees", "-subject-id", "sales.order"},
			{"-graph-op", "degrees", "-to-subject-kind", "semantic-data"},
			{"-graph-op", "degrees", "-to-subject-id", "sales.order"},
			{"-graph-op", "degrees", "-nodes", "semantic-data:sales.order"},
			{"-graph-op", "degrees", "-figure", "network"},
			{"-edit", "-subject-id", "sales.order"},
			{"-edit", "-nodes", "semantic-data:sales.order"},
			{"-graph-op", "neighborhood", "-subject-kind", "semantic-data", "-subject-id", "sales.order",
				"-subject-id", "sales.order"},
		} {
			var failure cliResultEnvelope
			argv := append([]string{"graph", "-workspace", missing}, args...)
			if err := json.Unmarshal(run(2, argv...), &failure); err != nil {
				t.Fatalf("argv=%q must return JSON: %v", argv, err)
			}
			if failure.SchemaVersion != "tei.cli.graph/v1" || failure.OK || failure.Error == nil ||
				failure.Error.Code != "INVALID_ARGUMENT" || failure.Result != nil {
				t.Fatalf("argv=%q must fail before reading the Workspace: %+v", argv, failure)
			}
			if args[0] == "-edit" && !strings.Contains(failure.Error.Message, "walk flags") {
				t.Fatalf("argv=%q must reject the walk selectors: %+v", argv, failure)
			}
		}
	})
	var existingSource cliResultEnvelope
	if err := json.Unmarshal(run(0, "source-index", "-workspace", reference,
		"-subject-kind", "query", "-subject-id", "order_entry.recent_orders"), &existingSource); err != nil {
		t.Fatalf("source-index existing subject must be JSON: %v", err)
	}
	if !existingSource.OK || existingSource.Mode != "subject" || existingSource.Result == nil {
		t.Fatalf("existing Source Index subject regressed: %+v", existingSource)
	}
	var invalidInspect cliInspectionReport
	if err := json.Unmarshal(run(2, "inspect", "-workspace", reference, "-subject-kind", "semantic-data"), &invalidInspect); err != nil {
		t.Fatalf("inspect invalid argument not JSON: %v", err)
	}
	// A missing flag is an argument problem, not an unusable subject value;
	// every command answers it with INVALID_ARGUMENT (#3733).
	if invalidInspect.OK || invalidInspect.Error == nil || invalidInspect.Error.Code != "INVALID_ARGUMENT" {
		t.Fatalf("wrong inspect missing-flag result: %+v", invalidInspect)
	}

	// Malformed and unrelated flags must use one JSON envelope, without the
	// legacy FlagSet stderr-only exit path that is hard for LLMs to interpret.
	for _, args := range [][]string{
		{"trace", "-limit", "not-an-integer"},
		{"trace", "-no-such-option", "x"},
		{"trace", "-workspace", reference, "-environment", "dev"},
		{"inspect", "-workspace", reference, "-scope", "foreign"},
		{"inspect", "-limit", "1"},
	} {
		var failure struct {
			SchemaVersion string                `json:"schemaVersion"`
			OK            bool                  `json:"ok"`
			Error         *cliInspectionFailure `json:"error"`
		}
		if err := json.Unmarshal(run(2, args...), &failure); err != nil {
			t.Fatalf("argv=%q invalid args must return JSON: %v", args, err)
		}
		if failure.OK || failure.Error == nil ||
			failure.Error.Code != "INVALID_ARGUMENT" ||
			(failure.SchemaVersion != "tei.cli.trace/v0" &&
				failure.SchemaVersion != "tei.cli.inspect/v0") {
			t.Fatalf("argv=%q invalid argument envelope: %+v", args, failure)
		}
	}
	// Exercise argv, JSON, stdout/stderr and exit code for typed trace.
	var traceSummary cliTraceReport
	if err := json.Unmarshal(run(0,
		"trace", "-workspace", reference, "-scope", "reference-observation",
		"-subject-kind", "semantic-relation", "-subject-id", "sales.order.customer",
		"-mode", "summary"), &traceSummary); err != nil {
		t.Fatalf("trace summary must be JSON: %v", err)
	}
	if !traceSummary.OK || traceSummary.Result == nil ||
		traceSummary.Result.Trace.Total < 2 || len(traceSummary.Result.Trace.Rows) != 0 {
		t.Fatalf("unexpected typed trace summary: %+v", traceSummary)
	}
	var inspectRelation cliInspectionReport
	if err := json.Unmarshal(run(0,
		"inspect", "-workspace", reference,
		"-subject-kind", "semantic-relation", "-subject-id", "sales.order.customer",
	), &inspectRelation); err != nil {
		t.Fatalf("inspect relation must be JSON: %v", err)
	}
	if !inspectRelation.OK || inspectRelation.Result == nil ||
		inspectRelation.Result.Subject != traceSummary.Result.Trace.Subject.Subject ||
		inspectRelation.Result.WorldFingerprint != traceSummary.Result.WorldFingerprint ||
		inspectRelation.Result.SourceIndexFingerprint != traceSummary.Result.SourceIndexFingerprint {
		t.Fatalf("inspect and trace disagree on identity or projection snapshot: inspect=%+v trace=%+v", inspectRelation, traceSummary)
	}
	if len(traceSummary.Result.Source.References) == 0 ||
		len(inspectRelation.Result.Sources.References) == 0 ||
		traceSummary.Result.Source.References[0].ArtifactPath !=
			inspectRelation.Result.Sources.References[0].ArtifactPath {
		t.Fatalf("inspect and trace disagree on provenance: inspect=%+v trace=%+v", inspectRelation.Result.Sources, traceSummary.Result.Source)
	}
	var traceFull cliTraceReport
	if err := json.Unmarshal(run(0,
		"trace", "-workspace", reference, "-scope", "reference-observation",
		"-subject-kind", "semantic-relation", "-subject-id", "sales.order.customer",
		"-mode", "full", "-limit", "1",
		"-expected-fingerprint", traceSummary.Result.SnapshotFingerprint), &traceFull); err != nil {
		t.Fatalf("trace full must be JSON: %v", err)
	}
	if !traceFull.OK || traceFull.Result == nil ||
		len(traceFull.Result.Trace.Rows) != 1 ||
		traceFull.Result.Trace.NextOffset == nil {
		t.Fatalf("wrong trace full result: %+v", traceFull)
	}
	var traceStale cliTraceReport
	if err := json.Unmarshal(run(1,
		"trace", "-workspace", reference, "-scope", "reference-observation",
		"-subject-kind", "semantic-relation", "-subject-id", "sales.order.customer",
		"-mode", "full", "-limit", "1", "-offset", "1",
		"-expected-fingerprint", "sha256:stale"), &traceStale); err != nil {
		t.Fatalf("trace stale must be JSON: %v", err)
	}
	if traceStale.OK || traceStale.Error == nil ||
		traceStale.Error.Code != "STALE_SNAPSHOT" {
		t.Fatalf("incorrect stale result: %+v", traceStale)
	}

	writeWorkspaceFile(t, root, "semantic/sales/empty.tei", "namespace sales\n\ndata Order {\n    attribute orderId type }\n}\n")
	var broken cliValidationReport
	if err := json.Unmarshal(run(1, "validate", "-workspace", root, "-json"), &broken); err != nil {
		t.Fatal(err)
	}
	if broken.OK || len(broken.Diagnostics) == 0 || broken.Diagnostics[0].Diagnostic.Code != "PARSE_ERROR" {
		t.Fatalf("parse diagnostics missing: %+v", broken)
	}
	// A parse failure has source coordinates, never a fabricated Subject.
	if broken.Diagnostics[0].Diagnostic.Subject != nil ||
		len(broken.Diagnostics[0].Sources) == 0 ||
		!strings.HasSuffix(broken.Diagnostics[0].Sources[0].ArtifactPath, "empty.tei") {
		t.Fatalf("invalid parse source projection: %+v", broken.Diagnostics[0])
	}
}

func TestValidateJSONDoesNotDependOnOutputFile(t *testing.T) {
	root := t.TempDir()
	writeWorkspaceFile(t, root, "tei.workspace.yaml", "workspace: cli_contract\nformatVersion: 1\nsources:\n  - semantic\n")
	writeWorkspaceFile(t, root, "semantic/sales/empty.tei", "namespace sales\n")
	var result bytes.Buffer
	code, err := validateWorkspaceJSON(&result, root)
	if err != nil || code != 0 || !json.Valid(result.Bytes()) {
		t.Fatalf("JSON validation failure: %d %v %q", code, err, result.String())
	}
	// JSON mode is a read-only view, not a hidden write of a derived artifact.
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("unexpected write in workspace root: %v", entries)
	}
}
