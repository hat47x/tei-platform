// Independent expectations for the first ETL/Batch slice (#4410, design 繝ｻ繧托ｽｽ・ｧ13).
//
// Every value in this file was computed by hand from
// examples/etl-first-slice/input/orders.tsv and the rates fixed in the design
// (繝ｻ繧托ｽｽ・ｧ12.1: JPY 1, USD 150, EUR 160). It is NOT generated from the implementation:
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
	workspaceRoot  = "../../examples/etl-first-slice/workspace"
	inputPath      = "../../examples/etl-first-slice/input/orders.tsv"
	ratesInputPath = "../../examples/etl-first-slice/input/rates.tsv"
	expectedPath   = "../../examples/etl-first-slice/expected/order-summary.tsv"
)

// expectedSummary is the hand-computed summary of the fixed input.
//
//	accepted rows only (status == "accepted"):
//	  O-1001 ACME  2 繝ｻ繝ｻ繝ｻ1500 JPY = 3000      驕ｶ鄙ｫ繝ｻACME
//	  O-1002 ACME  3 繝ｻ繝ｻ繝ｻ1200 JPY = 3600      驕ｶ鄙ｫ繝ｻACME
//	  O-1003 BETA  1 繝ｻ繝ｻ繝ｻ10 USD 繝ｻ繝ｻ繝ｻ150 = 1500  驕ｶ鄙ｫ繝ｻBETA
//	  O-1005 GAMMA 4 繝ｻ繝ｻ繝ｻ2500 EUR 繝ｻ繝ｻ繝ｻ160 = 1600000 驕ｶ鄙ｫ繝ｻGAMMA
//	  O-1007 DELTA 2 繝ｻ繝ｻ繝ｻ300 USD 繝ｻ繝ｻ繝ｻ150 = 90000    驕ｶ鄙ｫ繝ｻDELTA
//
// excluded: O-1004 (draft) and O-1006 (cancelled) are filtered, not rejected.
const expectedSummary = "customer\tquantity\tamount_jpy\n" +
	"ACME\t5\t6600.000\n" +
	"BETA\t1\t1500.000\n" +
	"DELTA\t2\t90000.000\n" +
	"GAMMA\t4\t1600000.000\n"

func fixedInput(t *testing.T) []byte {
	t.Helper()
	input, err := os.ReadFile(inputPath)
	if err != nil {
		t.Fatalf("read input: %v", err)
	}
	return input
}

// run invokes the slice with the declared conversion table and the example's
// declared business period.
func run(t *testing.T, opts etlbatchslice.ReadOptions, input []byte, outDir string) etlbatchslice.Response {
	t.Helper()
	loaded, err := workspace.Load(workspaceRoot)
	if err != nil {
		t.Fatalf("load Workspace: %v", err)
	}
	response, err := etlbatchslice.Run(loaded.World, loaded.Identity().Manifest.SHA256, etlbatchslice.Request{
		Workspace:   workspaceRoot,
		Input:       input,
		Rates:       fixedRates(t),
		RateOptions: etlbatchslice.DefaultRateOptions(),
		OutDir:      outDir,
		ReadOptions: opts,
	}, sampleIdentity())
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	return response
}

// fixedRates reads the declared conversion table. The table's currency names and
// rates are the example's declared input, not a value this test invents.
func fixedRates(t *testing.T) []byte {
	t.Helper()
	rates, err := os.ReadFile(ratesInputPath)
	if err != nil {
		t.Fatalf("read rates: %v", err)
	}
	return rates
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

// The input revision covers the meaning, the rate table and the rules. Changing
// the rate table's bytes changes the revision even when the input stays the same,
// so a run cannot silently mix a new rate table with a recorded revision.
func TestTheInputRevisionCoversTheMeaningTheRatesAndTheRules(t *testing.T) {
	response := run(t, etlbatchslice.ReadOptions{}, fixedInput(t), t.TempDir())
	record := response.Record
	if record.InputRevision == "" || record.MeaningRevision == "" ||
		record.RatesVersion == "" || record.RulesVersion == "" {
		t.Fatalf("a revision is empty: %+v", record)
	}
	// The rate provenance is recorded, not inferred from the clock.
	if record.RateSourceRevision != sourceindex.Fingerprint(fixedRates(t)) {
		t.Fatalf("rate source revision %s does not name the rate bytes", record.RateSourceRevision)
	}
	if record.RatePeriod != "2026/4" {
		t.Fatalf("rate period=%q, want 2026/4", record.RatePeriod)
	}
	if record.RateBaseCurrency != "JPY" {
		t.Fatalf("rate base currency=%q, want JPY", record.RateBaseCurrency)
	}
	// A different rate table produces a different revision and a different
	// amount, so the two are distinguishable from the record alone.
	changed := strings.Replace(string(fixedRates(t)), "USD\t2026\t4\t150.000000", "USD\t2026\t4\t151.000000", 1)
	loaded, err := workspace.Load(workspaceRoot)
	if err != nil {
		t.Fatal(err)
	}
	withChangedRates, err := etlbatchslice.Run(loaded.World, loaded.Identity().Manifest.SHA256, etlbatchslice.Request{
		Workspace:   workspaceRoot,
		Input:       fixedInput(t),
		Rates:       []byte(changed),
		RateOptions: etlbatchslice.DefaultRateOptions(),
		OutDir:      t.TempDir(),
	}, sampleIdentity())
	if err != nil {
		t.Fatal(err)
	}
	if withChangedRates.Record.InputRevision == record.InputRevision {
		t.Fatal("a changed rate table produced the same input revision")
	}
	if withChangedRates.Record.Summary != nil && withChangedRates.Record.Summary.Digest == record.Summary.Digest {
		t.Fatal("a changed rate table produced the same summary digest")
	}
}

// A currency declared only for another business period is refused: it is not
// silently served by this period's row (design ﾂｧW1: no rate guessed from the
// clock or from a nearby period).
func TestACurrencyOutsideTheBusinessPeriodIsRefused(t *testing.T) {
	loaded, err := workspace.Load(workspaceRoot)
	if err != nil {
		t.Fatal(err)
	}
	response, err := etlbatchslice.Run(loaded.World, loaded.Identity().Manifest.SHA256, etlbatchslice.Request{
		Workspace:   workspaceRoot,
		Input:       fixedInput(t),
		Rates:       fixedRates(t),
		RateOptions: etlbatchslice.RateOptions{BaseCurrency: "JPY", FiscalYear: 2026, MonthSequence: 5},
		OutDir:      t.TempDir(),
	}, sampleIdentity())
	if err != nil {
		t.Fatal(err)
	}
	if response.Complete() {
		t.Fatal("a business period with no EUR/JPY rate produced a complete run")
	}
	if !strings.Contains(response.Record.Reason, "rate-period") {
		t.Fatalf("reason=%q does not name the missing rate period", response.Record.Reason)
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
		Workspace:   workspaceRoot,
		Input:       fixedInput(t),
		Rates:       fixedRates(t),
		RateOptions: etlbatchslice.DefaultRateOptions(),
		OutDir:      dir,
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
