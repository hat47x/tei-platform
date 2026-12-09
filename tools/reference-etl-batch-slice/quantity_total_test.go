package etlbatchslice_test

// Quantity totals are sums, and a sum is a different value from its addends.
// Each row's quantity is checked against int64 when it is converted, but a
// group total can exceed the range even when every row fits. These tests pin
// the boundary: a total that fits exactly is accepted, one that does not fit
// is refused rather than wrapped (a wrapped total is a different number).

import (
	"math"
	"strconv"
	"strings"
	"testing"

	etlbatchslice "tei/tools/reference-etl-batch-slice"
)

// twoRowQuantityInput builds a fixed-shape input whose two accepted rows have
// the given quantities and the same customer, so they accumulate into one
// group.
func twoRowQuantityInput(first, second int64) []byte {
	header := "order_id\tcustomer\tstatus\tquantity\tunit_price\tcurrency\n"
	return []byte(header +
		"O-9001\tACME\taccepted\t" + strconv.FormatInt(first, 10) + "\t1.000\tJPY\n" +
		"O-9002\tACME\taccepted\t" + strconv.FormatInt(second, 10) + "\t1.000\tJPY\n")
}

// A total that lands exactly on MaxInt64 fits and is accepted: the boundary
// itself is not an overflow.
func TestAQuantityTotalOfExactlyMaxInt64IsAccepted(t *testing.T) {
	dir := t.TempDir()
	response := run(t, etlbatchslice.ReadOptions{}, twoRowQuantityInput(math.MaxInt64-1, 1), dir)
	if !response.Complete() {
		t.Fatalf("verdict=%s reason=%q, want complete at the exact int64 boundary",
			response.Record.Verdict, response.Record.Reason)
	}
	if len(response.Transform.Groups) != 1 {
		t.Fatalf("groups=%d, want 1", len(response.Transform.Groups))
	}
	if got := response.Transform.Groups[0].Quantity; got != math.MaxInt64 {
		t.Fatalf("quantity=%d, want %d", got, int64(math.MaxInt64))
	}
}

// One more than MaxInt64 is refused, the run is partial, and no summary is
// published: a wrapped total must not be published as if it were the sum.
func TestAQuantityTotalBeyondInt64IsRefused(t *testing.T) {
	dir := t.TempDir()
	response := run(t, etlbatchslice.ReadOptions{}, twoRowQuantityInput(math.MaxInt64, 1), dir)
	if response.Record.Verdict != etlbatchslice.VPartial {
		t.Fatalf("verdict=%s, want partial for an overflowing total", response.Record.Verdict)
	}
	if !strings.Contains(response.Record.Reason, "quantity-total") {
		t.Fatalf("reason=%q does not name the overflowing total", response.Record.Reason)
	}
	named := false
	for _, entry := range response.Record.Unchecked {
		if strings.Contains(entry, "unsupported:quantity-total") {
			named = true
		}
	}
	if !named {
		t.Fatalf("unchecked=%v does not name unsupported:quantity-total", response.Record.Unchecked)
	}
	if response.Summary != nil {
		t.Fatal("an overflowing run published a summary")
	}
}

// The chunked merge has the same boundary: exact MaxInt64 merges, one more is
// refused with the same vocabulary.
func TestTheChunkMergeRefusesAWrappedQuantityTotal(t *testing.T) {
	partial := func(quantity int64) etlbatchslice.ChunkPartial {
		return etlbatchslice.ChunkPartial{Quantities: map[string]int64{"ACME": quantity}}
	}
	if _, _, err := etlbatchslice.MergeChunkPartials([]etlbatchslice.ChunkPartial{
		partial(math.MaxInt64 - 1), partial(1),
	}); err != nil {
		t.Fatalf("the exact boundary was refused: %v", err)
	}
	_, _, err := etlbatchslice.MergeChunkPartials([]etlbatchslice.ChunkPartial{
		partial(math.MaxInt64), partial(1),
	})
	if err == nil {
		t.Fatal("a merged total beyond int64 was accepted")
	}
	if !strings.Contains(err.Error(), "quantity-total") {
		t.Fatalf("the refusal does not name the overflowing total: %v", err)
	}
}
