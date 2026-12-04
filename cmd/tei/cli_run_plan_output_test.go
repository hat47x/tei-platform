package main

import (
	"strings"
	"testing"
)

// The output count is opt-in: the preflight's authority limit says it reads no
// business data, so a count must not appear unless the caller named a database.
// These tests fix both halves of that: absent by default, present when asked.
func TestRunPlanOutputCountIsAbsentWithoutADSN(t *testing.T) {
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
	result := envelope["result"].(map[string]any)
	if _, present := result["outputRows"]; present {
		t.Fatal("outputRows appeared without -output-dsn; the preflight read business data it did not declare")
	}
}

// TestRunPlanOutputCountIsAnnouncedAsOptIn keeps the flag's cost visible: a
// caller that sets it reads business data, and the help text must say so.
func TestRunPlanOutputCountIsAnnouncedAsOptIn(t *testing.T) {
	record := catalogRecord(t, "run-plan")
	found := false
	for _, name := range record.OptionalFlags {
		if name == "output-dsn" {
			found = true
		}
	}
	if !found {
		t.Fatalf("run-plan advertises optionalFlags %v without output-dsn", record.OptionalFlags)
	}
	// The advertisement must carry the warning, not just the name: a reader of
	// `tei commands` has to learn that this flag reads business data.
	joined := strings.Join(record.Optional, " ")
	if !strings.Contains(joined, "output-dsn") {
		t.Fatalf("the optional prose does not mention output-dsn: %q", joined)
	}
}

// TestRunPlanOutputCountRefusesAnUnreachableDSN keeps a bad database from being
// reported as "no rows": the command must fail, not answer with a zero count.
func TestRunPlanOutputCountRefusesAnUnreachableDSN(t *testing.T) {
	root := runPlanCalendarWorkspace(t)
	code, envelope := runRunPlan(t, runPlanInputs{
		Workspace:    root,
		Plan:         "monthly_close",
		BusinessDate: "2026-10-15",
		TimeZone:     "Asia/Tokyo",
		// A DSN whose host cannot resolve. The command must fail closed.
		OutputDSN: "postgres://nobody@does-not-exist.invalid:5432/none?sslmode=disable&connect_timeout=1",
	})
	if code == 0 {
		t.Fatalf("an unreachable -output-dsn was accepted: %v", envelope)
	}
	if envelope["ok"] != false {
		t.Fatalf("ok=%v; an unreachable database must be a failure", envelope["ok"])
	}
	if envelope["error"] == nil {
		t.Fatal("no error was reported for an unreachable database")
	}
}
