package etlbatchslice

import (
	"fmt"
	"math/big"
	"sort"
)

// The chunked execution shape (design §5's チャンク row, N-03). The read's row
// span is partitioned into contiguous ranges; each range's rows run through
// the same filter→convert→group step the single-pass Transform uses, and the
// partial states merge into the same groups.
//
// The merge is qualified, not automatic. Two conditions must hold, and the
// code checks both:
//
//  1. Coverage: the ranges must tile the whole row span from the first row to
//     the last, with no gap and no overlap. A chunk missing rows, or two
//     chunks sharing rows, is refused with the rows named — the merged result
//     of an unqualified cover is not the full aggregation, whatever its
//     arithmetic.
//  2. Exact partial state: a partial carries the exact rational amount and the
//     exact integer quantity sum. A chunk that rounds its amount before
//     merging produces a different sum than one final rounding, and the merged
//     digest stops matching the single-pass digest — the comparison against
//     the single-pass result is what detects it (the rounding negative is
//     pinned in chunk_test.go, not assumed).
//
// The chunked path is a component with its own tests; Run does not choose it.
// Which execution shape a run uses is a decision about the acquisition and
// output contract (design §5), and this slice has no chunked acquisition
// source yet.

// RowRange is one chunk's row span, inclusive on both ends.
type RowRange struct {
	First int
	Last  int
}

// QualifyChunkCoverage checks that the ranges tile the row span from row 1 to
// lastRow: no gap, no overlap, none empty. It returns the first broken
// condition with the rows named.
func QualifyChunkCoverage(chunks []RowRange, lastRow int) error {
	if len(chunks) == 0 {
		return fmt.Errorf("no chunk covers the rows")
	}
	ordered := append([]RowRange(nil), chunks...)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].First < ordered[j].First })
	prev := RowRange{First: 1, Last: 0}
	expect := 1
	for _, chunk := range ordered {
		if chunk.First > chunk.Last {
			return fmt.Errorf("chunk rows %d-%d is empty", chunk.First, chunk.Last)
		}
		if chunk.First < expect {
			return fmt.Errorf("chunk rows %d-%d overlap the earlier chunk's rows %d-%d",
				chunk.First, chunk.Last, prev.First, prev.Last)
		}
		if chunk.First > expect {
			return fmt.Errorf("rows %d-%d are in no chunk", expect, chunk.First-1)
		}
		prev = chunk
		expect = chunk.Last + 1
	}
	if expect-1 != lastRow {
		return fmt.Errorf("rows %d-%d are in no chunk", expect, lastRow)
	}
	return nil
}

// ChunkPartial carries one chunk's exact aggregate state per group key. The
// amount is the exact rational the rows produced; there is no rounded form of
// a partial, because a rounded partial is not a merge-qualified state (N-03).
type ChunkPartial struct {
	Quantities map[string]int64
	Amounts    map[string]*big.Rat
}

// MergeChunkPartials sums the partials per group key. The addition is exact:
// quantities are summed as integers, amounts as rationals, and no rounding
// happens until the merged group is rendered at the contract's scale, once.
//
// A quantity total that does not fit in int64 is refused instead of wrapped:
// a wrapped total is a different number, and a merge that publishes it would
// claim a sum the inputs do not add up to.
func MergeChunkPartials(partials []ChunkPartial) (map[string]int64, map[string]*big.Rat, error) {
	quantities := map[string]int64{}
	amounts := map[string]*big.Rat{}
	for _, partial := range partials {
		for key, quantity := range partial.Quantities {
			merged, ok := addQuantity(quantities[key], quantity)
			if !ok {
				return nil, nil, &ErrUnsupported{
					What:   "quantity-total",
					Detail: "the merged quantity for group " + key + " does not fit in int64",
				}
			}
			quantities[key] = merged
		}
		for key, amount := range partial.Amounts {
			merged, exists := amounts[key]
			if !exists {
				merged = new(big.Rat)
				amounts[key] = merged
			}
			merged.Add(merged, amount)
		}
	}
	return quantities, amounts, nil
}

// TransformChunked runs the three steps over the declared chunks and merges
// the partial states. The outcome rows, the counts and the groups must come
// out the same as the single-pass Transform over the same read; the caller
// verifies that by comparing the rendered summary's digest (chunk_test.go
// pins both the match and the rounding divergence).
func TransformChunked(reading Reading, contract Contract, chunks []RowRange) (TransformResult, error) {
	if contract.Convert.Rates.SourceRevision == "" {
		return TransformResult{}, fmt.Errorf("the conversion table was not read: no Source revision")
	}
	if len(reading.Rows) == 0 {
		// Nothing to partition: the single-pass answer is the answer.
		return Transform(reading, contract)
	}
	lastRow := 0
	for _, row := range reading.Rows {
		if row.Row > lastRow {
			lastRow = row.Row
		}
	}
	if err := QualifyChunkCoverage(chunks, lastRow); err != nil {
		return TransformResult{}, err
	}

	outcomes := append([]RowOutcome(nil), reading.Outcomes...)
	byRow := map[int]int{}
	for i, outcome := range outcomes {
		byRow[outcome.Row] = i
	}

	// One step per chunk, over the shared outcome slice: the tiling
	// guarantees every row is written by exactly one chunk, so the combined
	// outcomes are the single-pass outcomes row for row.
	var partials []ChunkPartial
	accepted, filtered, undecided := 0, 0, 0
	for _, chunk := range chunks {
		chunkCounts := Counts{}
		step := newRowStep(outcomes, byRow, &chunkCounts)
		for _, row := range reading.Rows {
			if row.Row < chunk.First || row.Row > chunk.Last {
				continue
			}
			if err := step.apply(row, contract); err != nil {
				return TransformResult{}, err
			}
		}
		partial := ChunkPartial{Quantities: map[string]int64{}, Amounts: map[string]*big.Rat{}}
		for key, accumulatorFor := range step.aggregate {
			partial.Quantities[key] = accumulatorFor.quantity
			// The partial carries the exact state, not the rendered value:
			// renderDecimal here would be the intermediate rounding the
			// qualification forbids.
			partial.Amounts[key] = new(big.Rat).Set(accumulatorFor.amount)
		}
		partials = append(partials, partial)
		accepted += chunkCounts.Accepted
		filtered += chunkCounts.Filtered
		undecided += chunkCounts.Undecided
	}

	quantities, amounts, mergeErr := MergeChunkPartials(partials)
	if mergeErr != nil {
		return TransformResult{}, mergeErr
	}
	counts := Counts{
		InputRows:     reading.Counts.InputRows,
		DuplicateKeys: reading.Counts.DuplicateKeys,
		Rejected:      reading.Counts.Rejected,
		Undecided:     reading.Counts.Undecided + undecided,
		Accepted:      accepted,
		Filtered:      filtered,
	}

	groups := make([]Group, 0, len(quantities))
	for key, quantity := range quantities {
		groups = append(groups, Group{
			Key:       key,
			Quantity:  quantity,
			AmountJPY: renderDecimal(amounts[key], contract.Convert.Scale),
		})
	}
	sort.SliceStable(groups, func(i, j int) bool { return groups[i].Key < groups[j].Key })
	counts.Groups = len(groups)
	sort.SliceStable(outcomes, func(i, j int) bool { return outcomes[i].Row < outcomes[j].Row })
	return TransformResult{Groups: groups, Outcomes: outcomes, Counts: counts}, nil
}
