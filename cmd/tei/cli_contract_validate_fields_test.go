package main

import (
	"os"
	"sort"
	"strings"
	"testing"
)

// #6113 lists the fields a Consumer of `tei three-element validate` has to read. The
// CLI contract is where those fields are published, and five of them were missing:
// crudConflictStatus, unusedData, unreferencedFunctions, missingBusinessMapping and
// infoCount. A consumer that read only the contract could not know they exist.
//
// This expectation reads validate's own field names out of the self-model fixture and
// requires the contract to name each one, so a field added to the report without a
// contract update is a test failure.

// validateReportFields returns the attribute ids the fixture declares for
// validationReport, which is the emitted field set.
func validateReportFields(t *testing.T) []string {
	t.Helper()
	model := loadSelfModel(t)
	for _, data := range model.DataElements {
		if data.ID != "validationReport" {
			continue
		}
		ids := make([]string, 0, len(data.Attributes))
		for _, attr := range data.Attributes {
			ids = append(ids, attr.ID)
		}
		sort.Strings(ids)
		return ids
	}
	t.Fatalf("the fixture has no validationReport data element")
	return nil
}

// The CLI contract names every field validate emits.
func TestCLIContractNamesEveryValidateField(t *testing.T) {
	raw, err := os.ReadFile(cliContractPath)
	if err != nil {
		t.Fatalf("read CLI contract: %v", err)
	}
	doc := string(raw)

	for _, field := range validateReportFields(t) {
		if !strings.Contains(doc, "`"+field+"`") {
			t.Errorf("the CLI contract does not name validate's field %q; a consumer reading only the contract cannot know it exists (#6113)", field)
		}
	}
}

// The contract says which parts of the report are NOT provable from the model, so a
// reader does not take an empty list for a clean bill. This checks the three
// qualifying sentences the fields need.
func TestCLIContractQualifiesTheAmbiguousValidateFields(t *testing.T) {
	raw, err := os.ReadFile(cliContractPath)
	if err != nil {
		t.Fatalf("read CLI contract: %v", err)
	}
	doc := string(raw)

	for _, need := range []struct {
		text string
		why  string
	}{
		{"空を未使用の証明と読まない", "an empty unusedData must not read as proof of non-use (§29.1)"},
		{"`manual`の活動は不足ではない", "a manual activity must not be called a gap (#6113 TE-MS-02)"},
		{"レビューが要る", "crudConflictStatus must be described as a review flag, not a verdict"},
	} {
		if !strings.Contains(doc, need.text) {
			t.Errorf("the CLI contract is missing %q (%s)", need.text, need.why)
		}
	}
}
