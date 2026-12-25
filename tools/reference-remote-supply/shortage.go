package remotesupply

import (
	"errors"
	"fmt"
)

// The shortage computation is a reference of the CALLER'S OWN business
// calculation. TEI guarantees how each input was read — a value, a NULL, or a
// not-fetched byte — through its typed read path; the arithmetic itself is not
// a shipped operator, so a buyer composes it in its own procedure. This file
// fixes that composition's discipline: a shortage that any input leaves
// unknown is undecidable, never zero, and an input spelled in another unit,
// item or requested version never enters the arithmetic at all.

var (
	// ErrShortageUndecidable reports that at least one input was not fetched
	// or carried no value, so the shortage cannot be decided. It is not a
	// zero shortage: treating unknown as zero would order too little.
	ErrShortageUndecidable = errors.New("shortage is undecidable: an input was not fetched")
	// ErrShortageNegativeInput reports a caller bug: demand, stock or receipt
	// quantities are not negative business values.
	ErrShortageNegativeInput = errors.New("shortage input is negative")
	// ErrQuotationExceedsShortage reports a quotation larger than the shortage
	// it answers. Ordering it would over-purchase; the caller decides what to
	// do — the reference refuses rather than clamping.
	ErrQuotationExceedsShortage = errors.New("quotation exceeds the shortage")
)

// ShortageInput carries the demand, on-hand stock and receipt quantities for
// one item, unit and requested version. A nil pointer means the value was not
// fetched or the source carries none — the caller cannot know which, and the
// shortage does not guess.
type ShortageInput struct {
	Demand  *int
	Stock   *int
	Receipt *int
}

// Shortage answers the final shortage after receipts: demand minus stock minus
// receipt, clamped at zero. Any unknown input makes the shortage undecidable:
// the reference never computes from a partial view.
func Shortage(in ShortageInput) (int, error) {
	for name, value := range map[string]*int{
		"demand": in.Demand, "stock": in.Stock, "receipt": in.Receipt,
	} {
		if value == nil {
			return 0, fmt.Errorf("%w: %s was not fetched", ErrShortageUndecidable, name)
		}
		if *value < 0 {
			return 0, fmt.Errorf("%w: %s is negative", ErrShortageNegativeInput, name)
		}
	}
	shortage := *in.Demand - *in.Stock - *in.Receipt
	if shortage < 0 {
		shortage = 0
	}
	return shortage, nil
}

// OrderRemainder answers what is left to order after one quotation covers part
// of a known shortage. The quotation must not exceed the shortage: a larger
// number would over-purchase, and the reference refuses rather than clamping.
func OrderRemainder(shortage, quoted *int) (int, error) {
	if shortage == nil || quoted == nil {
		return 0, fmt.Errorf("%w: the shortage or the quotation was not fetched", ErrShortageUndecidable)
	}
	if *shortage < 0 || *quoted < 0 {
		return 0, fmt.Errorf("%w: shortage or quotation is negative", ErrShortageNegativeInput)
	}
	if *quoted > *shortage {
		return 0, fmt.Errorf("%w: quotation %d exceeds shortage %d",
			ErrQuotationExceedsShortage, *quoted, *shortage)
	}
	return *shortage - *quoted, nil
}
