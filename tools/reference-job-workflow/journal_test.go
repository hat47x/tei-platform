package jobflow

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestJournalBoundaryBeforeRunAndResume(t *testing.T) {
	for _, tc := range []struct {
		name   string
		resume bool
		torn   bool
	}{
		{"run/torn", false, true},
		{"resume/torn", true, true},
		{"run/missing-newline", false, false},
		{"resume/missing-newline", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			// Both commands only check for a local file. The first sees the
			// definition. The dependent is ready only when its run key has a file.
			body := fmt.Sprintf(`{
  "schemaVersion": "tei.reference.job-workflow/v0",
  "id": "journal-boundary",
  "revision": "1",
  "runKey": {"source": "fixed", "value": "previous"},
  "steps": [
    {"id": "first", "kind": "command", "program": %q, "args": ["-test.run=^TestJobflowCommandHelper$"],
     "env": {"JOBFLOW_HELPER": "1", "JOBFLOW_HELPER_MARKER": %q}},
    {"id": "dependent", "dependsOn": ["first"], "kind": "command", "program": %q, "args": ["-test.run=^TestJobflowCommandHelper$"],
     "env": {"JOBFLOW_HELPER": "1", "JOBFLOW_HELPER_MARKER": %q}}
  ]
}`, os.Args[0], filepath.Join(dir, "previous.json"), os.Args[0], filepath.Join(dir, "{{runKey}}.json"))
			opts := Options{SpecPath: writeSpec(t, dir, "previous.json", body),
				JournalPath: filepath.Join(dir, "journal.jsonl"), RunDirRoot: filepath.Join(dir, "runs")}
			previous, err := Run(context.Background(), opts)
			if err != nil || !previous.OK {
				t.Fatalf("previous run: %v / %s", err, previous.Error)
			}
			opts.RunKey = "next"
			attempt := 1
			if tc.resume {
				failed, err := Run(context.Background(), opts)
				if err != nil || len(failed.Steps) != 2 || failed.Steps[0].Status != StepSucceeded || failed.Steps[1].Status != StepUnknown {
					t.Fatalf("expected an unresolved dependent: %v / %+v", err, failed.Steps)
				}
				opts.Resume = true
				opts.Resolutions = map[string]string{"dependent": "not-applied"}
				attempt++
			}
			if err := os.WriteFile(filepath.Join(dir, "next.json"), nil, 0o600); err != nil {
				t.Fatal(err)
			}
			original, err := os.ReadFile(opts.JournalPath)
			if err != nil {
				t.Fatal(err)
			}
			before := bytes.TrimSuffix(original, []byte("\n"))
			if tc.torn {
				before = append(original, `{"schemaVersion":"`...)
			}
			if err := os.WriteFile(opts.JournalPath, before, 0o600); err != nil {
				t.Fatal(err)
			}
			report, runErr := Run(context.Background(), opts)
			after, err := os.ReadFile(opts.JournalPath)
			if err != nil {
				t.Fatal(err)
			}
			if tc.torn {
				if runErr == nil || report.Verdict != VerdictRefused || !strings.Contains(report.Error, "journal tail") || !bytes.Equal(before, after) {
					t.Errorf("torn history was not preserved and refused: %v / %s", runErr, report.Verdict)
				}
				steps := filepath.Join(opts.RunDirRoot, sanitizeRunKey(opts.RunKey), fmt.Sprintf("attempt-%d", attempt), "steps")
				if _, err := os.Stat(steps); !os.IsNotExist(err) {
					t.Errorf("commands started before the journal was writable: %v", err)
				}
			} else {
				if runErr != nil || !report.OK || report.Attempt != attempt || !bytes.HasPrefix(after, append(original, '{')) {
					t.Errorf("missing newline was not separated from the next record: %v / %s", runErr, report.Verdict)
				}
				if verified, err := Verify(VerifyOptions{SpecPath: opts.SpecPath, JournalPath: opts.JournalPath, RunKey: opts.RunKey}); err != nil || !verified.OK {
					t.Errorf("new attempt not verifiable: %v / %v", err, verified.Problems)
				}
			}
			if verified, err := Verify(VerifyOptions{SpecPath: opts.SpecPath, JournalPath: opts.JournalPath, RunKey: previous.RunKey}); err != nil || !verified.OK {
				t.Errorf("lost previously verifiable history: %v / %v", err, verified.Problems)
			}
		})
	}
}

func TestJournalAppendPreservesTailBoundaries(t *testing.T) {
	previous := RunRecord{SchemaVersion: JournalSchemaVersion, RunKey: "previous", Error: strings.Repeat("x", 10000)}
	prior, err := json.Marshal(previous)
	if err != nil {
		t.Fatal(err)
	}
	next := RunRecord{SchemaVersion: JournalSchemaVersion, RunKey: "next"}
	for _, tc := range []struct {
		name   string
		tail   string
		refuse bool
	}{
		{"long-single-line", string(prior), false},
		{"long-final-line", string(prior) + "\n" + string(prior), false},
		{"whitespace", string(prior) + "\n \t\r", false},
		{"crlf", string(prior) + "\r\n", false},
		{"cr-without-lf", string(prior) + "\r", false},
		{"torn", string(prior) + "\n" + `{"schemaVersion":`, true},
		{"wrong-schema", string(prior) + "\n" + `{"schemaVersion":"other","runKey":"wrong"}`, true},
		{"missing-key", string(prior) + "\n" + `{"schemaVersion":"tei.reference.job-workflow.journal/v0"}`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			j := OpenJournal(filepath.Join(t.TempDir(), "journal.jsonl"))
			before := []byte(tc.tail)
			if err := os.WriteFile(j.Path, before, 0600); err != nil {
				t.Fatal(err)
			}
			appendErr := j.Append(next)
			after, err := os.ReadFile(j.Path)
			if err != nil {
				t.Fatal(err)
			}
			if tc.refuse {
				if appendErr == nil || !bytes.Equal(before, after) {
					t.Fatalf("invalid tail was not refused unchanged: %v", appendErr)
				}
				return
			}
			if appendErr != nil {
				t.Fatal(appendErr)
			}
			prefix := before
			if !bytes.HasSuffix(prefix, []byte("\n")) {
				prefix = append(append([]byte(nil), prefix...), '\n')
			}
			if !bytes.HasPrefix(after, append(prefix, '{')) {
				t.Fatal("existing bytes or separator changed")
			}
			records, err := j.Records()
			wantCount := 2
			if tc.name == "long-final-line" {
				wantCount = 3
			}
			if err != nil || len(records) != wantCount || records[0].RunKey != "previous" || records[len(records)-1].RunKey != "next" {
				t.Fatalf("records=%d err=%v", len(records), err)
			}
		})
	}
}
