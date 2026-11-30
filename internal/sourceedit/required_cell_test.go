package sourceedit

import (
	"bytes"
	"strings"
	"testing"

	"tei/internal/sourceindex"
)

const testRequiredDataTable = "<!-- tei: data InspectionResponse in studio -->\n" +
	"| attribute | type | required | display |\n" +
	"| --- | --- | --- | --- |\n" +
	"| schemaVersion | std.text | yes | Schema |\n" +
	"| snapshotFingerprint | std.text | no | Snapshot |\n"

func TestRequiredCellPlanPreservesSourceBytes(t *testing.T) {
	// Both the Japanese prose and the unmarked table contain the text
	// being edited. A source-wide string replacement would corrupt them.
	source := []byte("\xef\xbb\xbf# メモ: no を変えない\r\n\r\n" +
		strings.ReplaceAll(testRequiredDataTable, "\n", "\r\n") +
		"\r\nUnmarked:\r\n| required | other |\r\n| --- | --- |\r\n| no | preserved |\r\n")
	before := append([]byte(nil), source...)
	plan, err := PlanRequiredCell(
		source, "studio.inspection_response", "studio.inspection_response.snapshot_fingerprint", true)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Start <= 0 || plan.End <= plan.Start ||
		plan.Before != "no" || plan.After != "yes" ||
		string(source[plan.Start:plan.End]) != plan.Before {
		t.Fatalf("wrong original byte interval or values: %+v", plan)
	}
	want := append([]byte(nil), source[:plan.Start]...)
	want = append(want, "yes"...)
	want = append(want, source[plan.End:]...)
	got := plan.ResultBytes()
	if !bytes.Equal(got, want) || bytes.Equal(got, source) {
		t.Fatal("planned edit changed bytes outside the selected cell")
	}
	if !bytes.Equal(source, before) {
		t.Fatal("read-only plan mutated the original Source")
	}
	if plan.BeforeFingerprint != sourceindex.Fingerprint(before) ||
		plan.AfterFingerprint != sourceindex.Fingerprint(want) {
		t.Fatal("plan lost the full Source byte fingerprints")
	}
	got[0] = 'X'
	if !bytes.Equal(plan.ResultBytes(), want) {
		t.Fatal("ResultBytes exposed a mutable reference to planned Source")
	}
	// Old plans are not evidence of the current disk version; callers must
	// re-check the before digest and location before accepting.
	if sourceindex.Fingerprint(plan.ResultBytes()) != plan.AfterFingerprint {
		t.Fatal("planned Source is not reproducible")
	}
	reverse, err := PlanRequiredCell(
		plan.ResultBytes(), "studio.inspection_response", "studio.inspection_response.snapshot_fingerprint", false)
	if err != nil {
		t.Fatal(err)
	}
	if reverse.Before != "yes" || reverse.After != "no" ||
		!bytes.Equal(reverse.ResultBytes(), source) {
		t.Fatal("reverse one-cell edit did not preserve the original byte sequence")
	}
}

func TestRequiredCellPlanRejectsMissingOrAmbiguousTarget(t *testing.T) {
	base := []byte(testRequiredDataTable)
	for _, tc := range []struct {
		name, data, attr string
		source           []byte
	}{
		{name: "wrong-data", data: "studio.other", attr: "studio.inspection_response.snapshot_fingerprint", source: base},
		{name: "wrong-attribute", data: "studio.inspection_response", attr: "studio.inspection_response.unknown", source: base},
		{name: "two-definitions", data: "studio.inspection_response", attr: "studio.inspection_response.snapshot_fingerprint", source: append(append([]byte(nil), base...), base...)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			original := append([]byte(nil), tc.source...)
			if _, err := PlanRequiredCell(tc.source, tc.data, tc.attr, true); err == nil {
				t.Fatal("unqualified Source produced a patch")
			}
			if !bytes.Equal(tc.source, original) {
				t.Fatal("a rejected candidate changed Source bytes")
			}
		})
	}
	if _, err := PlanRequiredCell(base, "studio.inspection_response", "studio.inspection_response.schema_version", true); err == nil {
		t.Fatal("an unchanged required cell produced a redundant plan")
	}
}
