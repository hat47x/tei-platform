package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// The Shell can replay the CLI's explicit plan preflight. Notebook cli()
// cannot admit the same command, because the catalog declares an execution
// flag. That refusal is not a decision about this particular plan.
func TestNotebookCLIRunPlanKeepsEffectBoundary(t *testing.T) {
	root := runPlanWorkspace(t, "unattended", "checkpoint")
	dir := t.TempDir()
	journal := filepath.Join(dir, "run.jsonl")
	args := []string{"run-plan", "-workspace", root, "-run-plan", "monthly_close", "-input", "month=2026-10", "-run-log", journal}
	assertNoJournal := func() {
		t.Helper()
		if _, err := os.Stat(journal); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("expected no journal, stat returned %v", err)
		}
	}
	for _, viaShell := range []bool{false, true} {
		stdin := ""
		argv := args
		if viaShell {
			stdin = shellReplayLine(args[0], args[1:]) + "\n"
			argv = []string{"shell"}
		}
		out, stderr, code := notebookBoundaryRun(t, dir, stdin, argv...)
		var response struct {
			OK            bool
			SchemaVersion string
			Result        struct {
				Preflight struct {
					Action, Journal string
					Attempt         int
				}
			}
		}
		if err := json.Unmarshal([]byte(out), &response); err != nil || code != 0 || !response.OK || response.SchemaVersion != "tei.cli.run-plan/v0" || response.Result.Preflight.Action != "start" || response.Result.Preflight.Attempt != 1 || response.Result.Preflight.Journal != "missing" {
			t.Fatalf("viaShell=%t exit=%d decode=%v stdout=%q stderr=%q", viaShell, code, err, out, stderr)
		}
		assertNoJournal()
	}

	quoted := make([]string, len(args))
	for i, arg := range args {
		quoted[i] = strconv.Quote(filepath.ToSlash(arg))
	}
	out, stderr, code := notebookBoundaryRun(t, dir, "", "notebook", "-eval", "cli("+strings.Join(quoted, ", ")+")")
	if code != 2 || !strings.Contains(stderr, `cli("run-plan"): not a read-only enveloped command`) {
		t.Fatalf("Notebook exit=%d stdout=%q stderr=%q", code, out, stderr)
	}
	assertNoJournal()
}
