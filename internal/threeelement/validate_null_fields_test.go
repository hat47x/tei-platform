package threeelement

import (
	"encoding/json"
	"testing"
)

// TestValidationReportListFieldsAreNeverNull pins #7007: a nil slice marshals to
// `null`, and a caller reading `diagnostics: null` alongside `errorCount: 0`
// cannot tell "checked and found none" from "the check did not run". The same rule
// is stated in crud_gaps.go for Gaps.
//
// Both directions are checked: a field that stays empty must encode as [], and a
// field with entries must keep them. Only pinning the empty case would pass if the
// fix erased the entries too.
func TestValidationReportListFieldsAreNeverNull(t *testing.T) {
	model := NewThreeElementModel("null-fields-fixture", "null fields fixture")
	// One Data element with no reference: unusedData must name it, so the non-empty
	// direction has something to observe.
	model.DataElements = []DataElement{{ID: "orphan", Name: "Orphan"}}

	report := ValidateModel(model)

	encoded, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatal(err)
	}

	for _, field := range []string{"diagnostics", "unusedData", "unreferencedFunctions", "missingBusinessMapping"} {
		raw, ok := decoded[field]
		if !ok {
			t.Fatalf("%s is absent from the report; it must be present as an array", field)
		}
		if string(raw) == "null" {
			t.Fatalf("%s marshals to null; it must be [] so a caller can tell \"none\" from \"not checked\"", field)
		}
		if raw[0] != '[' {
			t.Fatalf("%s is not an array: %s", field, raw)
		}
	}

	// The non-empty direction: the orphan element must still be named.
	if len(report.UnusedData) != 1 || report.UnusedData[0] != "orphan" {
		t.Fatalf("the unreferenced element was lost: %+v", report.UnusedData)
	}
}
