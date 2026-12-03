package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// runPlanCalendarWorkspace declares a calendar and a month period, so the
// business-date derivation has a declaration to read. The fiscal year starts in
// April, which makes October 2026 the 7th month of the fiscal year labelled
// 2027 (the calendar package names a fiscal year by the year it ends in).
func runPlanCalendarWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeWorkspaceFile(t, root, "tei.workspace.yaml",
		"workspace: run_plan_date\nformatVersion: 1\nsources:\n  - semantic\n")
	writeWorkspaceFile(t, root, "semantic/sales/close.tei", `namespace sales

data Order {
    attribute orderedon type std.date
}

capability sales.close {
    input order sales.order
    outcome closed sales.order
    effect update sales.order
}

calendar sales.fiscal {
    fiscal-year starts month 4
    week starts monday
}

period sales.month {
    data sales.order
    business-date sales.order.orderedon
    calendar sales.fiscal
    states open closing closed
    closed-rejects update
}

run-plan monthly_close {
    operation sales.close
    key sales.order.orderedon
    resume checkpoint
    output sales.order
    autonomy attended
}
`)
	return root
}

// TestRunPlanDerivesTheKeyFromABusinessDate is the schedule-execution bridge: a
// scheduler knows the date it fired for, not the fiscal month the date
// identifies. The command answers the derived value, and the run key carries it.
func TestRunPlanDerivesTheKeyFromABusinessDate(t *testing.T) {
	root := runPlanCalendarWorkspace(t)
	code, envelope := runRunPlan(t, runPlanInputs{
		Workspace:    root,
		Plan:         "monthly_close",
		BusinessDate: "2026-10-15",
		TimeZone:     "Asia/Tokyo",
	})
	if code != 0 {
		t.Fatalf("code=%d envelope=%v", code, envelope)
	}
	preflight := preflightOf(t, envelope)
	// The expected value is computed from the declaration, not from the code:
	// an April start and the ending-year label make October 2026 fiscal 2027-07.
	if preflight["runKey"] != "sales.monthly_close\x1f2027-07" {
		t.Fatalf("runKey=%v; the business date did not reach the run identity", preflight["runKey"])
	}
	values, _ := preflight["keyValues"].([]any)
	if len(values) != 1 || values[0] != "2027-07" {
		t.Fatalf("keyValues=%v", preflight["keyValues"])
	}
}

// TestRunPlanRefusesBothKeyForms keeps a caller from having two sources for the
// run key, which would leave the record unable to say which one identified it.
func TestRunPlanRefusesBothKeyForms(t *testing.T) {
	root := runPlanCalendarWorkspace(t)
	code, envelope := runRunPlan(t, runPlanInputs{
		Workspace:    root,
		Plan:         "monthly_close",
		Inputs:       []string{"orderedon=2027-07"},
		BusinessDate: "2026-10-15",
		TimeZone:     "Asia/Tokyo",
	})
	if code != 2 {
		t.Fatalf("code=%d envelope=%v", code, envelope)
	}
	message := envelope["error"].(map[string]any)["message"].(string)
	if !strings.Contains(message, "give one") {
		t.Fatalf("message=%q does not say the two forms conflict", message)
	}
}

// TestRunPlanRefusesABusinessDateWithoutAZone pins that the answer cannot depend
// on the host's zone: without -time-zone the derivation is refused.
func TestRunPlanRefusesABusinessDateWithoutAZone(t *testing.T) {
	root := runPlanCalendarWorkspace(t)
	code, envelope := runRunPlan(t, runPlanInputs{
		Workspace:    root,
		Plan:         "monthly_close",
		BusinessDate: "2026-10-15",
	})
	if code != 2 {
		t.Fatalf("code=%d envelope=%v", code, envelope)
	}
	message := envelope["error"].(map[string]any)["message"].(string)
	if !strings.Contains(message, "time-zone") {
		t.Fatalf("message=%q does not name the missing zone", message)
	}
}

// TestRunPlanRefusesAMalformedBusinessDate keeps a mistyped date from becoming
// a different run.
func TestRunPlanRefusesAMalformedBusinessDate(t *testing.T) {
	root := runPlanCalendarWorkspace(t)
	code, envelope := runRunPlan(t, runPlanInputs{
		Workspace:    root,
		Plan:         "monthly_close",
		BusinessDate: "2026-13-40",
		TimeZone:     "Asia/Tokyo",
	})
	if code != 2 {
		t.Fatalf("code=%d envelope=%v", code, envelope)
	}
}

// TestRunPlanReadsAHolidaySet shows the supplied set is read and a malformed one
// is refused rather than silently ignored: a calendar that lost its holidays
// would move business-day answers without saying so.
func TestRunPlanReadsAHolidaySet(t *testing.T) {
	root := runPlanCalendarWorkspace(t)
	dir := t.TempDir()
	good := filepath.Join(dir, "holidays.json")
	if err := os.WriteFile(good, []byte(`["2026-10-01"]`), 0o644); err != nil {
		t.Fatal(err)
	}
	code, envelope := runRunPlan(t, runPlanInputs{
		Workspace:    root,
		Plan:         "monthly_close",
		BusinessDate: "2026-10-15",
		TimeZone:     "Asia/Tokyo",
		Holidays:     good,
	})
	if code != 0 {
		t.Fatalf("code=%d envelope=%v", code, envelope)
	}

	bad := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(bad, []byte(`{"not":"a list"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	code, envelope = runRunPlan(t, runPlanInputs{
		Workspace:    root,
		Plan:         "monthly_close",
		BusinessDate: "2026-10-15",
		TimeZone:     "Asia/Tokyo",
		Holidays:     bad,
	})
	if code != 2 {
		t.Fatalf("code=%d; a malformed holiday set was accepted: %v", code, envelope)
	}
}

// TestRunPlanBusinessDateFlagsAreAdvertised keeps the discovery catalogue and
// the accepted flag set in agreement for the new inputs.
func TestRunPlanBusinessDateFlagsAreAdvertised(t *testing.T) {
	record := catalogRecord(t, "run-plan")
	for _, flag := range []string{"business-date", "time-zone", "holidays"} {
		found := false
		for _, name := range record.OptionalFlags {
			if name == flag {
				found = true
			}
		}
		if !found {
			t.Fatalf("run-plan advertises optionalFlags %v without %q", record.OptionalFlags, flag)
		}
	}
}

// TestRunPlanDerivedKeyReachesTheEnvelope checks the payload shape a scheduler
// reads: the key values and the run key are both present and agree.
func TestRunPlanDerivedKeyReachesTheEnvelope(t *testing.T) {
	root := runPlanCalendarWorkspace(t)
	code, envelope := runRunPlan(t, runPlanInputs{
		Workspace:    root,
		Plan:         "monthly_close",
		BusinessDate: "2026-04-01",
		TimeZone:     "Asia/Tokyo",
	})
	if code != 0 {
		t.Fatalf("code=%d envelope=%v", code, envelope)
	}
	preflight := preflightOf(t, envelope)
	// April 1 is the first month of the fiscal year labelled 2027.
	if preflight["runKey"] != "sales.monthly_close\x1f2027-01" {
		t.Fatalf("runKey=%v; the first month of the fiscal year must be sequence 1", preflight["runKey"])
	}
	encoded, err := json.Marshal(preflight["key"])
	if err != nil || !strings.Contains(string(encoded), "sales.order.orderedon") {
		t.Fatalf("key=%v; the preflight must report which attribute the values belong to", preflight["key"])
	}
}
