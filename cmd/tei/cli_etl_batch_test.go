package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	etlbatchslice "tei/tools/reference-etl-batch-slice"
)

// The two-entry correspondence (design ・ゑｽｧ12.3, #4410 W5).
//
// One fixed input, two entrances: the direct-Go function run in this test
// process, and the candidate CLI entry run as a function. Five columns are
// compared separately, and this file is the one place that pins them:
//
//	Input          the digest of the fixed input bytes
//	Expected       examples/etl-first-slice/expected/order-summary.tsv, read from
//	               the file and never produced by either entry
//	Actual output  the digest of the published order-summary.tsv
//	Artifacts      each manifest member's digest, compared by member
//	Execution      each entry's build identity, reported but not equated
//
// The expected file's digest was computed by hand from the design's rates; the
// test below does not recompute the summary from the code, so an implementation
// that changes its answer fails here instead of moving the expectation.

const (
	etlWorkspace = "../../examples/etl-first-slice/workspace"
	etlInput     = "../../examples/etl-first-slice/input/orders.tsv"
	etlExpected  = "../../examples/etl-first-slice/expected/order-summary.tsv"
	etlRates     = "../../examples/etl-first-slice/input/rates.tsv"
)

// expectedSummaryDigest is the SHA-256 of the hand-computed summary:
//
//	customer	quantity	amount_jpy
//	ACME	5	6600.000
//	BETA	1	1500.000
//	DELTA	2	90000.000
//	GAMMA	4	1600000.000
//
// It is a constant so a change to the file's bytes fails this test rather than
// silently redefining the expectation.
const expectedSummaryDigest = "sha256:725e637ac52d494ebdd397db83e8e2116a89568ce93773bce46eec3b0a20146e"

func readFixed(t *testing.T, path string) []byte {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return content
}

// directEntry runs the slice in this process, the way the reference command does.
func directEntry(t *testing.T, outDir string) etlbatchslice.Response {
	t.Helper()
	response, err := etlbatchslice.RunFromWorkspace(etlbatchslice.Request{
		Workspace:   etlWorkspace,
		Input:       readFixed(t, etlInput),
		InputPath:   etlInput,
		Rates:       readFixed(t, etlRates),
		RateOptions: etlbatchslice.DefaultRateOptions(),
		OutDir:      outDir,
	}, ReadBuildIdentity())
	if err != nil {
		t.Fatalf("direct entry: %v", err)
	}
	return response
}

// cliEntry runs the candidate CLI entry as a function and decodes its report.
func cliEntry(t *testing.T, outDir string) (int, batchReport) {
	t.Helper()
	var out bytes.Buffer
	code, err := runCandidateBatchCommand([]string{
		"-workspace", etlWorkspace,
		"-input", etlInput,
		"-out", outDir,
		"-expected", etlExpected,
		"-rates", etlRates,
		"-rate-fiscal-year", "2026",
		"-rate-month", "4",
		"-rate-base-currency", "JPY",
	}, &out)
	if err != nil {
		t.Fatalf("cli entry: %v", err)
	}
	var report batchReport
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatalf("cli entry report is not one JSON document: %v\n%s", err, out.String())
	}
	return code, report
}

// TestTheTwoEntriesAgreeOnTheInputExpectedAndOutputDigest fills the three data
// columns of the correspondence table.
func TestTheTwoEntriesAgreeOnTheInputExpectedAndOutputDigest(t *testing.T) {
	directDir := t.TempDir()
	direct := directEntry(t, directDir)
	code, cli := cliEntry(t, t.TempDir())

	if code != 0 || !cli.OK {
		t.Fatalf("cli entry exit=%d ok=%t verdict=%s reason=%q", code, cli.OK, cli.Verdict, cli.Reason)
	}
	if !direct.Complete() || direct.Record.Verdict != etlbatchslice.VComplete {
		t.Fatalf("direct entry verdict=%s reason=%q", direct.Record.Verdict, direct.Record.Reason)
	}

	// Input column: both entries read the same bytes.
	wantInputDigest := etlbatchslice.DigestOf(readFixed(t, etlInput))
	for name, got := range map[string]string{
		"direct": direct.Record.InputDigest,
		"cli":    cli.InputDigest,
	} {
		if got != wantInputDigest {
			t.Errorf("%s input digest %s != %s", name, got, wantInputDigest)
		}
	}

	// Expected column: the expectation comes from the file, and its digest is
	// the constant above, not a value either entry produced.
	wantExpectedDigest := etlbatchslice.DigestOf(readFixed(t, etlExpected))
	if wantExpectedDigest != expectedSummaryDigest {
		t.Fatalf("the expected file's digest is %s, but the hand-computed constant is %s: "+
			"the expectation was changed", wantExpectedDigest, expectedSummaryDigest)
	}

	// Actual-output column: both entries reproduce the independent expectation.
	directDigest := etlbatchslice.DigestOf(readFixed(t, filepath.Join(directDir, "order-summary.tsv")))
	for name, got := range map[string]string{
		"direct": directDigest,
		"cli":    cli.OutputDigest,
	} {
		if got != wantExpectedDigest {
			t.Errorf("%s output digest %s != expected %s", name, got, wantExpectedDigest)
		}
	}
	if !cli.MatchesExpected {
		t.Error("the cli entry did not report its output as matching the expected file")
	}
	if direct.Record.Summary == nil || direct.Record.Summary.Digest != wantExpectedDigest {
		t.Errorf("direct record summary digest does not match the expectation: %+v", direct.Record.Summary)
	}
}

// TestTheTwoEntriesAgreeOnTheDataOutputMemberButNotOnTheRunRecord pins the
// artifact column: the data member is byte-identical, while the run record
// carries the attempt and the entry's own build identity, so its digest is not
// required to match and is not compared as if it were.
func TestTheTwoEntriesAgreeOnTheDataOutputMemberButNotOnTheRunRecord(t *testing.T) {
	direct := directEntry(t, t.TempDir())
	_, cli := cliEntry(t, t.TempDir())

	directMembers := map[string]string{}
	for _, member := range direct.Manifest.Members {
		directMembers[member.Name] = member.Digest
	}
	cliMembers := map[string]string{}
	for _, member := range cli.Members {
		cliMembers[member.Name] = member.Digest
	}
	if directMembers["order-summary.tsv"] != cliMembers["order-summary.tsv"] {
		t.Fatalf("data output member differs: direct=%s cli=%s",
			directMembers["order-summary.tsv"], cliMembers["order-summary.tsv"])
	}
	if directMembers["order-summary.tsv"] != expectedSummaryDigest {
		t.Fatalf("data output member %s != hand-computed %s",
			directMembers["order-summary.tsv"], expectedSummaryDigest)
	}
	// The run record is listed in both manifests but is not expected to be
	// equal: it names the attempt, the identity and the timestamp-free record of
	// that entry. A test that required equality here would be requiring the
	// entries to lie about which binary ran.
	if directMembers["run.json"] == "" || cliMembers["run.json"] == "" {
		t.Fatal("a manifest does not list run.json")
	}
	if direct.Manifest.InputRevision != cli.InputRevision {
		t.Fatalf("manifest input revisions differ: direct=%s cli=%s",
			direct.Manifest.InputRevision, cli.InputRevision)
	}
}

// TestTheCandidateEntryIsNotAdopted pins the stop condition of design ・ゑｽｧ14 W5:
// the name is implemented as a function but is not fixed into acceptedCommands,
// so `tei batch` is still rejected as an unknown command until the Owner decides.
func TestTheCandidateEntryIsNotAdopted(t *testing.T) {
	for _, accepted := range acceptedCommands {
		if accepted == candidateBatchCommand {
			t.Fatalf("%q is in acceptedCommands before the Owner adopted the name (O-02): "+
				"design ・ゑｽｧ14 W5 stops at this point", candidateBatchCommand)
		}
	}
	// The entry itself answers, and says the name is not adopted, so a reader
	// of the report does not have to infer it from the command name.
	code, report := cliEntry(t, t.TempDir())
	if code != 0 {
		t.Fatalf("candidate entry exit=%d, want 0 for the fixed input", code)
	}
	if report.SubcommandAdopted {
		t.Fatal("the candidate entry reports the subcommand name as adopted")
	}
}

// TestTheCandidateEntryRejectsIncompleteArguments pins the argument contract of
// the candidate entry: the same INVALID_ARGUMENT envelope the advertised
// read-only commands use, and exit 2.
func TestTheCandidateEntryRejectsIncompleteArguments(t *testing.T) {
	for _, args := range [][]string{
		{},
		{"-workspace", etlWorkspace},
		{"-workspace", etlWorkspace, "-input", etlInput},
		{"-workspace", etlWorkspace, "-input", etlInput, "-out", t.TempDir(), "positional"},
	} {
		var out bytes.Buffer
		code, err := runCandidateBatchCommand(args, &out)
		if err != nil {
			t.Fatalf("argv=%v: %v", args, err)
		}
		if code != 2 {
			t.Fatalf("argv=%v exit=%d, want 2", args, code)
		}
		var report batchReport
		if err := json.Unmarshal(out.Bytes(), &report); err != nil {
			t.Fatalf("argv=%v report is not one JSON document: %v", args, err)
		}
		if report.Error == nil || report.Error.Code != "INVALID_ARGUMENT" {
			t.Fatalf("argv=%v did not report INVALID_ARGUMENT: %+v", args, report.Error)
		}
	}
}

// TestTheCandidateAndDirectEntriesUseTheSameFunction keeps the design ・ゑｽｧ12.2 rule
// "do not implement the transformation twice" checkable: both entrances call
// etlbatchslice, and neither keeps its own arithmetic.
func TestTheCandidateAndDirectEntriesUseTheSameFunction(t *testing.T) {
	// The two entries produce the same input revision, which is derived from the
	// input bytes, the meaning, the rate version and the rules version. Two
	// separate implementations would drift in at least one of them.
	direct := directEntry(t, t.TempDir())
	_, cli := cliEntry(t, t.TempDir())
	for name, pair := range map[string][2]string{
		"inputRevision":   {direct.Record.InputRevision, cli.InputRevision},
		"meaningRevision": {direct.Record.MeaningRevision, cli.MeaningRevision},
		"ratesVersion":    {direct.Record.RatesVersion, cli.RatesVersion},
		"rulesVersion":    {direct.Record.RulesVersion, cli.RulesVersion},
	} {
		if pair[0] != pair[1] {
			t.Errorf("%s differs between entries: %s vs %s", name, pair[0], pair[1])
		}
		if pair[0] == "" {
			t.Errorf("%s is empty", name)
		}
	}
	// The README's claim that there is no second arithmetic is checked by the
	// package's own tests; here it is enough that both entries report the same
	// revision and the same output digest.
	if !strings.HasPrefix(cli.OutputDigest, "sha256:") {
		t.Fatalf("cli output digest %q is not a sha256 digest", cli.OutputDigest)
	}
}

// TestTheBatchReportSchemaVersionIsNamed keeps the output contract visible to
// the repository's schema-version coverage check: a command that writes a
// schemaVersion must have a test that names it.
func TestTheBatchReportSchemaVersionIsNamed(t *testing.T) {
	if batchSchemaVersion != "tei.cli.batch/v0" {
		t.Fatalf("batchSchemaVersion=%q", batchSchemaVersion)
	}
	_, report := cliEntry(t, t.TempDir())
	if report.SchemaVersion != batchSchemaVersion {
		t.Fatalf("report schemaVersion=%q, want %q", report.SchemaVersion, batchSchemaVersion)
	}
}
