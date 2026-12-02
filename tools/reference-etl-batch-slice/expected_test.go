// Independent expectations for the first ETL/Batch slice (#4410, design §13).
//
// Every value in this file was computed by hand from
// examples/etl-first-slice/input/orders.tsv and the rates fixed in the design
// (§12.1: JPY 1, USD 150, EUR 160). It is NOT generated from the implementation:
// the test below compares the implementation's output with these constants, so a
// change in the implementation cannot quietly become the new expectation.
package etlbatchslice_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/artifact"
	"tei/internal/sourceindex"
	"tei/internal/workspace"
	etlbatchslice "tei/tools/reference-etl-batch-slice"
)

const (
	workspaceRoot = "../../examples/etl-first-slice/workspace"
	inputPath     = "../../examples/etl-first-slice/input/orders.tsv"
	expectedPath  = "../../examples/etl-first-slice/expected/order-summary.tsv"
)

// expectedSummary is the hand-computed summary of the fixed input.
//
//	accepted rows only (status == "accepted"):
//	  O-1001 ACME  2 ÁE1500 JPY = 3000      ↁEACME
//	  O-1002 ACME  3 ÁE1200 JPY = 3600      ↁEACME
//	  O-1003 BETA  1 ÁE10 USD ÁE150 = 1500  ↁEBETA
//	  O-1005 GAMMA 4 ÁE2500 EUR ÁE160 = 1600000 ↁEGAMMA
//	  O-1007 DELTA 2 ÁE300 USD ÁE150 = 90000    ↁEDELTA
//
// excluded: O-1004 (draft) and O-1006 (cancelled) are filtered, not rejected.
const expectedSummary = "customer\tquantity\tamount_jpy\n" +
	"ACME\t5\t6600.000\n" +
	"BETA\t1\t1500.000\n" +
	"DELTA\t2\t90000.000\n" +
	"GAMMA\t4\t1600000.000\n"

func loadWorld(t *testing.T) (string, string) {
	t.Helper()
	loaded, err := workspace.Load(workspaceRoot)
	if err != nil {
		t.Fatalf("load Workspace: %v", err)
	}
	data, err := etlbatchslice.DataOf(loaded.World, etlbatchslice.DefaultContract().DataID)
	if err != nil {
		t.Fatal(err)
	}
	revision, err := etlbatchslice.MeaningRevision(*data)
	if err != nil {
		t.Fatal(err)
	}
	return revision, loaded.Identity().Manifest.SHA256
}

func run(t *testing.T, opts etlbatchslice.ReadOptions, input []byte, outDir string) etlbatchslice.Response {
	t.Helper()
	loaded, err := workspace.Load(workspaceRoot)
	if err != nil {
		t.Fatalf("load Workspace: %v", err)
	}
	response, err := etlbatchslice.Run(loaded.World, loaded.Identity().Manifest.SHA256, etlbatchslice.Request{
		Workspace:   workspaceRoot,
		Input:       input,
		OutDir:      outDir,
		ReadOptions: opts,
	}, sampleIdentity())
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	return response
}

func fixedInput(t *testing.T) []byte {
	t.Helper()
	input, err := os.ReadFile(inputPath)
	if err != nil {
		t.Fatalf("read input: %v", err)
	}
	return input
}

// N-00: the whole slice reproduces the hand-computed summary byte for byte, and
// the file on disk equals the expected file.
func TestTheFixedInputReproducesTheIndependentSummary(t *testing.T) {
	dir := t.TempDir()
	response := run(t, etlbatchslice.ReadOptions{}, fixedInput(t), dir)
	if !response.Complete() {
		t.Fatalf("verdict=%s reason=%q, want complete", response.Record.Verdict, response.Record.Reason)
	}
	if string(response.Summary) != expectedSummary {
		t.Fatalf("summary:\n%q\nwant:\n%q", string(response.Summary), expectedSummary)
	}
	want, err := os.ReadFile(expectedPath)
	if err != nil {
		t.Fatalf("read expected file: %v", err)
	}
	if string(want) != expectedSummary {
		t.Fatalf("expected file and the hand-computed constant disagree:\nfile: %q\nconst: %q", string(want), expectedSummary)
	}
	got, err := os.ReadFile(filepath.Join(dir, "order-summary.tsv"))
	if err != nil {
		t.Fatalf("read published summary: %v", err)
	}
	if string(got) != expectedSummary {
		t.Fatalf("published summary differs from expected:\n%q", string(got))
	}
	if response.Record.Counts.Accepted != 5 || response.Record.Counts.Filtered != 2 ||
		response.Record.Counts.Rejected != 0 || response.Record.Counts.Undecided != 0 {
		t.Fatalf("counts=%+v, want 5 accepted / 2 filtered / 0 rejected / 0 undecided", response.Record.Counts)
	}
}

// N-00: the same input and revision reproduce the same digest; a changed input
// changes it.
func TestSameInputSameDigestAndChangedInputChangesIt(t *testing.T) {
	first := run(t, etlbatchslice.ReadOptions{}, fixedInput(t), t.TempDir())
	second := run(t, etlbatchslice.ReadOptions{}, fixedInput(t), t.TempDir())
	if first.Record.Summary.Digest != second.Record.Summary.Digest {
		t.Fatalf("two runs of the same input produced %s and %s",
			first.Record.Summary.Digest, second.Record.Summary.Digest)
	}
	if first.Record.InputRevision != second.Record.InputRevision {
		t.Fatalf("input revision differs between two identical runs: %s vs %s",
			first.Record.InputRevision, second.Record.InputRevision)
	}
	changed := strings.Replace(string(fixedInput(t)), "O-1003\tBETA\taccepted\t1", "O-1003\tBETA\taccepted\t2", 1)
	third := run(t, etlbatchslice.ReadOptions{}, []byte(changed), t.TempDir())
	if third.Record.Summary.Digest == first.Record.Summary.Digest {
		t.Fatal("a changed input produced the same output digest")
	}
	if third.Record.InputRevision == first.Record.InputRevision {
		t.Fatal("a changed input produced the same input revision")
	}
}

// N-01: an unknown currency is refused instead of being converted at zero, and a
// non-decimal price is refused instead of being read as 0.
func TestAnUnconvertibleValueIsRefusedNotZero(t *testing.T) {
	input := "order_id\tcustomer\tstatus\tquantity\tunit_price\tcurrency\n" +
		"O-2001\tACME\taccepted\t1\t100.000\tGBP\n"
	response := run(t, etlbatchslice.ReadOptions{}, []byte(input), t.TempDir())
	if response.Complete() {
		t.Fatal("an undeclared currency produced a complete run")
	}
	if !strings.Contains(response.Record.Reason, "unsupported") ||
		!strings.Contains(response.Record.Reason, "GBP") {
		t.Fatalf("reason=%q does not name the undeclared currency", response.Record.Reason)
	}

	input = "order_id\tcustomer\tstatus\tquantity\tunit_price\tcurrency\n" +
		"O-2002\tACME\taccepted\tabc\t100.000\tJPY\n"
	response = run(t, etlbatchslice.ReadOptions{}, []byte(input), t.TempDir())
	if response.Complete() {
		t.Fatal("a non-integer quantity produced a complete run")
	}
	if response.Record.Counts.Rejected != 1 {
		t.Fatalf("rejected=%d, want 1 (the row with quantity=abc)", response.Record.Counts.Rejected)
	}
	if response.Record.Summary != nil {
		t.Fatal("a rejected row still produced a published summary")
	}
}

// N-02: a duplicated business key is detected and is not silently last-wins.
func TestADuplicatedBusinessKeyIsDetected(t *testing.T) {
	input := "order_id\tcustomer\tstatus\tquantity\tunit_price\tcurrency\n" +
		"O-3001\tACME\taccepted\t1\t100.000\tJPY\n" +
		"O-3001\tACME\taccepted\t9\t100.000\tJPY\n"
	response := run(t, etlbatchslice.ReadOptions{}, []byte(input), t.TempDir())
	if response.Complete() {
		t.Fatal("a duplicated key produced a complete run")
	}
	if response.Record.Counts.DuplicateKeys != 1 {
		t.Fatalf("duplicateKeys=%d, want 1", response.Record.Counts.DuplicateKeys)
	}
	if response.Record.Summary != nil {
		t.Fatal("a duplicated key still produced a published summary")
	}
}

// N-04 (input cut): an input cut in the middle is partial, and no summary is
// published for it.
func TestACutInputIsPartialAndPublishesNoSummary(t *testing.T) {
	dir := t.TempDir()
	response := run(t, etlbatchslice.ReadOptions{TruncateAtRow: 3}, fixedInput(t), dir)
	if response.Record.Verdict != etlbatchslice.VPartial {
		t.Fatalf("verdict=%s, want partial", response.Record.Verdict)
	}
	if _, err := os.Stat(filepath.Join(dir, "order-summary.tsv")); err == nil {
		t.Fatal("a cut input published a summary file")
	}
}

// N-08: an equal row count is not an equal content. The comparison is over the
// bytes, and a key set that differs fails even when the number of groups matches.
func TestEqualCountsAreNotEqualContent(t *testing.T) {
	input := "order_id\tcustomer\tstatus\tquantity\tunit_price\tcurrency\n" +
		"O-4001\tACME\taccepted\t1\t100.000\tJPY\n" +
		"O-4002\tBETA\taccepted\t1\t100.000\tJPY\n"
	response := run(t, etlbatchslice.ReadOptions{}, []byte(input), t.TempDir())
	if response.Record.Counts.Groups != 2 {
		t.Fatalf("groups=%d, want 2", response.Record.Counts.Groups)
	}
	if strings.Contains(string(response.Summary), "GAMMA") {
		t.Fatal("the summary contains a customer the input did not have")
	}
	wantDigest := sourceindex.Fingerprint(response.Summary)
	if response.Record.Summary.Digest != wantDigest {
		t.Fatalf("record digest %s != actual summary digest %s", response.Record.Summary.Digest, wantDigest)
	}
}

// N-11: an empty input is a complete read with zero rows; an unreadable input is
// unavailable; a valid header with no rows is not the same as a failed read.
func TestEmptyAndUnavailableAreDifferentResults(t *testing.T) {
	empty := run(t, etlbatchslice.ReadOptions{}, []byte(""), t.TempDir())
	if empty.Record.Verdict != etlbatchslice.VComplete || empty.Record.Counts.InputRows != 0 {
		t.Fatalf("empty input: verdict=%s rows=%d, want complete/0", empty.Record.Verdict, empty.Record.Counts.InputRows)
	}
	headerOnly := run(t, etlbatchslice.ReadOptions{},
		[]byte("order_id\tcustomer\tstatus\tquantity\tunit_price\tcurrency\n"), t.TempDir())
	if headerOnly.Record.Verdict != etlbatchslice.VComplete || headerOnly.Record.Counts.InputRows != 0 {
		t.Fatalf("header-only input: verdict=%s rows=%d, want complete/0",
			headerOnly.Record.Verdict, headerOnly.Record.Counts.InputRows)
	}
	cut := run(t, etlbatchslice.ReadOptions{FailAtRow: 1}, fixedInput(t), t.TempDir())
	if cut.Record.Verdict != etlbatchslice.VUnavailable {
		t.Fatalf("unreadable input: verdict=%s, want unavailable", cut.Record.Verdict)
	}
}

// The meaning revision is part of the input revision: changing the declaration
// changes the revision even when the input bytes stay the same.
func TestTheMeaningRevisionIsPartOfTheInputRevision(t *testing.T) {
	meaningA, manifestDigest := loadWorld(t)
	inputDigest := sourceindex.Fingerprint(fixedInput(t))
	revisionA := etlbatchslice.InputRevision(inputDigest, meaningA,
		etlbatchslice.RatesVersion, etlbatchslice.RulesVersion)
	response := run(t, etlbatchslice.ReadOptions{}, fixedInput(t), t.TempDir())
	if response.Record.InputRevision != revisionA {
		t.Fatalf("record revision %s != recomputed %s", response.Record.InputRevision, revisionA)
	}
	if response.Record.MeaningRevision != meaningA {
		t.Fatalf("record meaning revision %s != %s", response.Record.MeaningRevision, meaningA)
	}
	if manifestDigest == "" {
		t.Fatal("the Workspace manifest digest is empty")
	}
}

// The manifest verifies and lists the summary and the run record; it does not
// claim a Consumer read them.
func TestTheManifestListsBothMembersAndVerifies(t *testing.T) {
	dir := t.TempDir()
	response := run(t, etlbatchslice.ReadOptions{}, fixedInput(t), dir)
	if err := response.Manifest.Verify(); err != nil {
		t.Fatalf("manifest does not verify: %v", err)
	}
	if !response.Manifest.Complete {
		t.Fatal("a complete run's manifest is not complete")
	}
	names := []string{}
	for _, member := range response.Manifest.Members {
		names = append(names, member.Name)
	}
	if strings.Join(names, ",") != "order-summary.tsv,run.json" {
		t.Fatalf("members=%v, want order-summary.tsv and run.json", names)
	}
	if response.Manifest.InputRevision != response.Record.InputRevision {
		t.Fatalf("manifest revision %s != record revision %s",
			response.Manifest.InputRevision, response.Record.InputRevision)
	}
}

// Publishing the same bytes twice is not a new output; a different byte under
// the same name is refused.
func TestPublishingRefusesToOverwriteDifferentBytes(t *testing.T) {
	dir := t.TempDir()
	first := run(t, etlbatchslice.ReadOptions{}, fixedInput(t), dir)
	second := run(t, etlbatchslice.ReadOptions{}, fixedInput(t), dir)
	if first.Record.Summary.Digest != second.Record.Summary.Digest {
		t.Fatal("republishing the same input changed the summary digest")
	}
	if err := os.WriteFile(filepath.Join(dir, "order-summary.tsv"), []byte("tampered\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	loaded, err := workspace.Load(workspaceRoot)
	if err != nil {
		t.Fatal(err)
	}
	_, err = etlbatchslice.Run(loaded.World, loaded.Identity().Manifest.SHA256, etlbatchslice.Request{
		Workspace: workspaceRoot,
		Input:     fixedInput(t),
		OutDir:    dir,
	}, sampleIdentity())
	if err == nil || !strings.Contains(err.Error(), "refusing to overwrite") {
		t.Fatalf("overwriting different bytes was not refused: %v", err)
	}
}

// sampleIdentity stands in for a CLI build identity so a test does not depend on
// the toolchain that built it. It is explicitly not evidence about any binary.
func sampleIdentity() artifact.CLIBuildIdentity {
	return artifact.CLIBuildIdentity{
		SchemaVersion: "tei.cli.version/v0",
		GoVersion:     "test",
		GOOS:          "test",
		GOARCH:        "test",
		Source:        "unavailable",
	}
}
