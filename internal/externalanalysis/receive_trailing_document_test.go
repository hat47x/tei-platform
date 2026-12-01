package externalanalysis

import (
	"strings"
	"testing"
)

// A second JSON document after the Evidence is not part of it. Every entry that
// reads a saved analysis output must refuse the pair rather than silently
// projecting the first document, because the receipt's digest covers bytes the
// projection then ignores.
//
// This was measured wrongly once (#6429): the trailing file was overwritten
// with the clean fixture before the consumer read it, so a refused input looked
// accepted. The test reads both files and asserts the two outcomes differ, so
// the same measurement mistake cannot pass.
func TestReceiveRefusesASecondJSONDocument(t *testing.T) {
	source := fixture(t, "rea-6.8.0/analysis.json")

	trailing := make([]byte, 0, len(source)+3)
	trailing = append(trailing, source...)
	trailing = append(trailing, []byte(" {}")...)

	clean := Receive(source, Tool{Name: "rea"}, testTime)
	second := Receive(trailing, Tool{Name: "rea"}, testTime)

	if clean.State != StateComplete {
		t.Fatalf("the clean fixture must be a whole receipt: state=%s reason=%s", clean.State, clean.Reason)
	}
	if second.State == StateComplete {
		t.Fatalf("a second JSON document was read as a whole receipt: %s", second.Reason)
	}
	if !strings.Contains(second.Reason, "after top-level value") {
		t.Fatalf("the refusal does not name the second document: %s", second.Reason)
	}
	// The digest still covers the trailing bytes, so the two receipts are
	// distinguishable measurements rather than the same one read twice.
	if clean.Raw.Fingerprint == second.Raw.Fingerprint {
		t.Fatal("the trailing receipt keeps the clean fingerprint: the bytes were not read as they are")
	}
	if clean.Raw.Bytes != len(source) || second.Raw.Bytes != len(trailing) {
		t.Fatalf("byte counts changed: clean=%d/%d trailing=%d/%d",
			clean.Raw.Bytes, len(source), second.Raw.Bytes, len(trailing))
	}
}
