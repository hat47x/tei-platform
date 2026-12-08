package writingprobe_test

import (
	"crypto/sha256"
	"encoding/hex"
	"math/big"
	"os"
	"path/filepath"
	"testing"

	gamedomain "tei/research/tei-game-domain-probe-2026-12/gamedomain"
	writingprobe "tei/research/tei-game-domain-probe-2026-12/writing/cswprobe"
)

// The hand-off fixture is real workflow data: it is the same document the
// cross-domain probe recorded for the Cultural Substrate Weaving workflow. The
// digest fixes the bytes.
const handoffDigest = "3a14700a2dea193234652770713ea90c7da6be0ba4531c919a343b44e1e689d3"

func readHandoff(t *testing.T) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "handoff_v0.json"))
	if err != nil {
		t.Fatalf("hand-off fixture: %v", err)
	}
	return raw
}

func TestTheHandoffMatchesItsDigest(t *testing.T) {
	sum := sha256.Sum256(readHandoff(t))
	if got := hex.EncodeToString(sum[:]); got != handoffDigest {
		t.Fatalf("digest=%s, the record states %s; the file changed", got, handoffDigest)
	}
}

// The workflow states two inputs, two runs, five fragments and two decisions.
// The expectations are written from the document.
func TestTheHandoffStatesWhatTheTestExpects(t *testing.T) {
	handoff, err := writingprobe.DecodeHandoff(readHandoff(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(handoff.StudyInputs) != 2 {
		t.Fatalf("inputs=%d, want 2", len(handoff.StudyInputs))
	}
	if len(handoff.Runs) != 2 {
		t.Fatalf("runs=%d, want 2", len(handoff.Runs))
	}
	if len(handoff.Fragments) != 5 {
		t.Fatalf("fragments=%d, want 5", len(handoff.Fragments))
	}
	if len(handoff.Decisions) != 2 {
		t.Fatalf("decisions=%d, want 2", len(handoff.Decisions))
	}
	// The five fragments state the four attributions between them, with
	// generated_proposal appearing twice.
	counts := map[string]int{}
	for _, fragment := range handoff.Fragments {
		counts[fragment.Attribution]++
	}
	if counts["source_material"] != 1 || counts["generated_proposal"] != 2 ||
		counts["contact_reading"] != 1 || counts["author_stated"] != 1 {
		t.Fatalf("attributions=%v, want 1/2/1/1", counts)
	}
	// The two decisions are adopt and hold.
	if handoff.Decisions[0].Decision != "adopt" || handoff.Decisions[1].Decision != "hold" {
		t.Fatalf("decisions=%q %q, want adopt and hold",
			handoff.Decisions[0].Decision, handoff.Decisions[1].Decision)
	}
}

// Every attribution and decision kind in the real hand-off is one the workflow's
// own distinction set lists, so the probe reports nothing.
func TestEveryLabelInTheRealHandoffIsRecorded(t *testing.T) {
	handoff, err := writingprobe.DecodeHandoff(readHandoff(t))
	if err != nil {
		t.Fatal(err)
	}
	if findings := writingprobe.AttributionsOutsideEnumeration(handoff); len(findings) != 0 {
		t.Fatalf("attribution findings=%+v, want none", findings)
	}
	if findings := writingprobe.DecisionsOutsideEnumeration(handoff); len(findings) != 0 {
		t.Fatalf("decision findings=%+v, want none", findings)
	}
	if len(writingprobe.Attributions) != 4 || len(writingprobe.DecisionKinds) != 4 {
		t.Fatalf("the sets hold %d attributions and %d decision kinds; the workflow states 4 and 4",
			len(writingprobe.Attributions), len(writingprobe.DecisionKinds))
	}
}

// A label the set does not list is reported, not refused.
func TestAnUnrecordedAttributionIsReportedNotRefused(t *testing.T) {
	handoff, err := writingprobe.DecodeHandoff(readHandoff(t))
	if err != nil {
		t.Fatal(err)
	}
	handoff.Fragments[0].Attribution = "synthesis"
	findings := writingprobe.AttributionsOutsideEnumeration(handoff)
	if len(findings) != 1 || findings[0].Code != writingprobe.FindingAttributionUnrecorded ||
		findings[0].Subject != "f-1" {
		t.Fatalf("findings=%+v, want one ATTRIBUTION_UNRECORDED for f-1", findings)
	}
}

// The declared rule decides the real ordinals: 1, 2, 1, 3, 4 are all inside
// [1, 100]. This is the trio (declaration, rule, data) holding in a domain
// whose records are not ticks and actors.
func TestTheDeclaredRuleDecidesTheRealOrdinals(t *testing.T) {
	loaded, err := gamedomain.LoadWorkspace(filepath.Join("..", "workspace"))
	if err != nil {
		t.Fatalf("the writing Workspace did not load: %v", err)
	}
	handoff, err := writingprobe.DecodeHandoff(readHandoff(t))
	if err != nil {
		t.Fatal(err)
	}
	readings := writingprobe.OrdinalReadings(handoff)
	if len(readings) != 5 {
		t.Fatalf("readings=%d, the hand-off states five fragments", len(readings))
	}
	for _, fragment := range handoff.Fragments {
		record := gamedomain.Record{
			Data:   "writing.candidate_fragment",
			Values: map[string]*big.Rat{"writing.candidate_fragment.ordinal": readings[fragment.FragmentID]},
		}
		decision, err := loaded.Decide("writing.candidate_fragment.ordinal_within_bounds", record, "tei.number.within")
		if err != nil {
			t.Fatalf("%s: %v", fragment.FragmentID, err)
		}
		if decision.Result != "satisfied" {
			t.Fatalf("%s ordinal %d answered %s", fragment.FragmentID, fragment.Ordinal, decision.Result)
		}
	}
}

// An ordinal the rule names as out of range is refuted. The value is written by
// the test, not read from the workflow, and the test says so.
func TestTheDeclaredRuleRefutesAnOrdinalWrittenByTheTest(t *testing.T) {
	loaded, err := gamedomain.LoadWorkspace(filepath.Join("..", "workspace"))
	if err != nil {
		t.Fatal(err)
	}
	record := gamedomain.Record{
		Data:   "writing.candidate_fragment",
		Values: map[string]*big.Rat{"writing.candidate_fragment.ordinal": big.NewRat(101, 1)},
	}
	decision, err := loaded.Decide("writing.candidate_fragment.ordinal_within_bounds", record, "tei.number.within")
	if err != nil {
		t.Fatal(err)
	}
	if decision.Result != "not-satisfied" {
		t.Fatalf("ordinal 101 answered %s", decision.Result)
	}
	// The probe's own reading agrees with the rule, which is what the two
	// answering the same question should do.
	findings := writingprobe.OrdinalsOutside(map[string]*big.Rat{"test": big.NewRat(101, 1)}, big.NewRat(1, 1), big.NewRat(100, 1))
	if len(findings) != 1 || findings[0].Code != writingprobe.FindingOrdinalOutOfRange {
		t.Fatalf("findings=%+v, want one ORDINAL_OUT_OF_RANGE", findings)
	}
}
