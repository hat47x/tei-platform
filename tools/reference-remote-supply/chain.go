package remotesupply

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// ComposedSupplier answers from its OWN stock plus what an upstream supplier
// publishes. It is the recursive step of the coverage example: the supplier is
// itself a consumer of a public contract.
//
// Three boundaries make it honest:
//
//   - It publishes only its total. The upstream quantity, the upstream
//     supplier's name and its private stock never appear in its answer.
//   - It does not answer when its input is not usable. A stale or expired
//     upstream quotation, an identity mismatch or an upstream failure means
//     the composed answer is not assertable, so the supplier refuses rather
//     than publish a number it cannot back.
//   - A refusal is not a fallback. It never answers from its own stock alone
//     when the upstream leg failed, because that number would silently shrink
//     the published availability.

var (
	// ErrUpstreamUnavailable reports that the upstream leg did not return a
	// usable quotation. The supplier refuses instead of publishing a total
	// that rests on an unknown upstream value.
	ErrUpstreamUnavailable = errors.New("the upstream quotation is not usable")
	// ErrUpstreamStale reports an upstream answer older than the supplier's
	// own freshness limit.
	ErrUpstreamStale = errors.New("the upstream quotation is stale")
	// ErrUpstreamIdentity reports an upstream answer about another item, unit
	// or requested version.
	ErrUpstreamIdentity = errors.New("the upstream quotation is about another identity")
	// ErrUpstreamExpired reports an upstream quotation whose validity passed.
	ErrUpstreamExpired = errors.New("the upstream quotation expired")
)

// UpstreamQuotation is what the composed supplier reads from its upstream
// supplier's answer. It is the supplier's own reading of that answer, not a
// TEI declaration.
type UpstreamQuotation struct {
	Item         string
	Unit         string
	Version      string
	SupplierName string
	Quantity     int
	ValidUntil   time.Time
	ObservedAt   time.Time
}

// CompositionLimits are the composed supplier's own operational choices.
type CompositionLimits struct {
	Freshness time.Duration
}

// ComposeAnswer answers one inquiry from the supplier's own stock and an
// upstream quotation. The result states only the composed quantity and the
// supplier's own identity; the upstream identity is not disclosed.
//
// An expired, stale, mismatched or unavailable upstream quotation is refused:
// the caller sees a refusal, not a smaller number that looks like a real
// shortage.
func ComposeAnswer(ownStock int, ownIdentity SupplierIdentity, demandItem, demandUnit, demandVersion string,
	upstream UpstreamQuotation, upstreamOK bool, now time.Time, limits CompositionLimits) (int, error) {
	if !upstreamOK {
		return 0, fmt.Errorf("%w: the upstream leg returned no quotation", ErrUpstreamUnavailable)
	}
	if upstream.Item != demandItem || upstream.Unit != demandUnit || upstream.Version != demandVersion {
		return 0, fmt.Errorf("%w: upstream answered %q/%q/%q for a demand of %q/%q/%q",
			ErrUpstreamIdentity, upstream.Item, upstream.Unit, upstream.Version,
			demandItem, demandUnit, demandVersion)
	}
	if limits.Freshness > 0 {
		if upstream.ObservedAt.IsZero() {
			return 0, fmt.Errorf("%w: the upstream answer carries no observation time", ErrUpstreamStale)
		}
		if upstream.ObservedAt.After(now) {
			return 0, fmt.Errorf("%w: the upstream observation time is in the future", ErrUpstreamStale)
		}
		if now.Sub(upstream.ObservedAt) > limits.Freshness {
			return 0, fmt.Errorf("%w: observed %s ago, limit %s",
				ErrUpstreamStale, now.Sub(upstream.ObservedAt), limits.Freshness)
		}
	}
	if !upstream.ValidUntil.IsZero() && upstream.ValidUntil.Before(now) {
		return 0, fmt.Errorf("%w: it expired on %s", ErrUpstreamExpired, upstream.ValidUntil.Format(time.DateOnly))
	}
	if ownStock < 0 || upstream.Quantity < 0 {
		return 0, fmt.Errorf("%w: a quantity is negative", ErrShortageNegativeInput)
	}
	return ownStock + upstream.Quantity, nil
}

// ComposeInquiryKey is the composed supplier's own spelling of the upstream
// inquiry it makes for one downstream inquiry. It keeps the composition
// traceable without disclosing it to the downstream caller.
//
// The upstream supplier's name is part of the key because an inquiry identity
// is scoped by the business that issued it: two independent suppliers may both
// have an inquiry "Q-1", and treating those as one identity would send one
// supplier's question to the record another supplier keeps. The spelling stays
// the supplier's own — the downstream caller never sees it.
func ComposeInquiryKey(upstreamSupplier, downstreamKey string) string {
	return "UP-" + upstreamSupplier + "/" + downstreamKey
}

// ComposeObservation describes the composed supplier's own record of the
// upstream observation. It is what the supplier keeps, not what it publishes.
type ComposeObservation struct {
	DownstreamKey string
	UpstreamKey   string
	ObservedAt    time.Time
}

// AnswerComposed performs one composed answer end to end: it asks the upstream
// supplier through the caller-supplied function, records the observation and
// composes the answer. The upstream function returns the quotation, whether the
// leg delivered one, and when it was observed.
func AnswerComposed(ctx context.Context, upstreamSupplier, downstreamKey string, ownStock int, ownIdentity SupplierIdentity,
	demandItem, demandUnit, demandVersion string, upstreamFn func(context.Context, string) (UpstreamQuotation, bool),
	now time.Time, limits CompositionLimits) (int, ComposeObservation, error) {
	upstreamKey := ComposeInquiryKey(upstreamSupplier, downstreamKey)
	quotation, ok := upstreamFn(ctx, upstreamKey)
	observation := ComposeObservation{
		DownstreamKey: downstreamKey,
		UpstreamKey:   upstreamKey,
		ObservedAt:    quotation.ObservedAt,
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return 0, observation, ctxErr
	}
	quantity, err := ComposeAnswer(ownStock, ownIdentity, demandItem, demandUnit, demandVersion,
		quotation, ok, now, limits)
	if err != nil {
		return 0, observation, err
	}
	return quantity, observation, nil
}
