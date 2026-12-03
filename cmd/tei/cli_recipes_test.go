package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os/exec"
	"strings"
	"testing"
)

// recipesReport is the envelope result shape this test reads. It is declared
// here rather than imported from internal/operations so the test fails when the
// CLI stops writing the fields, not when the struct changes shape.
type recipesReport struct {
	SchemaVersion    string `json:"schemaVersion"`
	Effect           string `json:"effect"`
	Application      string `json:"application"`
	WorldFingerprint string `json:"worldFingerprint"`
	ModelRevision    string `json:"modelRevision"`
	Rule             struct {
		ID          string `json:"id"`
		Version     string `json:"version"`
		Fingerprint string `json:"fingerprint"`
	} `json:"rule"`
	Compositions []struct {
		Application  string   `json:"application"`
		Data         string   `json:"data"`
		Operations   []string `json:"operations"`
		OperationIDs []string `json:"operationIds"`
		Declarations []struct {
			Pattern string `json:"pattern"`
			Kind    string `json:"kind"`
			Via     string `json:"via"`
			Subject string `json:"subject"`
		} `json:"declarations"`
		Gaps  []map[string]any `json:"gaps"`
		State string           `json:"state"`
		Basis string           `json:"basis"`
	} `json:"compositions"`
	// Unreached holds the declarations the projection could not place beside a
	// Data, with the reason. The reference Workspace declares two of them, and
	// they are written here from its declarations, not from the code's output.
	Unreached []struct {
		Application string `json:"application"`
		Pattern     string `json:"pattern"`
		Kind        string `json:"kind"`
		Subject     string `json:"subject"`
		Reason      string `json:"reason"`
		Detail      string `json:"detail"`
		Next        *struct {
			Kind     string   `json:"kind"`
			Subject  string   `json:"subject"`
			Elements []string `json:"elements"`
			Where    string   `json:"where"`
			Detail   string   `json:"detail"`
			Basis    string   `json:"basis"`
		} `json:"next"`
	} `json:"unreached"`
	Summary struct {
		Compositions int `json:"compositions"`
		Usable       int `json:"usable"`
		Partial      int `json:"partial"`
		Blocked      int `json:"blocked"`
		Unreached    int `json:"unreached"`
		Undeclared   int `json:"undeclared"`
		Declared     int `json:"declared"`
	} `json:"summary"`
	AuthorityLimits []string `json:"authorityLimits"`
}

// The tests below share one build of the CLI: each build costs most of the run,
// and the command under test does not depend on which test launched it.
func TestRecipesCommand(t *testing.T) {
	binary := buildCLIForLifecycle(t)

	run := func(args ...string) (int, string, string) {
		t.Helper()
		cmd := exec.Command(binary, args...)
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		code := 0
		if err := cmd.Run(); err != nil {
			var exit *exec.ExitError
			if !errors.As(err, &exit) {
				t.Fatalf("CLI execution: %v", err)
			}
			code = exit.ExitCode()
		}
		return code, stdout.String(), stderr.String()
	}
	decode := func(t *testing.T, body string) recipesReport {
		t.Helper()
		var envelope struct {
			SchemaVersion string        `json:"schemaVersion"`
			OK            bool          `json:"ok"`
			Result        recipesReport `json:"result"`
		}
		if err := json.Unmarshal([]byte(body), &envelope); err != nil {
			t.Fatalf("not one JSON envelope: %v: %s", err, body)
		}
		if !envelope.OK || envelope.SchemaVersion != "tei.cli.recipes/v0" {
			t.Fatalf("envelope = schemaVersion %q ok %v: %s", envelope.SchemaVersion, envelope.OK, body)
		}
		return envelope.Result
	}

	t.Run("reference workspace", func(t *testing.T) {
		// The expectations are read from the reference Workspace's declarations,
		// not from a previous run:
		//   - order_entry declares browse + record on sales.order,
		//   - header-detail twice through sales.order.lines,
		//   - a reference through sales.order.customer, which has no persistence
		//     mapping in this Workspace, so it composes nothing,
		//   - a command whose capability declares no effect, which names no Data.
		code, body, stderr := run("recipes", "-workspace", "../../reference/workspace", "-application", "order_entry")
		if code != 0 {
			t.Fatalf("recipes failed: exit=%d stderr=%q", code, stderr)
		}
		report := decode(t, body)
		if report.SchemaVersion != "tei.operations.standard-recipes/v0" {
			t.Fatalf("result schemaVersion = %q", report.SchemaVersion)
		}
		if report.Effect != "read-only" || report.WorldFingerprint == "" || report.ModelRevision == "" {
			t.Fatalf("report is not bound to the read model: %+v", report)
		}
		if report.Rule.ID != "tei.operations.standard-recipes" || report.Rule.Fingerprint == "" {
			t.Fatalf("rule identity is missing: %+v", report.Rule)
		}
		if len(report.Compositions) != 2 {
			t.Fatalf("compositions = %d, want the two Data with a persistence mapping: %+v",
				len(report.Compositions), report.Compositions)
		}

		byData := map[string]struct {
			operations []string
			state      string
			patterns   []string
		}{}
		for _, composition := range report.Compositions {
			patterns := make([]string, 0, len(composition.Declarations))
			for _, declaration := range composition.Declarations {
				patterns = append(patterns, declaration.Pattern+"="+declaration.Via)
			}
			byData[composition.Data] = struct {
				operations []string
				state      string
				patterns   []string
			}{operations: composition.Operations, state: composition.State, patterns: patterns}
		}

		order, ok := byData["sales.order"]
		if !ok {
			t.Fatalf("sales.order is missing: %+v", report.Compositions)
		}
		if got, want := strings.Join(order.operations, ","), "list,read,create,update"; got != want {
			t.Fatalf("sales.order operations = %q, want %q", got, want)
		}
		if order.state != "usable" {
			t.Fatalf("sales.order state = %q, want usable", order.state)
		}
		if got, want := strings.Join(order.patterns, ","), "order_entry.recent_orders=data,order_entry.order_record=data"; got != want {
			t.Fatalf("sales.order declarations = %q, want %q", got, want)
		}
		for _, pattern := range order.patterns {
			if strings.HasPrefix(pattern, "order_entry.submit_order=") {
				t.Fatalf("an effectless command was attached to sales.order: %v", order.patterns)
			}
		}

		lines, ok := byData["sales.order_line"]
		if !ok {
			t.Fatalf("sales.order_line is missing: %+v", report.Compositions)
		}
		if got, want := strings.Join(lines.patterns, ","),
			"order_entry.order_lines=relation,order_entry.order_lines_from_day=relation"; got != want {
			t.Fatalf("sales.order_line declarations = %q, want %q", got, want)
		}

		if report.Summary.Compositions != len(report.Compositions) || report.Summary.Compositions == 0 {
			t.Fatalf("summary does not count its own compositions: %+v", report.Summary)
		}
		if report.Summary.Usable+report.Summary.Partial+report.Summary.Blocked != report.Summary.Compositions {
			t.Fatalf("state counts do not add up: %+v", report.Summary)
		}
		if report.Summary.Declared != 2 || report.Summary.Undeclared != 0 {
			t.Fatalf("summary declared=%d undeclared=%d, want 2 and 0", report.Summary.Declared, report.Summary.Undeclared)
		}
		// The two declarations that reach no Data are reported with their reason
		// rather than dropped. The reference Workspace is why this expectation is
		// concrete: submit_order's capability declares no effect, and
		// customer_reference names customer.customer, which has no persistence
		// mapping in this Workspace.
		unreached := map[string]string{}
		for _, declaration := range report.Unreached {
			unreached[declaration.Pattern] = declaration.Reason + "/" + declaration.Subject
		}
		if len(unreached) != 2 {
			t.Fatalf("unreached = %+v, want the two declarations that reach no Data", report.Unreached)
		}
		if got, want := unreached["order_entry.submit_order"], "capability-without-effect/sales.order.submit"; got != want {
			t.Fatalf("submit_order unreached = %q, want %q", got, want)
		}
		if got, want := unreached["order_entry.customer_reference"], "no-persistence/customer.customer"; got != want {
			t.Fatalf("customer_reference unreached = %q, want %q", got, want)
		}
		if report.Summary.Unreached != len(report.Unreached) {
			t.Fatalf("summary unreached=%d, list=%d", report.Summary.Unreached, len(report.Unreached))
		}
		if len(report.AuthorityLimits) == 0 {
			t.Fatal("report declares no authority limits")
		}
	})

	t.Run("declarations that reach no data are explained", func(t *testing.T) {
		// repair_intake declares one reference through a relation to
		// customer.customer and has no persistence mapping at all. Before the
		// unreached list existed this report was an empty composition list with
		// no reason; now the one declaration is named with its stop point.
		code, body, stderr := run("recipes", "-workspace", "../../reference/workspace", "-application", "repair_intake")
		if code != 0 {
			t.Fatalf("recipes repair_intake: exit=%d stderr=%q", code, stderr)
		}
		report := decode(t, body)
		if len(report.Compositions) != 0 {
			t.Fatalf("repair_intake composes nothing, but the report has %+v", report.Compositions)
		}
		if len(report.Unreached) != 1 {
			t.Fatalf("unreached = %+v, want the one declared reference", report.Unreached)
		}
		got := report.Unreached[0]
		if got.Pattern != "repair_intake.customer_reference" || got.Reason != "no-persistence" ||
			got.Subject != "customer.customer" {
			t.Fatalf("unreached = %+v, want the reference reported with no-persistence", got)
		}
		if report.Summary.Unreached != 1 || report.Summary.Compositions != 0 {
			t.Fatalf("summary = %+v", report.Summary)
		}
		// The diagnosis is paired with the one declaration that would clear it,
		// derived from declarations already in the Workspace: master_data already
		// declares the customer namespace, so the proposal names it rather than
		// inventing a database.
		if got.Next == nil {
			t.Fatalf("unreached = %+v, want a next declaration", got)
		}
		if got.Next.Kind != "persistence" || got.Next.Subject != "customer.customer" || got.Next.Where != "master_data" {
			t.Fatalf("next = %+v, want a persistence mapping for customer.customer in master_data", got.Next)
		}
	})

	t.Run("application filter", func(t *testing.T) {
		// reference/model-driven-pattern declares two Applications. Without
		// -application both are reported; a filter narrows, never widens.
		code, body, stderr := run("recipes", "-workspace", "../../reference/model-driven-pattern/workspace")
		if code != 0 {
			t.Fatalf("recipes without -application: exit=%d stderr=%q", code, stderr)
		}
		all := decode(t, body)
		applications := map[string]bool{}
		for _, composition := range all.Compositions {
			applications[composition.Application] = true
		}
		if len(applications) < 2 {
			t.Fatalf("the Workspace declares more than one Application, but the report covers %v", applications)
		}

		code, body, stderr = run("recipes", "-workspace", "../../reference/model-driven-pattern/workspace", "-application", "roster")
		if code != 0 {
			t.Fatalf("recipes with -application: exit=%d stderr=%q", code, stderr)
		}
		filtered := decode(t, body)
		if len(filtered.Compositions) == 0 {
			t.Fatal("the filter dropped every composition")
		}
		for _, composition := range filtered.Compositions {
			if composition.Application != "roster" {
				t.Fatalf("the filter kept another application: %+v", composition)
			}
		}
		if len(filtered.Compositions) >= len(all.Compositions) {
			t.Fatalf("the filter did not narrow the report: filtered=%d all=%d",
				len(filtered.Compositions), len(all.Compositions))
		}

		code, body, stderr = run("recipes", "-workspace", "../../reference/model-driven-pattern/workspace",
			"-application", "no_such_application")
		if code != 0 {
			t.Fatalf("recipes with an unknown application must still answer: exit=%d stderr=%q", code, stderr)
		}
		empty := decode(t, body)
		if len(empty.Compositions) != 0 {
			t.Fatalf("an unknown application widened the report: %+v", empty.Compositions)
		}
	})

	t.Run("argument failures are envelopes", func(t *testing.T) {
		for _, args := range [][]string{
			{"recipes"},
			{"recipes", "-workspace", "../../reference/workspace", "extra"},
			{"recipes", "-workspace", "../../reference/workspace", "-subject-kind", "x"},
		} {
			code, stdout, stderr := run(args...)
			if code != 2 {
				t.Fatalf("argv=%q: exit=%d stderr=%q, want 2", args, code, stderr)
			}
			var envelope struct {
				SchemaVersion string      `json:"schemaVersion"`
				OK            bool        `json:"ok"`
				Error         *cliFailure `json:"error"`
			}
			if err := json.Unmarshal([]byte(stdout), &envelope); err != nil {
				t.Fatalf("argv=%q did not write one envelope: %v (%s)", args, err, stdout)
			}
			if envelope.OK || envelope.Error == nil || envelope.Error.Code != "INVALID_ARGUMENT" {
				t.Fatalf("argv=%q envelope = %+v", args, envelope)
			}
			if envelope.SchemaVersion != "tei.cli.recipes/v0" {
				t.Fatalf("argv=%q schemaVersion = %q", args, envelope.SchemaVersion)
			}
		}
	})
}
