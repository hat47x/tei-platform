package etlbatchslice

import (
	"fmt"
	"math"
	"math/big"
	"sort"
)

// Transform applies the contract's Filter, Convert and Aggregate to a read
// result. It returns the summary groups, the per-row outcomes and the counts.
//
// The three steps are separate functions below; the type does not allow a
// second Filter, Convert or Aggregate (design §12.2: no second operator DSL and
// no second aggregate engine).
type TransformResult struct {
	Groups   []Group      `json:"groups"`
	Outcomes []RowOutcome `json:"outcomes"`
	Counts   Counts       `json:"counts"`
	// Unsupported is set when a declared conversion cannot be applied. The run
	// is then not a complete one, and no summary is published.
	Unsupported *ErrUnsupported `json:"unsupported,omitempty"`
}

// Transform runs the three steps. It never substitutes a zero for a value it
// cannot convert.
func Transform(reading Reading, contract Contract) (TransformResult, error) {
	if contract.Convert.Rates.SourceRevision == "" {
		return TransformResult{}, fmt.Errorf("the conversion table was not read: no Source revision")
	}
	outcomes := append([]RowOutcome(nil), reading.Outcomes...)
	byRow := map[int]int{}
	for i, outcome := range outcomes {
		byRow[outcome.Row] = i
	}

	counts := Counts{
		InputRows:     reading.Counts.InputRows,
		DuplicateKeys: reading.Counts.DuplicateKeys,
		// Rows the read already refused or could not decide are carried over:
		// the transform only sees the rows that survived the read, so it must
		// not report their count as zero (N-10: no partial-to-complete
		// rounding).
		Rejected:  reading.Counts.Rejected,
		Undecided: reading.Counts.Undecided,
	}

	step := newRowStep(outcomes, byRow, &counts)
	for _, row := range reading.Rows {
		if err := step.apply(row, contract); err != nil {
			return TransformResult{}, err
		}
	}

	groups := step.renderGroups(contract)
	sort.SliceStable(groups, func(i, j int) bool { return groups[i].Key < groups[j].Key })
	counts.Groups = len(groups)
	sort.SliceStable(outcomes, func(i, j int) bool { return outcomes[i].Row < outcomes[j].Row })
	return TransformResult{Groups: groups, Outcomes: outcomes, Counts: counts}, nil
}

// rowStep is one row's filter→convert→group step, shared by the single-pass
// Transform and the chunked path (chunk.go). Sharing the step is what keeps
// the chunked merge from growing a second aggregate engine: a chunk's partial
// state is produced by the same code that produces the single-pass state.
type rowStep struct {
	outcomes  []RowOutcome
	byRow     map[int]int
	counts    *Counts
	aggregate map[string]*accumulator
	ordered   []string
}

func newRowStep(outcomes []RowOutcome, byRow map[int]int, counts *Counts) *rowStep {
	return &rowStep{
		outcomes:  outcomes,
		byRow:     byRow,
		counts:    counts,
		aggregate: map[string]*accumulator{},
	}
}

// apply runs one row through filter, convert and group accumulation. The
// outcome, the counters and the accumulator are updated in place; the error
// is a conversion the contract refuses, never a business rejection.
func (s *rowStep) apply(row Row, contract Contract) error {
	index, ok := s.byRow[row.Row]
	if !ok {
		// The read dropped this row and already recorded why. Counting it
		// again here would double-count it.
		return nil
	}
	kept, undecided, code := filter(row, contract.Filter)
	if undecided {
		s.outcomes[index].Status = OutcomeUndecided
		s.outcomes[index].Codes = unique(append(s.outcomes[index].Codes, code))
		s.counts.Undecided++
		return nil
	}
	if !kept {
		s.outcomes[index].Status = OutcomeFiltered
		s.counts.Filtered++
		return nil
	}
	quantity, amount, err := convert(row, contract.Convert)
	if err != nil {
		return err
	}
	if quantity == nil || amount == nil {
		// A NULL at the arithmetic input is undecided, not a zero (N-01).
		s.outcomes[index].Status = OutcomeUndecided
		s.outcomes[index].Codes = unique(append(s.outcomes[index].Codes, "conversion-input-absent"))
		s.counts.Undecided++
		return nil
	}
	key := row.Cell(contract.Aggregate.GroupAttribute)
	if !key.Present {
		s.outcomes[index].Status = OutcomeUndecided
		s.outcomes[index].Codes = unique(append(s.outcomes[index].Codes, "group-key-absent"))
		s.counts.Undecided++
		return nil
	}
	accumulatorFor, exists := s.aggregate[key.Raw]
	if !exists {
		accumulatorFor = &accumulator{amount: new(big.Rat)}
		s.aggregate[key.Raw] = accumulatorFor
		s.ordered = append(s.ordered, key.Raw)
	}
	mergedQuantity, ok := addQuantity(accumulatorFor.quantity, *quantity)
	if !ok {
		// The per-row check bounds one row's quantity; the group total is a
		// different value and can exceed int64 even when every row fits. A
		// wrapped total would be published as if it were the sum, so the run
		// refuses instead (N-08: an arithmetically wrong total is not a total).
		return &ErrUnsupported{
			What:   "quantity-total",
			Detail: "the total quantity for group " + key.Raw + " does not fit in int64",
		}
	}
	accumulatorFor.quantity = mergedQuantity
	accumulatorFor.amount.Add(accumulatorFor.amount, amount)
	s.counts.Accepted++
	return nil
}

// addQuantity adds one row's quantity to the group total without wrapping. The
// caller refuses the run rather than publishing a wrapped total.
func addQuantity(total, add int64) (int64, bool) {
	if add > 0 && total > math.MaxInt64-add {
		return 0, false
	}
	if add < 0 && total < math.MinInt64-add {
		return 0, false
	}
	return total + add, true
}

// renderGroups writes the accumulated state out at the contract's scale. The
// rounding happens here, once, after all rows a run (or a merge) accounted
// for — never per row and never per chunk.
func (s *rowStep) renderGroups(contract Contract) []Group {
	groups := make([]Group, 0, len(s.ordered))
	for _, key := range s.ordered {
		accumulatorFor := s.aggregate[key]
		groups = append(groups, Group{
			Key:       key,
			Quantity:  accumulatorFor.quantity,
			AmountJPY: renderDecimal(accumulatorFor.amount, contract.Convert.Scale),
		})
	}
	return groups
}

type accumulator struct {
	quantity int64
	amount   *big.Rat
}

// filter keeps a row when the attribute has the declared value. An absent
// attribute is undecided under three-valued logic: it is not excluded as if the
// Filter were false.
func filter(row Row, spec Filter) (kept, undecided bool, code string) {
	cell := row.Cell(spec.Attribute)
	if !cell.Present {
		return false, true, "filter-input-absent:" + spec.Attribute
	}
	return cell.Raw == spec.Value, false, ""
}

// convert computes quantity and the JPY amount for one row. It returns nil
// values (and no error) for an absent input, and an error for a value the
// contract cannot convert. The product order is
// quantity × unit_price × rate, all exact.
func convert(row Row, spec Convert) (*int64, *big.Rat, error) {
	quantityCell := row.Cell(spec.QuantityAttribute)
	amountCell := row.Cell(spec.AmountAttribute)
	currencyCell := row.Cell(spec.CurrencyAttribute)
	if !quantityCell.Present || !amountCell.Present || !currencyCell.Present {
		return nil, nil, nil
	}
	quantity, ok := new(big.Int).SetString(quantityCell.Raw, 10)
	if !ok {
		return nil, nil, &ErrUnsupported{What: "quantity", Detail: "not an integer: " + quantityCell.Raw}
	}
	unitPrice, ok := parseDecimal(amountCell.Raw)
	if !ok {
		return nil, nil, &ErrUnsupported{What: "unit-price", Detail: "not a decimal: " + amountCell.Raw}
	}
	rate, rateErr := spec.Rates.RateFor(currencyCell.Raw)
	if rateErr != nil {
		// An undeclared currency, or a currency with no rate in this run's
		// business period, is refused; it is never converted at zero (N-01).
		return nil, nil, rateErr
	}
	value := new(big.Rat).Mul(unitPrice, rate)
	value.Mul(value, new(big.Rat).SetInt(quantity))
	if !quantity.IsInt64() {
		return nil, nil, &ErrUnsupported{What: "quantity", Detail: "does not fit an int64: " + quantityCell.Raw}
	}
	quantityValue := quantity.Int64()
	return &quantityValue, value, nil
}

// parseDecimal reads a decimal written as digits with an optional minus sign and
// fraction, using big.Rat so no binary floating point is involved.
func parseDecimal(text string) (*big.Rat, bool) {
	if !isDecimal(text) {
		return nil, false
	}
	value, ok := new(big.Rat).SetString(text)
	if !ok {
		return nil, false
	}
	return value, true
}

// renderDecimal writes a rational at a fixed scale, rounding half away from zero
// once, at the end. No intermediate rounding happens in convert or aggregate.
func renderDecimal(value *big.Rat, scale int) string {
	if scale < 0 {
		scale = 0
	}
	scaleFactor := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(scale)), nil)
	scaled := new(big.Rat).Mul(value, new(big.Rat).SetInt(scaleFactor))
	return formatRounded(scaled, scale)
}

// RenderDecimal is renderDecimal under an exported name: the one rounding the
// contract performs, exposed so a test outside the package states its
// expected renders through the same function the groups use.
func RenderDecimal(value *big.Rat, scale int) string {
	return renderDecimal(value, scale)
}

// formatRounded rounds half away from zero and writes the digits with the
// decimal point inserted at scale.
func formatRounded(scaled *big.Rat, scale int) string {
	quotient, remainder := new(big.Int).QuoRem(scaled.Num(), scaled.Denom(), new(big.Int))
	// remainder has the sign of the numerator; compare twice the remainder
	// with the denominator to round half away from zero.
	twice := new(big.Int).Abs(remainder)
	twice.Mul(twice, big.NewInt(2))
	if twice.Cmp(scaled.Denom()) >= 0 {
		if scaled.Sign() < 0 {
			quotient.Sub(quotient, big.NewInt(1))
		} else {
			quotient.Add(quotient, big.NewInt(1))
		}
	}
	return insertDecimalPoint(quotient.String(), scale)
}

// insertDecimalPoint renders an integer scaled by 10^scale as a decimal string.
func insertDecimalPoint(digits string, scale int) string {
	negative := false
	if len(digits) > 0 && digits[0] == '-' {
		negative = true
		digits = digits[1:]
	}
	if scale == 0 {
		if negative {
			return "-" + digits
		}
		return digits
	}
	for len(digits) <= scale {
		digits = "0" + digits
	}
	whole := digits[:len(digits)-scale]
	fraction := digits[len(digits)-scale:]
	out := whole + "." + fraction
	if negative {
		out = "-" + out
	}
	return out
}
