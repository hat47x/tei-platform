package seiprobe_test

import (
	"crypto/sha256"
	"encoding/hex"
	"math/big"
	"os"
	"path/filepath"
	"testing"

	gamedomain "tei/research/tei-game-domain-probe-2026-12/gamedomain"
	"tei/research/tei-game-domain-probe-2026-12/sei/seiprobe"
)

// The fixture is a real dogfood record from the sei-cognition repository
// (actual_dogfood_quiet_infrastructure, 2026-09-14). Its own schema field
// (sei.personal-inquiry-continuity-dogfood/v0) and status field
// ("evaluation-only") state what it is. The digest fixes the bytes.
const seiDigest = "4ee61dbaedb523b3d6bfbd4bcb5437de054fae1fade10de8510959382119d218"

func readInquiry(t *testing.T) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "personal_inquiry_dogfood.json"))
	if err != nil {
		t.Fatalf("sei fixture: %v", err)
	}
	return raw
}

func TestTheInquiryMatchesItsDigest(t *testing.T) {
	sum := sha256.Sum256(readInquiry(t))
	if got := hex.EncodeToString(sum[:]); got != seiDigest {
		t.Fatalf("digest=%s, the record states %s; the file changed", got, seiDigest)
	}
}

// The real record holds 4 sources and 9 records (3 observation, 3 unknown,
// 3 hypothesis), and no decisions or reviews yet. The expectations are read
// from the fixture document itself.
func TestTheInquiryHoldsWhatTheTestExpects(t *testing.T) {
	inquiry, err := seiprobe.Decode(readInquiry(t))
	if err != nil {
		t.Fatal(err)
	}
	if inquiry.Status != "evaluation-only" {
		t.Fatalf("status=%q, the record states evaluation-only", inquiry.Status)
	}
	if len(inquiry.Sources) != 4 {
		t.Fatalf("sources=%d, want 4", len(inquiry.Sources))
	}
	if len(inquiry.Records) != 9 {
		t.Fatalf("records=%d, want 9", len(inquiry.Records))
	}
	kindCount := map[string]int{}
	for _, r := range inquiry.Records {
		kindCount[r.Kind]++
	}
	if kindCount["observation"] != 3 || kindCount["unknown"] != 3 || kindCount["hypothesis"] != 3 {
		t.Fatalf("kinds=%v, want observation=3 unknown=3 hypothesis=3", kindCount)
	}
	for _, r := range inquiry.Records {
		if r.Summary == "" {
			t.Fatalf("%s: the real records all carry a summary", r.ID)
		}
	}
}

// Every record kind in the real record is inside the producer's closed set,
// and the probe reports no kind findings. The set itself comes from the
// producer's RECORD_KINDS constant (dogfood_core.py), not from the fixture
// sample — the fixture only uses 3 of the 5 kinds.
func TestTheProbeReportsNoFindingsOnTheRealRecord(t *testing.T) {
	inquiry, err := seiprobe.Decode(readInquiry(t))
	if err != nil {
		t.Fatal(err)
	}
	if findings := seiprobe.CheckRecords(inquiry); len(findings) != 0 {
		t.Fatalf("findings=%+v, want none on the real record", findings)
	}
}

// The declared rule answers satisfied for every real record: all of them
// carry a summary. The rule question (summary presence) is decidable in the
// DSL; the evidence-chain questions are not (see the probe findings).
func TestTheDeclaredRuleDecidesTheRealRecords(t *testing.T) {
	loaded, err := gamedomain.LoadWorkspace(filepath.Join("..", "workspace"))
	if err != nil {
		t.Fatalf("the sei Workspace did not load: %v", err)
	}
	inquiry, err := seiprobe.Decode(readInquiry(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range inquiry.Records {
		decision, err := loaded.Decide("sei.inquiry_record.summary_present", gamedomain.Record{
			Data:    "sei.inquiry_record",
			Values:  map[string]*big.Rat{},
			TextVal: map[string]*string{"sei.inquiry_record.summary": &r.Summary},
		}, "tei.presence.is-present")
		if err != nil {
			t.Fatalf("%s: %v", r.ID, err)
		}
		if decision.Result != "satisfied" {
			t.Fatalf("%s answered %s; the real record carries a non-empty summary", r.ID, decision.Result)
		}
	}
}

// A record whose summary is absent is answered not-satisfied by the declared
// rule. The value is written by the test (the real records all have summaries),
// showing the rule can refuse.
func TestTheDeclaredRuleRefusesAnAbsentSummaryWrittenByTheTest(t *testing.T) {
	loaded, err := gamedomain.LoadWorkspace(filepath.Join("..", "workspace"))
	if err != nil {
		t.Fatal(err)
	}
	decision, err := loaded.Decide("sei.inquiry_record.summary_present", gamedomain.Record{
		Data:    "sei.inquiry_record",
		Values:  map[string]*big.Rat{},
		TextVal: map[string]*string{"sei.inquiry_record.summary": nil},
	}, "tei.presence.is-present")
	if err != nil {
		t.Fatal(err)
	}
	if decision.Result != "not-satisfied" {
		t.Fatalf("absent summary answered %s, want not-satisfied", decision.Result)
	}
}

// A record citing a source that no declared source names is reported by the
// probe (SOURCE_REF_UNKNOWN). The value is written by the test.
func TestTheProbeReportsAnUnknownSourceRefWrittenByTheTest(t *testing.T) {
	inquiry, err := seiprobe.Decode(readInquiry(t))
	if err != nil {
		t.Fatal(err)
	}
	inquiry.Records = append(inquiry.Records, seiprobe.Record{
		ID:         "test-record",
		Kind:       "observation",
		Summary:    "テスト用の記録",
		CapturedAt: "2026-12-10T00:00:00+09:00",
		SourceRefs: []string{"src-does-not-exist"},
	})
	findings := seiprobe.CheckRecords(inquiry)
	found := false
	for _, f := range findings {
		if f.Code == seiprobe.FindingSourceRefUnknown && f.Subject == "test-record" {
			found = true
		}
	}
	if !found {
		t.Fatalf("findings=%+v, want SOURCE_REF_UNKNOWN for test-record", findings)
	}
}
