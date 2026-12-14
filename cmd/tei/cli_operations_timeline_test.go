package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// writeOperationsJournal writes one journal and returns its path. The content is
// written by the test, so the expectations below are decided by hand rather than
// read back from what the command produced.
func writeOperationsJournal(t *testing.T, dir, name, content string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// runOperationsTimeline runs the command in-process and returns the envelope and
// exit code, so a request failure is observable without a process boundary.
func runOperationsTimeline(t *testing.T, argv ...string) (cliResultEnvelope, int) {
	t.Helper()
	var out bytes.Buffer
	code, err := runOperationsTimelineCommand(argv, &out)
	if err != nil {
		t.Fatalf("argv=%v: %v", argv, err)
	}
	var envelope cliResultEnvelope
	if out.Len() == 0 {
		t.Fatalf("argv=%v: no envelope on stdout", argv)
	}
	if unmarshalErr := json.Unmarshal(out.Bytes(), &envelope); unmarshalErr != nil {
		t.Fatalf("argv=%v: not JSON: %v (%s)", argv, unmarshalErr, out.String())
	}
	return envelope, code
}

// The command's own schemaVersion is asserted here, and the discovery catalogue
// must advertise the same value. The pair is checked from the response and the
// catalogue, not from two copied literals.
func TestOperationsTimelineSchemaVersionIsAsserted(t *testing.T) {
	dir := t.TempDir()
	path := writeOperationsJournal(t, dir, "access.jsonl", "")
	envelope, code := runOperationsTimeline(t, "-access-journal", path)
	if code != 0 || !envelope.OK {
		t.Fatalf("code=%d envelope=%+v", code, envelope)
	}
	assertSchemaVersionLiteralFor(t, "operations-timeline", envelope.SchemaVersion, "tei.cli.operations-timeline/v0")
	assertAdvertisedVersion(t, "operations-timeline", envelope.SchemaVersion)
}

// assertSchemaVersionLiteralFor is assertSchemaVersionLiteral with the command
// named, so a failure says which command answered with the wrong version.
func assertSchemaVersionLiteralFor(t *testing.T, command, got, want string) {
	t.Helper()
	if got != want {
		t.Fatalf("%s schemaVersion=%q, want %q", command, got, want)
	}
}

// Naming no journal is an argument failure: answering "no records" for journals
// nobody asked for would be a claim about journals that were never read.
func TestOperationsTimelineRefusesToReadNoJournal(t *testing.T) {
	envelope, code := runOperationsTimeline(t)
	if code != 2 || envelope.Error == nil || envelope.Error.Code != "INVALID_ARGUMENT" {
		t.Fatalf("code=%d envelope=%+v, want an INVALID_ARGUMENT envelope", code, envelope)
	}
	if !strings.Contains(envelope.Error.Message, "at least one of") {
		t.Fatalf("message=%q does not say a journal must be named", envelope.Error.Message)
	}
}

// An identifier without its vocabulary cannot be matched: the same text names a
// run key in one journal and a capability in another.
func TestOperationsTimelineRefusesAnIdentifierWithoutItsVocabulary(t *testing.T) {
	dir := t.TempDir()
	path := writeOperationsJournal(t, dir, "access.jsonl", `{"capability":"c","allowed":true}`+"\n")
	for _, argv := range [][]string{
		{"-access-journal", path, "-find", "c"},
		{"-access-journal", path, "-find-kind", "capability"},
	} {
		envelope, code := runOperationsTimeline(t, argv...)
		if code != 2 || envelope.Error == nil || envelope.Error.Code != "INVALID_ARGUMENT" {
			t.Fatalf("argv=%v code=%d envelope=%+v, want INVALID_ARGUMENT", argv, code, envelope)
		}
	}
}

// An unknown vocabulary is refused by name, and the message lists the accepted
// set so a caller learns it from the failure.
func TestOperationsTimelineRefusesAnUnknownVocabulary(t *testing.T) {
	dir := t.TempDir()
	path := writeOperationsJournal(t, dir, "access.jsonl", "")
	envelope, code := runOperationsTimeline(t, "-access-journal", path, "-find-kind", "transaction", "-find", "x")
	if code != 2 || envelope.Error == nil || !strings.Contains(envelope.Error.Message, "capability") {
		t.Fatalf("code=%d envelope=%+v, want a refusal naming the accepted vocabularies", code, envelope)
	}
}

// A complete read exits 0 and a diagnosed state never changes the exit code: a
// refusal and an unknown effect are answers, not process failures.
func TestOperationsTimelineExitCodeDoesNotEncodeTheDiagnosedState(t *testing.T) {
	dir := t.TempDir()
	effect := writeOperationsJournal(t, dir, "effects.jsonl",
		`{"ruleId":"r1","stage":"after-commit","capability":"c1","succeeded":true,"observed":false}`+"\n")
	access := writeOperationsJournal(t, dir, "access.jsonl",
		`{"capability":"c1","allowed":false}`+"\n")

	unknown, code := runOperationsTimeline(t, "-effect-journal", effect, "-find-kind", "rule", "-find", "r1")
	if code != 0 || !unknown.OK {
		t.Fatalf("unknown-effect code=%d, want 0: %+v", code, unknown)
	}
	refused, code := runOperationsTimeline(t, "-access-journal", access, "-find-kind", "capability", "-find", "c1")
	if code != 0 || !refused.OK {
		t.Fatalf("refusal code=%d, want 0: %+v", code, refused)
	}
}

// A partial read exits 1: the answer is incomplete, and the report names the
// journal that stopped early so a script does not read a truncated timeline as
// the whole one.
func TestOperationsTimelinePartialReadExitsOneAndNamesTheGap(t *testing.T) {
	dir := t.TempDir()
	damaged := writeOperationsJournal(t, dir, "effects.jsonl",
		`{"ruleId":"r1","stage":"after-commit","capability":"c1","succeeded":true}`+"\n"+
			"{not json\n")
	envelope, code := runOperationsTimeline(t, "-effect-journal", damaged)
	if code != 1 {
		t.Fatalf("code=%d, want 1 for a partial read: %+v", code, envelope)
	}
	if !envelope.OK {
		t.Fatalf("a partial read is still an answer, not an error envelope: %+v", envelope)
	}
	raw, err := json.Marshal(envelope.Result)
	if err != nil {
		t.Fatal(err)
	}
	var report operationsTimelineReport
	if err := json.Unmarshal(raw, &report); err != nil {
		t.Fatalf("decode report: %v", err)
	}
	if len(report.Timeline.Gaps) != 1 || !strings.Contains(report.Timeline.Gaps[0], "not in this timeline") {
		t.Fatalf("gaps=%v, want one gap naming the unread tail", report.Timeline.Gaps)
	}
}

// A named journal that does not exist is reported as missing and is a gap, not
// an empty journal.
func TestOperationsTimelineANamedButAbsentJournalIsAGap(t *testing.T) {
	dir := t.TempDir()
	absent := filepath.Join(dir, "absent.jsonl")
	envelope, code := runOperationsTimeline(t, "-run-log", absent)
	if code != 1 {
		t.Fatalf("code=%d, want 1: %+v", code, envelope)
	}
	raw, err := json.Marshal(envelope.Result)
	if err != nil {
		t.Fatal(err)
	}
	var report operationsTimelineReport
	if err := json.Unmarshal(raw, &report); err != nil {
		t.Fatal(err)
	}
	journal, ok := report.Timeline.Journal("run-log")
	if !ok || journal.Status != "missing" {
		t.Fatalf("run-log journal=%+v found=%v, want missing", journal, ok)
	}
}

// The diagnosis rides with the timeline so a caller can check the conclusion
// against the facts it rests on.
func TestOperationsTimelineReturnsTheDiagnosisAndItsFindings(t *testing.T) {
	dir := t.TempDir()
	effect := writeOperationsJournal(t, dir, "effects.jsonl",
		`{"ruleId":"sales.tax_rate","stage":"after-commit","capability":"tei.number.round","succeeded":true,"observed":false}`+"\n")
	envelope, code := runOperationsTimeline(t, "-effect-journal", effect, "-find-kind", "rule", "-find", "sales.tax_rate")
	if code != 0 {
		t.Fatalf("code=%d: %+v", code, envelope)
	}
	raw, err := json.Marshal(envelope.Result)
	if err != nil {
		t.Fatal(err)
	}
	var report operationsTimelineReport
	if err := json.Unmarshal(raw, &report); err != nil {
		t.Fatal(err)
	}
	if report.Diagnosis == nil {
		t.Fatal("no diagnosis was returned for a named identifier")
	}
	if report.Diagnosis.State != "unknown" || report.Diagnosis.Next != "lookup-the-result" {
		t.Fatalf("diagnosis=%+v, want unknown/lookup-the-result", report.Diagnosis)
	}
	if len(report.Diagnosis.Findings) != 1 {
		t.Fatalf("findings=%+v, want the effect record", report.Diagnosis.Findings)
	}
	if len(report.Identifiers) == 0 {
		t.Fatal("the report lists no searchable identifiers")
	}
}

// The command is self-parsed, so it must reject a flag it does not read. A
// silently ignored flag would make a mistyped run look clean.
func TestOperationsTimelineRejectsAnUnrelatedFlag(t *testing.T) {
	dir := t.TempDir()
	path := writeOperationsJournal(t, dir, "access.jsonl", "")
	envelope, code := runOperationsTimeline(t, "-access-journal", path, "-workspace", "reference/workspace")
	if code != 2 || envelope.Error == nil || envelope.Error.Code != "INVALID_ARGUMENT" {
		t.Fatalf("code=%d envelope=%+v, want INVALID_ARGUMENT for an unrelated flag", code, envelope)
	}
}

// The operation log is one JSON array, not JSON Lines. The command reads it and
// diagnoses an application by the identifier the record carries.
func TestOperationsTimelineReadsTheOperationLog(t *testing.T) {
	dir := t.TempDir()
	path := writeOperationsJournal(t, dir, "operations.json", `[
  {
    "request": {
      "application": "order_entry",
      "pattern": "order_entry.submit_order",
      "capability": "sales.order.submit"
    },
    "appliedUnobserved": true
  }
]`)
	envelope, code := runOperationsTimeline(t,
		"-operation-log", path, "-find-kind", "application", "-find", "order_entry")
	if code != 0 || !envelope.OK {
		t.Fatalf("code=%d envelope=%+v", code, envelope)
	}
	raw, err := json.Marshal(envelope.Result)
	if err != nil {
		t.Fatal(err)
	}
	var report operationsTimelineReport
	if err := json.Unmarshal(raw, &report); err != nil {
		t.Fatalf("decode report: %v", err)
	}
	if report.Diagnosis == nil {
		t.Fatal("no diagnosis was returned for an operation-log identifier")
	}
	// The record says the executor could not enumerate what it applied, so the
	// state must be unknown rather than completed.
	if report.Diagnosis.State != "unknown" || report.Diagnosis.Next != "lookup-the-result" {
		t.Fatalf("diagnosis=%+v, want unknown/lookup-the-result", report.Diagnosis)
	}
	if len(report.Diagnosis.Findings) != 1 || report.Diagnosis.Findings[0].Source != "operation-log" {
		t.Fatalf("findings=%+v, want one operation-log finding", report.Diagnosis.Findings)
	}
}

// The new identifier vocabularies are advertised by name, so a caller learns them
// from the failure instead of the source.
func TestOperationsTimelineAdvertisesTheOperationLogVocabularies(t *testing.T) {
	dir := t.TempDir()
	path := writeOperationsJournal(t, dir, "access.jsonl", "")
	envelope, code := runOperationsTimeline(t, "-access-journal", path, "-find-kind", "not-a-kind", "-find", "x")
	if code != 2 || envelope.Error == nil {
		t.Fatalf("code=%d envelope=%+v, want a refusal", code, envelope)
	}
	for _, kind := range []string{"application", "pattern"} {
		if !strings.Contains(envelope.Error.Message, kind) {
			t.Fatalf("message=%q does not advertise %q", envelope.Error.Message, kind)
		}
	}
}

// The four journal paths must be the journals' own files. Pointing one at a
// directory is an input error rather than a silent empty answer.
func TestOperationsTimelineReportsAnUnreadableJournalAsAReadFailure(t *testing.T) {
	dir := t.TempDir()
	envelope, code := runOperationsTimeline(t, "-access-journal", dir)
	if code != 1 || envelope.Error == nil || envelope.Error.Code != "OPERATIONS_TIMELINE_READ_FAILED" {
		t.Fatalf("code=%d envelope=%+v, want a read-failure envelope", code, envelope)
	}
}

// The flags are one grammar: the help listing, the parser and the advertised
// record all come from operationsTimelineFlagSet.
func TestOperationsTimelineHelpListsItsOwnFlags(t *testing.T) {
	var args operationsTimelineArgs
	fs := operationsTimelineFlagSet(&args)
	want := map[string]bool{
		"run-log": true, "effect-journal": true, "access-journal": true,
		"issue-log": true, "operation-log": true, "find-kind": true, "find": true,
	}
	seen := map[string]bool{}
	fs.VisitAll(func(f *flag.Flag) {
		seen[f.Name] = true
		if !want[f.Name] {
			t.Fatalf("the grammar declares -%s, which is not in the advertised set", f.Name)
		}
	})
	for name := range want {
		if !seen[name] {
			t.Fatalf("the grammar does not declare -%s", name)
		}
	}
	var out bytes.Buffer
	printHelp(&out, fs, "operations-timeline")
	for name := range want {
		if !strings.Contains(out.String(), "-"+name) {
			t.Fatalf("the help listing does not name -%s:\n%s", name, out.String())
		}
	}
}

// The command is reachable from the process boundary: dispatch, exit code and
// one JSON envelope. This is the check an in-process call cannot make.
func TestOperationsTimelineRunsAtTheProcessBoundary(t *testing.T) {
	binary := sharedCLIBinary(t)
	dir := t.TempDir()
	path := writeOperationsJournal(t, dir, "runs.jsonl",
		`{"runKey":"k","planId":"sales.monthly_close","attempt":1,"fenceEpoch":1,"status":"completed"}`+"\n")

	command := exec.Command(binary, "operations-timeline", "-run-log", path, "-find-kind", "plan", "-find", "sales.monthly_close")
	var stdout, stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	err := command.Run()
	code := 0
	if err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			t.Fatalf("CLI execution: %v", err)
		}
		code = exit.ExitCode()
	}
	if code != 0 {
		t.Fatalf("exit=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	if stderr.Len() > 0 {
		t.Fatalf("the command wrote stderr in its envelope path: %q", stderr.String())
	}
	var envelope struct {
		SchemaVersion string          `json:"schemaVersion"`
		OK            bool            `json:"ok"`
		Result        json.RawMessage `json:"result"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("stdout is not one JSON envelope: %v (%q)", err, stdout.String())
	}
	if envelope.SchemaVersion != "tei.cli.operations-timeline/v0" || !envelope.OK {
		t.Fatalf("envelope=%+v", envelope)
	}
}

// A partial read must show where it ended, not only that it ended early, through
// the command's own output rather than an internal value. #8157 decided that a
// partial read shows the range it read; this fixes that end-to-end at the CLI
// boundary so a script can act on the range instead of parsing the gap sentence.
func TestOperationsTimelinePartialReadShowsThePositionItReadThrough(t *testing.T) {
	dir := t.TempDir()
	damaged := writeOperationsJournal(t, dir, "effects.jsonl",
		`{"ruleId":"r1","stage":"after-commit","capability":"c1","succeeded":true}`+"\n"+
			`{"ruleId":"r2","stage":"after-commit","capability":"c2","succeeded":true}`+"\n"+
			"{not json\n")
	envelope, code := runOperationsTimeline(t, "-effect-journal", damaged)
	if code != 1 {
		t.Fatalf("code=%d, want 1 for a partial read: %+v", code, envelope)
	}
	raw, err := json.Marshal(envelope.Result)
	if err != nil {
		t.Fatal(err)
	}
	var report operationsTimelineReport
	if err := json.Unmarshal(raw, &report); err != nil {
		t.Fatalf("decode report: %v", err)
	}
	var found *struct {
		ReadThrough int
		Records     int
		Detail      string
	}
	for _, journal := range report.Timeline.Journals {
		if string(journal.Source) != "effect-journal" {
			continue
		}
		found = &struct {
			ReadThrough int
			Records     int
			Detail      string
		}{journal.ReadThrough, journal.Records, journal.Detail}
	}
	if found == nil {
		t.Fatalf("the effect journal was not in the report: %+v", report.Timeline.Journals)
	}
	if found.ReadThrough != 2 || found.Records != 2 {
		t.Fatalf("readThrough=%d records=%d, want 2/2 (positions 1..2 were read)",
			found.ReadThrough, found.Records)
	}
	if found.Detail == "" {
		t.Fatal("the report claimed a position but did not say where the reader stopped")
	}
	if len(report.Timeline.Gaps) != 1 {
		t.Fatalf("gaps=%v, want one naming the unread tail", report.Timeline.Gaps)
	}
}
