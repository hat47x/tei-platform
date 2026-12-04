package numberingprobe

import (
	"context"
	"fmt"
	"time"

	"tei/internal/failure"
	"tei/internal/numbering"
)

// Exhausted is the business refusal that no further number can be produced because
// the counter has reached the limit of its width.
//
// Treating a full counter as an ordinary failure hides it, and wrapping to 1
// reissues numbers that are already used. Here exhaustion is a business result with its own reason code, so a caller reports
// "the range is used up" rather than "the numbering subsystem failed", and wrapping
// is not offered at all.
type Exhausted struct {
	Rule    string
	Current int
	Limit   int
}

// FailureCode is the stable reason a caller branches on.
func (e *Exhausted) FailureCode() string { return "sequence-exhausted" }

// FailureMessage is the human-readable description.
func (e *Exhausted) FailureMessage() string {
	return fmt.Sprintf("numbering rule %q has no number left: the counter is at %d and the width holds %d", e.Rule, e.Current, e.Limit)
}

// FailureCause returns no cause: exhaustion is not caused by another error.
func (e *Exhausted) FailureCause() error { return nil }

// Error satisfies the error interface.
func (e *Exhausted) Error() string { return e.FailureCode() + ": " + e.FailureMessage() }

// Kind classifies the refusal as a business rejection: the request was valid and
// the numbering declaration refused it.
func (e *Exhausted) Kind() failure.Kind { return failure.BusinessRejection }

// Retryable forbids a blind retry: sending the same request again cannot free a
// number, so the caller has to change the request or the declaration.
func (e *Exhausted) Retryable() failure.RetryPolicy { return failure.NotRetryable }

// HasEffectUnknown reports that no counter change was applied when the refusal was
// produced.
func (e *Exhausted) HasEffectUnknown() bool { return false }

// PeriodKey is the key a restart compares: the part of the business date that
// decides when the counter goes back to its first value.
//
// The date is the business date the operation carries. Reading the clock here would
// make two numbers issued in one operation disagree when the operation crosses
// midnight, which is the defect that comparing against "the date of issuance"
// leaves open. ResetNever returns an empty key, which means the whole rule
// keeps one counter.
func PeriodKey(reset Reset, businessDate time.Time) (string, error) {
	switch reset {
	case ResetNever:
		return "", nil
	case ResetYearly:
		return businessDate.Format("2006"), nil
	case ResetMonthly:
		return businessDate.Format("2006-01"), nil
	case ResetDaily:
		return businessDate.Format("2006-01-02"), nil
	default:
		return "", fmt.Errorf("unsupported reset %q", reset)
	}
}

// StoreKey is the counter row a rule uses for one business date.
//
// The period is part of the row key rather than of the stored counter, so a restart
// needs no write and no comparison: a business date in a new period reads a row that
// does not exist yet and therefore starts at the first value. It also means a rule
// with a restart holds one row per period, which a design that wants a fixed row
// count has to see before choosing the restart.
func (c Contract) StoreKey(businessDate time.Time) (string, error) {
	period, err := PeriodKey(c.Reset, businessDate)
	if err != nil {
		return "", err
	}
	if period == "" {
		return c.Rule, nil
	}
	return c.Rule + "|" + period, nil
}

// DatePartText is the text the declared date part contributes to the number.
func DatePartText(part DatePart, businessDate time.Time) (string, error) {
	switch part {
	case DatePartNone:
		return "", nil
	case DatePartYear:
		return businessDate.Format("2006"), nil
	case DatePartMonth:
		return businessDate.Format("200601"), nil
	case DatePartDay:
		return businessDate.Format("20060102"), nil
	default:
		return "", fmt.Errorf("unsupported date part %q", part)
	}
}

// Next decides the next number of one rule for one business date.
//
// The date part is written from the given business date, not from a clock, so
// passing the same date twice produces the same date text. The counter is
// incremented under numbering.Contract's width and formatting rules. Exhaustion is
// returned as *Exhausted, which is a business rejection, and the state is returned
// unchanged so a caller that cannot use the number does not consume it.
//
// Next does not read the store. It therefore does not know whether the row belongs to
// the same period; StoreKey carries that, and the state passed in is the state of the
// row StoreKey names.
func (c Contract) Next(state numbering.State, businessDate time.Time) (string, numbering.State, error) {
	if err := validateCounter(c.Counter); err != nil {
		return "", state, fmt.Errorf("numbering rule %q: %w", c.Rule, err)
	}
	counter := state.Current + 1
	if counter > c.Counter.Limit() {
		return "", state, &Exhausted{Rule: c.Rule, Current: state.Current, Limit: c.Counter.Limit()}
	}
	counterText, err := c.Counter.Format(counter)
	if err != nil {
		return "", state, fmt.Errorf("format the counter for rule %q: %w", c.Rule, err)
	}
	dateText, err := DatePartText(c.DatePart, businessDate)
	if err != nil {
		return "", state, err
	}
	return c.Prefix + dateText + counterText, numbering.State{Current: counter}, nil
}

// Shape is the number's form for one business date, written with a placeholder for
// the counter, so a design review can compare its width against a storage
// declaration without issuing a number. The date part is written from the given date,
// under the same rule Next uses, so the shape and the issued number cannot disagree.
func (c Contract) Shape(businessDate time.Time) (string, error) {
	dateText, err := DatePartText(c.DatePart, businessDate)
	if err != nil {
		return "", err
	}
	return c.Prefix + dateText + fmt.Sprintf("<%d digits>", c.Counter.Digits), nil
}

// Prepared is everything a caller needs before it starts the business operation: the
// decided contract, the counter store, and the transaction rule the declaration
// requires.
type Prepared struct {
	Contract Contract
	Store    numbering.CounterStore
	// OwnTransaction states whether the counter must be advanced in a transaction
	// separate from the business operation. It is read from the contract, not chosen
	// by the caller, so the two cannot disagree.
	OwnTransaction    bool
	compensationProbe bool
}

// Prepare prepares issuance through the probe's independent counter store.
// A period-row selection describes a capability of the intended realization;
// this store cannot prove that it shares the caller's business transaction.
func Prepare(contract Contract, store numbering.CounterStore) (Prepared, error) {
	if contract.Gaps != GapsAllowed {
		return Prepared{}, fmt.Errorf("numbering rule %q: this store cannot issue with gaps %q; gaps: not-allowed requires the business transaction", contract.Rule, contract.Gaps)
	}
	return prepare(contract, store, false)
}

// PrepareCompensationProbe runs the historical write-back experiment for a
// no-gap declaration. It can leave a gap after a competing issuance.
func PrepareCompensationProbe(contract Contract, store numbering.CounterStore) (Prepared, error) {
	if contract.Gaps != GapsNotAllowed {
		return Prepared{}, fmt.Errorf("numbering rule %q: the compensation experiment needs gaps: not-allowed", contract.Rule)
	}
	return prepare(contract, store, true)
}

func prepare(contract Contract, store numbering.CounterStore, compensationProbe bool) (Prepared, error) {
	if contract.Realization == CounterSequence {
		return Prepared{}, fmt.Errorf("numbering rule %q: this probe cannot issue from a sequence", contract.Rule)
	}
	if store == nil {
		return Prepared{}, fmt.Errorf("numbering rule %q: no counter store is configured", contract.Rule)
	}
	if err := validateCounter(contract.Counter); err != nil {
		return Prepared{}, fmt.Errorf("numbering rule %q: %w", contract.Rule, err)
	}
	if _, err := DatePartText(contract.DatePart, time.Time{}); err != nil {
		return Prepared{}, fmt.Errorf("numbering rule %q: %w", contract.Rule, err)
	}
	return Prepared{Contract: contract, Store: store, OwnTransaction: contract.GapsRequiresOwnTransaction(), compensationProbe: compensationProbe}, nil
}

// Issue advances the counter by one and returns the number, under the transaction
// rule the declaration states.
//
// The counter advance happens here, before the caller's record write, in both modes.
// The difference the declaration makes is what happens when the caller cannot use the
// number:
//
//   - GapsAllowed: the caller finishes with Commit and lets the advanced counter stand.
//     A rolled back business operation then leaves one consumed number, which is the
//     gap the declaration says is acceptable.
//   - In the explicit compensation experiment the caller finishes with Commit or calls Release, and Release
//     writes the previous counter back. The write-back is refused when the counter
//     moved again after the issue, so it never overwrites another caller's number; in
//     that case the gap the declaration refused remains.
//
// The second mode is a compensation, not the same-transaction advance that the
// declaration's name suggests: the store this package uses cannot join a caller's
// transaction, so the counter is written before the business transaction begins and
// returned afterwards. A caller that must have the counter and the record decided by
// one commit needs a store that joins the transaction, which this package does not
// provide and does not claim.
func (p Prepared) Issue(ctx context.Context, businessDate time.Time) (*Issue, error) {
	if p.Contract.Gaps != GapsAllowed && !(p.Contract.Gaps == GapsNotAllowed && p.compensationProbe) {
		return nil, fmt.Errorf("numbering rule %q: issue requires the business transaction for gaps %q", p.Contract.Rule, p.Contract.Gaps)
	}
	if p.Contract.Realization == CounterSequence {
		return nil, fmt.Errorf("numbering rule %q: this probe cannot issue from a sequence", p.Contract.Rule)
	}
	key, err := p.Contract.StoreKey(businessDate)
	if err != nil {
		return nil, err
	}
	state, version, err := p.Store.Load(ctx, key)
	if err != nil {
		return nil, fmt.Errorf("load counter %q: %w", key, err)
	}
	number, next, err := p.Contract.Next(state, businessDate)
	if err != nil {
		return nil, err
	}
	if err := p.Store.Save(ctx, key, version, next); err != nil {
		return nil, fmt.Errorf("reserve number for %q: %w", key, err)
	}
	return &Issue{
		number:   number,
		key:      key,
		previous: state,
		store:    p.Store,
		version:  version + 1,
		rule:     p.Contract.Rule,
		ownTxn:   p.OwnTransaction,
	}, nil
}

// Issue is a number whose counter has already been advanced. The caller finishes it
// with Commit, or with Release when the declaration allows a gap to be closed again.
type Issue struct {
	number   string
	key      string
	previous numbering.State
	store    numbering.CounterStore
	version  int
	rule     string
	ownTxn   bool
	finished bool
}

// Number is the issued number.
func (i *Issue) Number() string { return i.number }

// Commit keeps the number consumed and finishes the issue.
func (i *Issue) Commit() error {
	if i.finished {
		return fmt.Errorf("numbering rule %q: the issue is already finished", i.rule)
	}
	i.finished = true
	return nil
}

// Release writes the previous counter back, so the caller that could not use the
// number does not leave a gap.
//
// The write-back refuses to overwrite a counter that moved on. The explicit
// compensation experiment uses this behavior to observe when a gap remains.
func (i *Issue) Release(ctx context.Context) error {
	if i.finished {
		return fmt.Errorf("numbering rule %q: the issue is already finished", i.rule)
	}
	if err := i.store.Save(ctx, i.key, i.version, i.previous); err != nil {
		return fmt.Errorf("release numbering issue for rule %q: %w", i.rule, err)
	}
	i.finished = true
	return nil
}
