package etlbatchslice_test

// The composite-key fingerprint must be injective. The old implementation
// joined the raw key cells with a "\x1f" separator, so two different composite
// keys could collide when a cell itself carries the separator — ("a\x1f b","c")
// and ("a","b\x1f c") joined to the same bytes, and one row was read as the
// other's duplicate (the #4411 review's composite-key case). The fingerprint
// now length-prefixes each part, which cannot collide without a second
// escaping convention.

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/operations"
	"tei/internal/semantic"
	"tei/internal/workspace"
	dataimportcheck "tei/tools/reference-data-import-check"
	etlbatchslice "tei/tools/reference-etl-batch-slice"
)

// compositeKeyWorkspace copies the example Workspace and declares the business
// key over TWO attributes (order_id and customer), so the read's duplication
// check runs over a composite key.
func compositeKeyWorkspace(t *testing.T) string {
	t.Helper()
	root := copyExampleWorkspace(t)
	rowPath := filepath.Join(root, "semantic", "etl", "order-row.tei")
	raw, err := os.ReadFile(rowPath)
	if err != nil {
		t.Fatal(err)
	}
	edited := strings.Replace(string(raw),
		"    candidate-key business_order {\n        field etl.order_row.order_id\n    }",
		"    candidate-key business_order {\n        field etl.order_row.order_id\n        field etl.order_row.customer\n    }", 1)
	if edited == string(raw) {
		t.Fatal("the declaration did not contain the candidate key the test edits")
	}
	if err := os.WriteFile(rowPath, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	// Keep the run plan's declared key consistent with the Data's candidate
	// key. This test drives Read directly, so the slice's plan binding is not
	// in play, but a Workspace whose two faces disagree is not a fixture a
	// reader should meet.
	planPath := filepath.Join(root, "semantic", "etl", "batch.tei")
	planRaw, err := os.ReadFile(planPath)
	if err != nil {
		t.Fatal(err)
	}
	planEdited := strings.Replace(string(planRaw),
		"    key etl.order_row.order_id",
		"    key etl.order_row.order_id\n    key etl.order_row.customer", 1)
	if planEdited == string(planRaw) {
		t.Fatal("the declaration did not contain the plan key the test edits")
	}
	if err := os.WriteFile(planPath, []byte(planEdited), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// Two composite keys that collide under a separator join stay distinct, and a
// true duplicate is still detected: the three expectations in one read.
func TestCompositeKeysThatCollideUnderASeparatorJoinStayDistinct(t *testing.T) {
	root := compositeKeyWorkspace(t)
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatalf("load Workspace: %v", err)
	}
	data, err := etlbatchslice.DataOf(loaded.World, etlbatchslice.DefaultContractSpec().DataID)
	if err != nil {
		t.Fatalf("resolve the Data: %v", err)
	}
	input := "order_id\tcustomer\tstatus\tquantity\tunit_price\tcurrency\n" +
		// ("a\x1fb","c") and ("a","b\x1fc"): distinct pairs that the old
		// separator join collapsed into one fingerprint.
		"a\x1fb\tc\taccepted\t1\t100.000\tJPY\n" +
		"a\tb\x1fc\taccepted\t1\t100.000\tJPY\n" +
		// A genuine duplicate pair: the check must still fire.
		"x\ty\taccepted\t1\t100.000\tJPY\n" +
		"x\ty\taccepted\t2\t100.000\tJPY\n"
	reading, err := etlbatchslice.Read(data, etlbatchslice.TypesOf(loaded.World.Semantics), []byte(input), etlbatchslice.ReadOptions{})
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if reading.Counts.DuplicateKeys != 1 {
		t.Fatalf("duplicateKeys=%d, want 1: the two separator-carrying pairs are distinct keys, the x/y pair is the one duplicate", reading.Counts.DuplicateKeys)
	}
	for _, outcome := range reading.Outcomes {
		for _, code := range outcome.Codes {
			if strings.Contains(code, dataimportcheck.CodeDuplicateKeyOfRow) && (strings.HasSuffix(code, "-of-row-1") || strings.HasSuffix(code, "-of-row-2")) {
				t.Fatalf("a separator-carrying pair was read as a duplicate: %s", code)
			}
		}
	}
	// And the duplicate names the first of the two x/y rows: the frame
	// line number (header included), which is 4 here.
	found := false
	for _, outcome := range reading.Outcomes {
		for _, code := range outcome.Codes {
			if code == dataimportcheck.DuplicateKeyCode(4) {
				found = true
			}
		}
	}
	if !found {
		t.Fatalf("no outcome names the x/y duplicate: %+v", reading.Outcomes)
	}
}

func TestSeveralCandidateKeysRefuseTheRead(t *testing.T) {
	data := &semantic.Data{ID: "s.d",
		Attributes: []semantic.Attribute{{ID: "s.d.a", Symbol: "a"}, {ID: "s.d.b", Symbol: "b"}},
		CandidateKeys: []semantic.CandidateKey{
			{ID: "s.d.k1", Attributes: []core.CanonicalID{"s.d.a"}},
			{ID: "s.d.k2", Attributes: []core.CanonicalID{"s.d.b"}},
		}}
	_, err := etlbatchslice.Read(data, nil, []byte("a\tb\n1\t2\n"), etlbatchslice.ReadOptions{})
	if !errors.Is(err, operations.ErrAmbiguousRecordKey) {
		t.Fatalf("err=%v, want the ambiguous identity key", err)
	}
}
