package etlbatchslice_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	etlbatchslice "tei/tools/reference-etl-batch-slice"
)

// TestAnInputReadToItsEndCarriesTheClosedAssertion fixes the closure
// assertion's positive case: a run whose read consumed every byte records
// InputClosed=true with no reason, beside a complete verdict. The closure and
// the row verdict are separate assertions and both hold here.
func TestAnInputReadToItsEndCarriesTheClosedAssertion(t *testing.T) {
	dir := t.TempDir()
	response := run(t, etlbatchslice.ReadOptions{}, fixedInput(t), dir)
	if !response.Complete() {
		t.Fatalf("verdict=%s reason=%q, want complete", response.Record.Verdict, response.Record.Reason)
	}
	if !response.Record.InputClosed {
		t.Fatal("InputClosed=false, want true (every byte was consumed)")
	}
	if response.Record.InputClosureReason != "" {
		t.Fatalf("a closed input carries no reason, got %q", response.Record.InputClosureReason)
	}
	if !response.Reading.InputClosed {
		t.Fatal("the reading's own closure column says false while the record says true")
	}
}

// TestACutInputCarriesTheTwoColumnsSeparately fixes the distinction design
// §18.5 P0 asks for: a cut input reports InputClosed=false with its reason AND
// Completeness=partial — two independent answers, not one folded into the
// other. The reason names the row the read stopped at.
func TestACutInputCarriesTheTwoColumnsSeparately(t *testing.T) {
	dir := t.TempDir()
	response := run(t, etlbatchslice.ReadOptions{TruncateAtRow: 3}, fixedInput(t), dir)
	if response.Record.Verdict != etlbatchslice.VPartial {
		t.Fatalf("verdict=%s, want partial", response.Record.Verdict)
	}
	if response.Record.InputClosed {
		t.Fatal("InputClosed=true, want false: the read stopped before the end")
	}
	if response.Record.InputClosureReason != "read-cut-after-row:4" {
		t.Fatalf("closure reason=%q, want read-cut-after-row:4", response.Record.InputClosureReason)
	}
	if response.Reading.Completeness != etlbatchslice.VPartial {
		t.Fatalf("the reading's completeness=%s, want partial", response.Reading.Completeness)
	}
}

// TestAMalformedRowLeavesTheInputClosedButTheReadPartial fixes the case that
// motivates the separate assertion: a malformed row (field-count mismatch)
// makes the verdict partial, but every byte was still consumed, so the closure
// assertion holds. Folding closure into the row verdict would claim "the input
// could not be read to its end" — a different and false statement.
func TestAMalformedRowLeavesTheInputClosedButTheReadPartial(t *testing.T) {
	// The real header plus a row whose field count does not match it, then a
	// good row after it. The malformed row is rejected; nothing stops the read
	// before the end.
	lines := strings.Split(strings.TrimRight(string(fixedInput(t)), "\n"), "\n")
	malformed := append([]string{}, lines[0])
	malformed = append(malformed, lines[1])
	malformed = append(malformed, "O-BROKEN\tonly-two-fields")
	malformed = append(malformed, lines[2])
	input := []byte(strings.Join(malformed, "\n") + "\n")

	world := mustWorld(t)
	contract := etlbatchslice.DefaultContract(mustRates(t))
	data, err := etlbatchslice.DataOf(world.World, contract.DataID)
	if err != nil {
		t.Fatalf("find the Data: %v", err)
	}
	reading, err := etlbatchslice.Read(data, etlbatchslice.TypesOf(world.World.Semantics), input, etlbatchslice.ReadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !reading.InputClosed {
		t.Fatal("InputClosed=false, want true: every byte was consumed even though a row was malformed")
	}
	if reading.InputClosureReason != "" {
		t.Fatalf("a closed input carries no reason, got %q", reading.InputClosureReason)
	}
	// At the read level the closure holds while the row was rejected: the
	// rejection lives in the counts, not in the closure. The run folds the
	// rejection into its verdict — the test below pins that both can be true
	// at once, which is what the separate assertion is for.
	if reading.Completeness != etlbatchslice.VComplete {
		t.Fatalf("Completeness=%s, want complete at read level (the bytes were all consumed; the rejection is a row answer)", reading.Completeness)
	}
	runDir := t.TempDir()
	runResponse := run(t, etlbatchslice.ReadOptions{}, input, runDir)
	if runResponse.Record.Verdict != etlbatchslice.VPartial {
		t.Fatalf("the run verdict=%s, want partial (a row was rejected)", runResponse.Record.Verdict)
	}
	if !runResponse.Record.InputClosed {
		t.Fatal("the run record says InputClosed=false while every byte was consumed")
	}
}

// TestAnEmptyInputIsClosedAndComplete fixes N-11's empty case through the new
// assertion: zero bytes are the whole input, so closure holds, the verdict is
// complete, and the empty-input non-claim is named.
func TestAnEmptyInputIsClosedAndComplete(t *testing.T) {
	world := mustWorld(t)
	contract := etlbatchslice.DefaultContract(mustRates(t))
	data, err := etlbatchslice.DataOf(world.World, contract.DataID)
	if err != nil {
		t.Fatalf("find the Data: %v", err)
	}
	reading, err := etlbatchslice.Read(data, etlbatchslice.TypesOf(world.World.Semantics), nil, etlbatchslice.ReadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !reading.InputClosed {
		t.Fatal("InputClosed=false, want true (zero bytes is the whole input)")
	}
	if reading.Completeness != etlbatchslice.VComplete {
		t.Fatalf("Completeness=%s, want complete (N-11: readable and empty)", reading.Completeness)
	}
	hasEmpty := false
	for _, entry := range reading.Unchecked {
		if entry == "empty-input" {
			hasEmpty = true
		}
	}
	if !hasEmpty {
		t.Fatalf("the empty-input non-claim is not named: %+v", reading.Unchecked)
	}
}

// TestAFailingReaderCarriesTheClosureReason fixes the reader-failure path:
// the closure does not hold and names the row it failed at.
func TestAFailingReaderCarriesTheClosureReason(t *testing.T) {
	dir := t.TempDir()
	response := run(t, etlbatchslice.ReadOptions{FailAtRow: 2}, fixedInput(t), dir)
	if response.Record.Verdict != etlbatchslice.VPartial {
		t.Fatalf("verdict=%s, want partial", response.Record.Verdict)
	}
	if response.Record.InputClosed {
		t.Fatal("InputClosed=true, want false (the reader failed mid-input)")
	}
	if response.Record.InputClosureReason != "reader-failed-at-row:3" {
		t.Fatalf("closure reason=%q, want reader-failed-at-row:3", response.Record.InputClosureReason)
	}
}

// TestAnUnavailableReadCarriesItsClosureReason fixes the unavailable path: a
// read whose parse stopped before the end reports closure=false with the same
// reason the read gave, and the record (not an error) carries it.
func TestAnUnavailableReadCarriesItsClosureReason(t *testing.T) {
	world := mustWorld(t)
	contract := etlbatchslice.DefaultContract(mustRates(t))
	data, err := etlbatchslice.DataOf(world.World, contract.DataID)
	if err != nil {
		t.Fatalf("find the Data: %v", err)
	}
	// LazyQuotes is off, so a lone quote inside a field is a parse error: the
	// reader stops before the end of the bytes.
	unreadable := []byte(firstLine(fixedInput(t)) + "\nO-1\t\"ACME\taccepted\t2\t150.000\tUSD\n")
	reading, err := etlbatchslice.Read(data, etlbatchslice.TypesOf(world.World.Semantics), unreadable, etlbatchslice.ReadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if reading.InputClosed {
		t.Fatal("InputClosed=true, want false (the parse stopped before the end)")
	}
	if !strings.HasPrefix(reading.InputClosureReason, "input-unreadable:") {
		t.Fatalf("closure reason=%q, want the input-unreadable prefix", reading.InputClosureReason)
	}
	if reading.Completeness != etlbatchslice.VPartial {
		t.Fatalf("Completeness=%s, want partial", reading.Completeness)
	}
}

// TestThePublishedRunJSONCarriesTheClosureAssertion fixes that the closure
// assertion survives into the published run.json: a complete run records
// inputClosed=true and a truncated run records inputClosed=false with its
// reason, so a Consumer reading run.json can tell the two apart without
// re-reading the input.
func TestThePublishedRunJSONCarriesTheClosureAssertion(t *testing.T) {
	completeDir := t.TempDir()
	complete := run(t, etlbatchslice.ReadOptions{}, fixedInput(t), completeDir)
	if !complete.Record.InputClosed {
		t.Fatal("the complete run's record says InputClosed=false")
	}
	raw, err := os.ReadFile(filepath.Join(completeDir, "run.json"))
	if err != nil {
		t.Fatal(err)
	}
	var published struct {
		InputClosed        bool   `json:"inputClosed"`
		InputClosureReason string `json:"inputClosureReason"`
		Verdict            string `json:"verdict"`
	}
	if err := json.Unmarshal(raw, &published); err != nil {
		t.Fatalf("the published run.json is not the record shape: %v", err)
	}
	if !published.InputClosed || published.InputClosureReason != "" {
		t.Fatalf("the published run.json closure columns disagree with the record: %+v", published)
	}

	partialDir := t.TempDir()
	partial := run(t, etlbatchslice.ReadOptions{TruncateAtRow: 3}, fixedInput(t), partialDir)
	if partial.Record.InputClosed || partial.Record.InputClosureReason == "" {
		t.Fatalf("the partial run's record closure columns are wrong: closed=%t reason=%q",
			partial.Record.InputClosed, partial.Record.InputClosureReason)
	}
	raw, err = os.ReadFile(filepath.Join(partialDir, "run.json"))
	if err != nil {
		t.Fatal(err)
	}
	published = struct {
		InputClosed        bool   `json:"inputClosed"`
		InputClosureReason string `json:"inputClosureReason"`
		Verdict            string `json:"verdict"`
	}{}
	if err := json.Unmarshal(raw, &published); err != nil {
		t.Fatalf("the partial run.json is not the record shape: %v", err)
	}
	if published.InputClosed || published.InputClosureReason != "read-cut-after-row:4" {
		t.Fatalf("the published partial run.json closure columns disagree: %+v", published)
	}
}

func firstLine(input []byte) string {
	s := string(input)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}
