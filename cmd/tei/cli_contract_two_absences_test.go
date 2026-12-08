package main

import (
	"os"
	"strings"
	"testing"
)

// The CLI JSON contract's §5 gives the compatibility rules for v0. Issue #6676 found
// a case those rules do not name: changing HOW a field is absent (key omitted vs
// present-with-null) is not "adding a field", not "changing a field's meaning", and
// not "removing a field" — so the rules are silent about it, while a consumer's
// reading changes.
//
// §5.1 records the gap. These expectations keep it recorded, and keep the contract
// from claiming the rules already cover it.

// The contract's §5.1 exists and states the two behaviours with the measured examples.
func TestCLIContractRecordsTheTwoKindsOfAbsence(t *testing.T) {
	raw, err := os.ReadFile(cliContractPath)
	if err != nil {
		t.Fatalf("read CLI contract: %v", err)
	}
	doc := string(raw)

	for _, need := range []struct {
		text string
		why  string
	}{
		{"### 5.1", "the gap must be its own section under the compatibility rules"},
		{"キーが丸ごと消える", "the omitted-key case must be named"},
		{"キーは在り値が `null`", "the present-null case must be named"},
		{"`dataDataCrossReference.directed`", "the measured example must be cited"},
		{"`ValidationReport.diagnostics`", "the second measured example must be cited"},
		{"#6676", "the issue must be referenced"},
		{"キーの有無と値の `null` を必ず区別して読む", "the consumer instruction must be stated"},
	} {
		if !strings.Contains(doc, need.text) {
			t.Errorf("the CLI contract does not record %q (%s)", need.text, need.why)
		}
	}
}

// The contract must say the existing rules do NOT cover this, rather than implying
// that adding an omitempty field is already fully governed.
func TestCLIContractAdmitsTheRuleGap(t *testing.T) {
	raw, err := os.ReadFile(cliContractPath)
	if err != nil {
		t.Fatalf("read CLI contract: %v", err)
	}
	doc := string(raw)

	for _, need := range []struct {
		text string
		why  string
	}{
		{"互換規則に明記が無い", "the contract must admit the rules are silent"},
		{"穴の指摘", "the section must be framed as identifying a gap, not as restating the rules"},
		{"「この欄はキーごと消える」と告げる必要がある", "the obligation on whoever adds such a field must be stated"},
	} {
		if !strings.Contains(doc, need.text) {
			t.Errorf("the contract does not state %q (%s)", need.text, need.why)
		}
	}
}
