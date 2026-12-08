package etlbatchslice_test

import (
	"testing"

	dataimportcheck "tei/tools/reference-data-import-check"
	etlbatchslice "tei/tools/reference-etl-batch-slice"
)

// The two readers sit on the same input and must name the same problems with the
// same words. Before this test the codes were string literals in both packages,
// so a typo in one produced a code the other reader never matched and nothing
// named the set.
//
// The expectations below are the vocabulary a caller already branches on; they
// are written out here rather than compared with themselves, so renaming a
// constant without meaning to fails here instead of silently changing a
// contract.

func TestTheFindingVocabularyIsTheReadChecksOwn(t *testing.T) {
	want := map[string]string{
		"unknown-column":          dataimportcheck.CodeUnknownColumn,
		"duplicate-column":        dataimportcheck.CodeDuplicateColumn,
		"declared-column-missing": dataimportcheck.CodeDeclaredColumnMissing,
		"missing-key-column":      dataimportcheck.CodeMissingKeyColumn,
		"field-count-mismatch":    dataimportcheck.CodeFieldCountMismatch,
		"missing-key-value":       dataimportcheck.CodeMissingKeyValue,
		"type-mismatch":           dataimportcheck.CodeTypeMismatch,
	}
	for spelling, got := range want {
		if got != spelling {
			t.Errorf("the shared code %q was renamed to %q; callers branch on the old spelling",
				spelling, got)
		}
	}
}

// The duplicate-key code names the first row and keeps the exact spelling
// callers already match.
func TestTheDuplicateKeyCodeNamesTheFirstRow(t *testing.T) {
	if got := dataimportcheck.DuplicateKeyCode(7); got != "duplicate-key-of-row-7" {
		t.Fatalf("DuplicateKeyCode(7)=%q, want duplicate-key-of-row-7", got)
	}
	// The prefix and the built code agree, so a reader can match either.
	if got := dataimportcheck.CodeDuplicateKeyOfRow; got != "duplicate-key-of-row" {
		t.Fatalf("the prefix is %q", got)
	}
}

// The ETL slice reports a duplicate key with the shared spelling, through the
// shared builder. This is the case that would have broken if the two packages
// each kept their own format string.
func TestTheSliceReportsADuplicateKeyWithTheSharedCode(t *testing.T) {
	input := "order_id\tcustomer\tstatus\tquantity\tunit_price\tcurrency\n" +
		"O-5001\tACME\taccepted\t1\t100.000\tJPY\n" +
		"O-5001\tACME\taccepted\t2\t100.000\tJPY\n"
	response := run(t, etlbatchslice.ReadOptions{}, []byte(input), t.TempDir())
	if response.Record.Counts.DuplicateKeys != 1 {
		t.Fatalf("duplicateKeys=%d, want 1", response.Record.Counts.DuplicateKeys)
	}
	var found bool
	for _, outcome := range response.Reading.Outcomes {
		for _, code := range outcome.Codes {
			if code == dataimportcheck.DuplicateKeyCode(2) {
				found = true
			}
		}
	}
	if !found {
		t.Fatalf("no outcome carries %q: %+v",
			dataimportcheck.DuplicateKeyCode(2), response.Reading.Outcomes)
	}
}
