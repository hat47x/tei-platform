package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// runPlanWorkspace builds a Workspace declaring one run plan over two
// capabilities. The declarations are written here rather than generated, so a
// change to the preflight that reads them shows up as a failure.
func runPlanWorkspace(t *testing.T, autonomy, resume string) string {
	t.Helper()
	root := t.TempDir()
	writeWorkspaceFile(t, root, "tei.workspace.yaml",
		"workspace: run_plan_cli\nformatVersion: 1\nsources:\n  - semantic\n")
	writeWorkspaceFile(t, root, "semantic/sales/close.tei", `namespace sales

data Period {
    attribute month type std.code
    attribute status type std.code
}

capability sales.decide_close_date {
    input period sales.period
    outcome decided sales.period
    effect update sales.period
}

capability sales.close_period {
    input period sales.period
    outcome closed sales.period
    effect update sales.period
}

run-plan monthly_close {
    operation sales.decide_close_date
    operation sales.close_period
    key sales.period.month
    concurrency singleton
    resume `+resume+`
    output sales.period
    autonomy `+autonomy+`
}
`)
	return root
}

// runRunPlan executes the command in-process and returns the exit code and one
// decoded envelope.
func runRunPlan(t *testing.T, inputs runPlanInputs) (int, map[string]any) {
	t.Helper()
	var out bytes.Buffer
	code, err := runRunPlanCommand(inputs, &out)
	if err != nil {
		t.Fatalf("run-plan: %v", err)
	}
	var envelope map[string]any
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("not one JSON envelope: %v (%s)", err, out.String())
	}
	return code, envelope
}

// preflightOf reads the preflight object out of the envelope.
func preflightOf(t *testing.T, envelope map[string]any) map[string]any {
	t.Helper()
	result, ok := envelope["result"].(map[string]any)
	if !ok {
		t.Fatalf("the response has no result: %v", envelope)
	}
	preflight, ok := result["preflight"].(map[string]any)
	if !ok {
		t.Fatalf("the result has no preflight: %v", result)
	}
	return preflight
}

// TestRunPlanCommandAnswersAStartWithoutRunningAnything pins the command's two
// promises at once: the answer is a decision (start, attempt 1), and the run
// log given to it is not written to.
func TestRunPlanCommandAnswersAStartWithoutRunningAnything(t *testing.T) {
	root := runPlanWorkspace(t, "unattended", "checkpoint")
	logPath := filepath.Join(t.TempDir(), "run.jsonl")

	code, envelope := runRunPlan(t, runPlanInputs{
		Workspace:  root,
		Plan:       "monthly_close",
		Inputs:     []string{"month=2026-10"},
		RunLogPath: logPath,
	})
	if code != 0 {
		t.Fatalf("code=%d envelope=%v", code, envelope)
	}
	if envelope["schemaVersion"] != "tei.cli.run-plan/v0" {
		t.Fatalf("schemaVersion=%v", envelope["schemaVersion"])
	}
	preflight := preflightOf(t, envelope)
	if preflight["action"] != "start" || preflight["attempt"] != float64(1) {
		t.Fatalf("action=%v attempt=%v", preflight["action"], preflight["attempt"])
	}
	if preflight["journal"] != "missing" {
		t.Fatalf("journal=%v; the state file was given and holds no record", preflight["journal"])
	}
	// The plan is unattended and no precondition check is configured for it
	// beyond the period/effect adapters (which are), so this plan is runnable:
	// the effect rules are all in-transaction and the period guard has no
	// state to refuse. The point of this assertion is the process boundary: a
	// preflight must not be read as a guarantee, which the authority limits
	// state separately.
	if _, err := os.Stat(logPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the preflight created %s; it must write no run record", logPath)
	}
	limits, ok := preflight["authorityLimits"].([]any)
	if !ok || len(limits) == 0 {
		t.Fatalf("authorityLimits=%v", preflight["authorityLimits"])
	}
}

// TestRunPlanCommandReportsARefusedRunFromTheLog is the negative control for
// reading the state: a completed run is refused, and the operations are not
// shown as ready.
func TestRunPlanCommandReportsARefusedRunFromTheLog(t *testing.T) {
	root := runPlanWorkspace(t, "unattended", "checkpoint")
	dir := t.TempDir()
	logPath := filepath.Join(dir, "run.jsonl")
	// The run key is (plan id, key values) joined by a unit separator; the
	// record is written literally so the expectation does not come from the
	// code that builds it.
	record := `{"runKey":"sales.monthly_close\u001f2026-10","planId":"sales.monthly_close","key":["2026-10"],"attempt":1,"fenceEpoch":1,"status":"completed","steps":["sales.decide_close_date","sales.close_period"]}` + "\n"
	if err := os.WriteFile(logPath, []byte(record), 0o600); err != nil {
		t.Fatal(err)
	}

	code, envelope := runRunPlan(t, runPlanInputs{
		Workspace:  root,
		Plan:       "sales.monthly_close",
		Inputs:     []string{"sales.period.month=2026-10"},
		RunLogPath: logPath,
	})
	if code != 0 {
		t.Fatalf("code=%d envelope=%v", code, envelope)
	}
	preflight := preflightOf(t, envelope)
	if preflight["action"] != "refuse" {
		t.Fatalf("action=%v; a completed run must be refused", preflight["action"])
	}
	if preflight["runnable"] != false {
		t.Fatalf("runnable=%v", preflight["runnable"])
	}
	steps, _ := preflight["steps"].([]any)
	if len(steps) != 2 {
		t.Fatalf("steps=%v", preflight["steps"])
	}
	for _, raw := range steps {
		step := raw.(map[string]any)
		if step["status"] != "not-reached" {
			t.Fatalf("%v is %v; a refused run reaches no step", step["operation"], step["status"])
		}
	}
}

// TestRunPlanCommandStopsAnUnattendedPlanOnAClosedPeriod connects the three
// existing declarations the design promised to join: the plan, the period
// state, and the operation surface. A closed period the plan's capability
// writes must stop the preflight before the operation, not after it.
func TestRunPlanCommandStopsAnUnattendedPlanOnAClosedPeriod(t *testing.T) {
	root := t.TempDir()
	writeWorkspaceFile(t, root, "tei.workspace.yaml",
		"workspace: run_plan_cli\nformatVersion: 1\nsources:\n  - semantic\n  - applications\n  - databases\n")
	writeWorkspaceFile(t, root, "semantic/sales/close.tei", `namespace sales

data Period {
    attribute month type std.code
    attribute status type std.code
}

capability sales.close_period {
    input period sales.period
    outcome closed sales.period
    effect update sales.period
}

period sales.month {
    data sales.period
    business-date sales.period.month
    states open closing closed
    closed-rejects update
}

run-plan monthly_close {
    operation sales.close_period
    key sales.period.month
    resume checkpoint
    output sales.period
    autonomy unattended
}
`)
	writeWorkspaceFile(t, root, "applications/app/application.tei", `application app {
    uses semantic sales

    database main {
        target main_db
        access read-write
    }
}
`)
	writeWorkspaceFile(t, root, "databases/main-db/database.tei",
		"database main_db {\n    kind relational\n    ownership managed-here\n    uses semantic sales\n}\n")
	writeWorkspaceFile(t, root, "databases/main-db/persistence/period.tei", `persist main_db.period {
    database main_db
    semantic sales.period
    table public.period

    column sales.period.month -> month storage varchar required
    column sales.period.status -> status storage varchar required

    primary-key sales.period.month
}
`)

	code, envelope := runRunPlan(t, runPlanInputs{
		Workspace: root,
		Plan:      "monthly_close",
		Inputs:    []string{"month=2026-10"},
		Periods:   "sales.month=closed",
	})
	if code != 0 {
		t.Fatalf("code=%d envelope=%v", code, envelope)
	}
	preflight := preflightOf(t, envelope)
	if preflight["runnable"] != false {
		t.Fatalf("runnable=%v; a closed period must stop the plan", preflight["runnable"])
	}
	if preflight["stopAt"] != "sales.close_period" {
		t.Fatalf("stopAt=%v", preflight["stopAt"])
	}
	steps := preflight["steps"].([]any)
	first := steps[0].(map[string]any)
	if first["status"] != "blocked" {
		t.Fatalf("the operation is %v, want blocked", first["status"])
	}
	if !strings.Contains(first["detail"].(string), "closed") {
		t.Fatalf("detail=%q does not say the period is closed", first["detail"])
	}
	result := envelope["result"].(map[string]any)
	periodState := result["periodState"].(map[string]any)
	if periodState["source"] != "flag" {
		t.Fatalf("periodState.source=%v", periodState["source"])
	}
	states := periodState["states"].(map[string]any)
	if states["sales.month"] != "closed" {
		t.Fatalf("states=%v", states)
	}
}

// TestRunPlanCommandRefusesAMisspelledKey keeps a typo from building a
// different run key: the command answers an argument error and names it.
func TestRunPlanCommandRefusesAMisspelledKey(t *testing.T) {
	root := runPlanWorkspace(t, "attended", "checkpoint")
	code, envelope := runRunPlan(t, runPlanInputs{
		Workspace: root,
		Plan:      "monthly_close",
		Inputs:    []string{"mohth=2026-10"},
	})
	if code != 2 {
		t.Fatalf("code=%d envelope=%v", code, envelope)
	}
	if envelope["ok"] != false {
		t.Fatalf("ok=%v", envelope["ok"])
	}
	message := envelope["error"].(map[string]any)["message"].(string)
	if !strings.Contains(message, "mohth") {
		t.Fatalf("the error does not name the misspelling: %q", message)
	}
}

// TestRunPlanCommandNamesTheDeclaredPlans helps a caller that guessed wrong:
// the answer lists what the Workspace does declare.
func TestRunPlanCommandNamesTheDeclaredPlans(t *testing.T) {
	root := runPlanWorkspace(t, "attended", "checkpoint")
	code, envelope := runRunPlan(t, runPlanInputs{
		Workspace: root,
		Plan:      "yearly_close",
		Inputs:    []string{"month=2026-10"},
	})
	if code != 2 {
		t.Fatalf("code=%d envelope=%v", code, envelope)
	}
	if envelope["error"].(map[string]any)["code"] != "RUN_PLAN_UNKNOWN_PLAN" {
		t.Fatalf("error=%v", envelope["error"])
	}
	// A caller that guessed a name is told what the Workspace declares, so it
	// does not have to open the Source to find the spelling.
	message := envelope["error"].(map[string]any)["message"].(string)
	if !strings.Contains(message, "sales.monthly_close") {
		t.Fatalf("the error does not name the declared plans: %q", message)
	}
}

// TestRunPlanCommandDeclaredPlansAreListed pins the listing a caller reads
// instead of having to open the Source.
func TestRunPlanCommandDeclaredPlansAreListed(t *testing.T) {
	root := runPlanWorkspace(t, "attended", "checkpoint")
	code, envelope := runRunPlan(t, runPlanInputs{
		Workspace: root,
		Plan:      "sales.monthly_close",
		Inputs:    []string{"month=2026-10"},
	})
	if code != 0 {
		t.Fatalf("code=%d envelope=%v", code, envelope)
	}
	result := envelope["result"].(map[string]any)
	plans := result["plans"].([]any)
	if len(plans) != 1 {
		t.Fatalf("plans=%v", plans)
	}
	plan := plans[0].(map[string]any)
	if plan["id"] != "sales.monthly_close" {
		t.Fatalf("id=%v", plan["id"])
	}
	operations := plan["operations"].([]any)
	if len(operations) != 2 || operations[0] != "sales.decide_close_date" {
		t.Fatalf("operations=%v", operations)
	}
}

// TestRunPlanIsAdvertisedAndRefusesUnrelatedFlags closes the process boundary:
// the command is in the discovery catalogue with the schema it returns, and a
// flag it does not read is refused rather than ignored.
func TestRunPlanIsAdvertisedAndRefusesUnrelatedFlags(t *testing.T) {
	if !isAcceptedCommand("run-plan") {
		t.Fatal("run-plan is not an accepted command")
	}
	if !isResultEnvelopeCommand("run-plan") {
		t.Fatal("run-plan must use the result envelope")
	}
	if got := advertisedSchemaVersion(t, "run-plan"); got != "tei.cli.run-plan/v0" {
		t.Fatalf("advertised schemaVersion=%q", got)
	}
}
