package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

func TestUnknownCommandIsAnArgumentError(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run([]string{"nope"}, &stdout, &stderr); code != 2 {
		t.Fatalf("unknown command exit code %d, want 2", code)
	}
	if !strings.Contains(stderr.String(), "unknown command") {
		t.Fatalf("the error does not name the unknown command: %s", stderr.String())
	}
}

func TestDesignReadsTheExampleDefinition(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", "..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	specPath, err := filepath.Abs(filepath.Join("..", "..", "example", "orders-etl.job.json"))
	if err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	code := run([]string{"design", "-spec", specPath, "-base-dir", root, "-json"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("design exit code %d: %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), `"jobId": "orders-etl"`) {
		t.Fatalf("the design report does not name the job: %s", stdout.String())
	}
	if !strings.Contains(stdout.String(), `"order"`) {
		t.Fatalf("the design report does not carry the dependency order: %s", stdout.String())
	}
}

func TestRunWithoutAJournalIsAnArgumentError(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run([]string{"run", "-spec", "job.json"}, &stdout, &stderr); code != 2 {
		t.Fatalf("run without a journal exit code %d, want 2", code)
	}
	if !strings.Contains(stderr.String(), "-journal") {
		t.Fatalf("the error does not name the missing journal: %s", stderr.String())
	}
}

func TestExecuteIsAnAliasOfRun(t *testing.T) {
	// `execute` must reach the same entry as `run`; a user asking to execute a
	// job should not be told it is an unknown command.
	var stdout, stderr bytes.Buffer
	code := run([]string{"execute", "-spec", "job.json"}, &stdout, &stderr)
	if code != 2 {
		t.Fatalf("execute exit code %d, want the run argument error 2", code)
	}
	if !strings.Contains(stderr.String(), "-journal") {
		t.Fatalf("execute did not reach the run entry: %s", stderr.String())
	}
}

func TestEKIObserveIsAClientOfTheStoredAdmission(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"eki-observe"}, &stdout, &stderr)
	if code != 2 {
		t.Fatalf("eki-observe without -submission exit code %d, want 2", code)
	}
	if !strings.Contains(stderr.String(), "-submission") {
		t.Fatalf("eki-observe did not report the missing submission: %s", stderr.String())
	}
}

func TestStatusOnAnEmptyJournalIsEmptyNotAnError(t *testing.T) {
	journal := filepath.Join(t.TempDir(), "journal.jsonl")
	var stdout, stderr bytes.Buffer
	if code := run([]string{"status", "-journal", journal}, &stdout, &stderr); code != 0 {
		t.Fatalf("status exit code %d: %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "no runs recorded") {
		t.Fatalf("status did not report an empty history: %s", stdout.String())
	}
}
