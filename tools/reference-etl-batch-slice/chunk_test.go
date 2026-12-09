package etlbatchslice_test

// The qualified chunked merge (design ﾂｧ5's 繝√Ε繝ｳ繧ｯ row, N-03). The positive:
// a chunked run over the fixed input produces the same groups, counts and
// outcomes as the single-pass transform, whatever the splitting. The
// negatives: a cover with a gap, an overlap, or an empty chunk is refused
// with the rows named, and partial states that were rounded before merging
// produce a different sum than one final rounding 窶・the comparison against
// the single-pass result is what detects that, so the test pins the
// divergence with real numbers instead of assuming it.

import (
	"math/big"
	"strings"
	"testing"

	"tei/internal/workspace"
	etlbatchslice "tei/tools/reference-etl-batch-slice"
)

// mustWorld loads the example's workspace the way the other tests do.
func mustWorld(t *testing.T) workspace.Result {
	t.Helper()
	loaded, err := workspace.Load(workspaceRoot)
	if err != nil {
		t.Fatalf("load Workspace: %v", err)
	}
	return loaded
}

// mustParseDecimal parses a decimal exactly. It is the same arithmetic the
// slice's own parser uses, restated here so the test states its numbers
// literally.
func mustParseDecimal(t *testing.T, text string) *big.Rat {
	t.Helper()
	value, ok := new(big.Rat).SetString(text)
	if !ok {
		t.Fatalf("%q is not a decimal", text)
	}
	return value
}

// chunkedOver splits the read's row span into n contiguous chunks and returns
// the chunked result.
func chunkedOver(t *testing.T, reading etlbatchslice.Reading, contract etlbatchslice.Contract, n int) etlbatchslice.TransformResult {
	t.Helper()
	lastRow := 0
	for _, row := range reading.Rows {
		if row.Row > lastRow {
			lastRow = row.Row
		}
	}
	var chunks []etlbatchslice.RowRange
	per := lastRow / n
	for i := 0; i < n; i++ {
		first := i*per + 1
		last := lastRow
		if i < n-1 {
			last = (i + 1) * per
		}
		chunks = append(chunks, etlbatchslice.RowRange{First: first, Last: last})
	}
	result, err := etlbatchslice.TransformChunked(reading, contract, chunks)
	if err != nil {
		t.Fatalf("chunked transform (%d chunks): %v", n, err)
	}
	return result
}

// The positive: the chunked merge over the fixed input reproduces the
// single-pass answer for several splittings, including one where the same
// customer's rows land in different chunks (N-03's same-key-across-chunks).
func TestChunkedAggregationMatchesTheSinglePass(t *testing.T) {
	contract := etlbatchslice.DefaultContract(mustRates(t))
	world := mustWorld(t)
	data, err := etlbatchslice.DataOf(world.World, contract.DataID)
	if err != nil {
		t.Fatalf("find the Data: %v", err)
	}
	reading, err := etlbatchslice.Read(data, etlbatchslice.TypesOf(world.World.Semantics), fixedInput(t), etlbatchslice.ReadOptions{})
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	single, err := etlbatchslice.Transform(reading, contract)
	if err != nil {
		t.Fatalf("single-pass transform: %v", err)
	}

	for _, n := range []int{1, 2, 3, 7} {
		chunked := chunkedOver(t, reading, contract, n)
		if len(chunked.Groups) != len(single.Groups) {
			t.Fatalf("%d chunks: groups=%d, want %d", n, len(chunked.Groups), len(single.Groups))
		}
		for i, group := range chunked.Groups {
			want := single.Groups[i]
			if group.Key != want.Key || group.Quantity != want.Quantity || group.AmountJPY != want.AmountJPY {
				t.Errorf("%d chunks: group %d = %+v, want %+v", n, i, group, want)
			}
		}
		if chunked.Counts.Accepted != single.Counts.Accepted ||
			chunked.Counts.Filtered != single.Counts.Filtered ||
			chunked.Counts.Undecided != single.Counts.Undecided ||
			chunked.Counts.Groups != single.Counts.Groups {
			t.Errorf("%d chunks: counts=%+v, want %+v", n, chunked.Counts, single.Counts)
		}
		if len(chunked.Outcomes) != len(single.Outcomes) {
			t.Fatalf("%d chunks: outcomes=%d, want %d", n, len(chunked.Outcomes), len(single.Outcomes))
		}
		for i, outcome := range chunked.Outcomes {
			if outcome.Row != single.Outcomes[i].Row || outcome.Status != single.Outcomes[i].Status {
				t.Errorf("%d chunks: outcome %d = %+v, want %+v", n, i, outcome, single.Outcomes[i])
			}
		}
	}
}

// A cover with a gap is refused, naming the rows no chunk covers.
func TestACoverWithAGapIsRefused(t *testing.T) {
	err := etlbatchslice.QualifyChunkCoverage([]etlbatchslice.RowRange{
		{First: 1, Last: 3}, {First: 5, Last: 8},
	}, 8)
	if err == nil {
		t.Fatal("a cover with a gap was qualified")
	}
	if !strings.Contains(err.Error(), "rows 4-4") {
		t.Fatalf("the refusal does not name the gap: %v", err)
	}
}

// A cover with an overlap is refused, naming the overlapping chunks.
func TestACoverWithAnOverlapIsRefused(t *testing.T) {
	err := etlbatchslice.QualifyChunkCoverage([]etlbatchslice.RowRange{
		{First: 1, Last: 5}, {First: 4, Last: 8},
	}, 8)
	if err == nil {
		t.Fatal("a cover with an overlap was qualified")
	}
	if !strings.Contains(err.Error(), "overlap") {
		t.Fatalf("the refusal does not name the overlap: %v", err)
	}
}

// A cover that does not start at the first row, or stops short of the last,
// is refused: rows outside every chunk would be silently unprocessed.
func TestACoverShortOfTheSpanIsRefused(t *testing.T) {
	if err := etlbatchslice.QualifyChunkCoverage([]etlbatchslice.RowRange{{First: 2, Last: 8}}, 8); err == nil {
		t.Fatal("a cover starting at row 2 was qualified")
	}
	if err := etlbatchslice.QualifyChunkCoverage([]etlbatchslice.RowRange{{First: 1, Last: 6}}, 8); err == nil {
		t.Fatal("a cover stopping at row 6 was qualified")
	}
	if err := etlbatchslice.QualifyChunkCoverage(nil, 8); err == nil {
		t.Fatal("an empty cover was qualified")
	}
	if err := etlbatchslice.QualifyChunkCoverage([]etlbatchslice.RowRange{{First: 5, Last: 5}}, 8); err == nil {
		t.Fatal("an empty chunk range was qualified")
	}
}

// N-03's 荳ｭ髢謎ｸｸ繧・negative, with real numbers: two partials of 0.3335 each,
// rounded at scale 3 before merging, sum to 0.668 窶・while the exact merge
// sums to 0.667 and renders 0.667 at the same scale. The difference between
// the chunked digest and the single-pass digest is what catches a chunk that
// rounded its intermediate state, so the test pins the divergence instead of
// trusting the merge.
func TestRoundedPartialsDivergeFromTheExactSum(t *testing.T) {
	const scale = 3
	exactChunk := mustParseDecimal(t, "0.3335")

	// The exact merge: 0.3335 + 0.3335 = 0.667, rendered 0.667 at scale 3.
	exactQuantities, exactAmounts, mergeErr := etlbatchslice.MergeChunkPartials([]etlbatchslice.ChunkPartial{
		{Quantities: map[string]int64{"ACME": 1}, Amounts: map[string]*big.Rat{"ACME": exactChunk}},
		{Quantities: map[string]int64{"ACME": 1}, Amounts: map[string]*big.Rat{"ACME": mustParseDecimal(t, "0.3335")}},
	})
	if mergeErr != nil {
		t.Fatalf("exact merge: %v", mergeErr)
	}
	if got := etlbatchslice.RenderDecimal(exactAmounts["ACME"], scale); got != "0.667" {
		t.Fatalf("the exact merge rendered %q, want 0.667", got)
	}
	if exactQuantities["ACME"] != 2 {
		t.Fatalf("the exact merge quantity %d, want 2", exactQuantities["ACME"])
	}

	// The rounded partials: each chunk rounds 0.3335 to 0.334 before merging.
	rounded := etlbatchslice.RenderDecimal(exactChunk, scale)
	if rounded != "0.334" {
		t.Fatalf("the chunk's rounding produced %q, want 0.334", rounded)
	}
	_, roundedAmounts, roundedErr := etlbatchslice.MergeChunkPartials([]etlbatchslice.ChunkPartial{
		{Quantities: map[string]int64{"ACME": 1}, Amounts: map[string]*big.Rat{"ACME": mustParseDecimal(t, rounded)}},
		{Quantities: map[string]int64{"ACME": 1}, Amounts: map[string]*big.Rat{"ACME": mustParseDecimal(t, rounded)}},
	})
	if roundedErr != nil {
		t.Fatalf("rounded merge: %v", roundedErr)
	}
	if got := etlbatchslice.RenderDecimal(roundedAmounts["ACME"], scale); got == "0.667" {
		t.Fatal("the rounded partials summed to the exact merge's value; the divergence the digest comparison relies on does not hold")
	}
	if got := etlbatchslice.RenderDecimal(roundedAmounts["ACME"], scale); got != "0.668" {
		t.Fatalf("the rounded partials rendered %q, want 0.668", got)
	}
}
