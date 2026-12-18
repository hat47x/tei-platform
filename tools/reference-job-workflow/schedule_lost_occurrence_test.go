package jobflow

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestTickLosesAnUnresolvedOlderOccurrenceButHistoryKeepsIt pins the reference
// scheduler's selection rule: with catchUp=false, a tick selects only the latest
// missed daily occurrence. An unresolved older occurrence can therefore drop
// out of the selection after the cursor advances. The journal (and status/
// operate) still carries it, and the README must not promise that the next tick
// resumes it.
func TestTickLosesAnUnresolvedOlderOccurrenceButHistoryKeepsIt(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "helper-marker")
	specPath := schedulerSpec(t,
		`{"kind": "daily", "at": "02:30", "timeZone": "Asia/Tokyo"}`,
		`{"source": "business-date"}`,
		fmt.Sprintf(`{"id":"job","kind":"command","program":%q,"args":["-test.run=TestJobflowCommandHelper"],"env":{"JOBFLOW_HELPER":"1","JOBFLOW_HELPER_MARKER":%q}}`, os.Args[0], marker))
	journalPath := filepath.Join(t.TempDir(), "journal.jsonl")
	runDirRoot := filepath.Join(t.TempDir(), "runs")
	stateDir := filepath.Join(t.TempDir(), "state")
	options := Options{
		SpecPath: specPath, BaseDir: filepath.Dir(specPath),
		JournalPath: journalPath, RunDirRoot: runDirRoot,
	}

	jst := time.FixedZone("JST", 9*60*60)
	// The older occurrence runs (and fails) before 06:00 JST on 2026-12-14.
	if _, err := Run(context.Background(), Options{
		SpecPath: specPath, BaseDir: options.BaseDir,
		JournalPath: journalPath, RunDirRoot: runDirRoot,
		BusinessDate: "2026-12-14",
	}); err != nil {
		t.Fatalf("setup run: %v", err)
	}
	// The helper succeeds from here on, so a later occurrence can complete.
	if err := os.WriteFile(marker, []byte("ok"), 0o600); err != nil {
		t.Fatal(err)
	}

	// 2026-12-15 02:31 JST: catchUp defaults to false, so only the latest missed
	// occurrence (15) is selected. The unfinished 14 is not re-selected.
	tick15, err := Tick(context.Background(), TickOptions{
		SpecPath: specPath, BaseDir: options.BaseDir,
		JournalPath: journalPath, RunDirRoot: runDirRoot, StateDir: stateDir,
		Now: func() time.Time { return time.Date(2026, 12, 15, 2, 31, 0, 0, jst) },
	})
	if err != nil {
		t.Fatalf("tick 15: %v", err)
	}
	if len(tick15.Due) != 1 || tick15.Due[0].BusinessDate != "2026-12-15" {
		t.Fatalf("tick 15 due=%+v; want only the latest occurrence", tick15.Due)
	}
	if len(tick15.Runs) != 1 || tick15.Runs[0].BusinessDate != "2026-12-15" {
		t.Fatalf("tick 15 runs=%+v", tick15.Runs)
	}

	// 2026-12-16 02:31 JST: the cursor advanced to 15, so 16 is selected and the
	// unresolved 14 is still not re-selected.
	tick16, err := Tick(context.Background(), TickOptions{
		SpecPath: specPath, BaseDir: options.BaseDir,
		JournalPath: journalPath, RunDirRoot: runDirRoot, StateDir: stateDir,
		Now: func() time.Time { return time.Date(2026, 12, 16, 2, 31, 0, 0, jst) },
	})
	if err != nil {
		t.Fatalf("tick 16: %v", err)
	}
	if len(tick16.Due) != 1 || tick16.Due[0].BusinessDate != "2026-12-16" {
		t.Fatalf("tick 16 due=%+v; the older unresolved occurrence was re-selected", tick16.Due)
	}

	rows, err := OpenJournal(journalPath).Summaries()
	if err != nil {
		t.Fatal(err)
	}
	var seen14, seen15, seen16 bool
	for _, row := range rows {
		switch row.RunKey {
		case "2026-12-14":
			seen14 = true
			if row.Verdict != VerdictFailed {
				t.Fatalf("run 2026-12-14 verdict=%s; want failed", row.Verdict)
			}
			if got := strings.Join(row.PendingSteps, ","); got != "job" {
				t.Fatalf("run 2026-12-14 pending=%q; the unresolved step must remain addressable", got)
			}
		case "2026-12-15":
			seen15 = true
			if row.Verdict != VerdictComplete {
				t.Fatalf("run 2026-12-15 verdict=%s; want complete", row.Verdict)
			}
		case "2026-12-16":
			seen16 = true
		}
	}
	if !seen14 || !seen15 || !seen16 {
		t.Fatalf("history does not carry every run: 14=%t 15=%t 16=%t rows=%+v", seen14, seen15, seen16, rows)
	}
}
