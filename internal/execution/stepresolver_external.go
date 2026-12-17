package execution

import (
	"context"
	"fmt"

	"tei/internal/core"
	"tei/internal/externalcall"
)

// ExternalLookupAnswer is one bounded inquiry's answer: the outcome word the
// external call boundary already records, plus the receiver's answer identity
// (the key that was asked about) so a caller can tie the answer to the attempt
// it concerns.
//
// The answer deliberately carries no business value. A lookup observes that the
// receiver has (or has not) a record under an identity; what the record *means*
// is the owner's undecided question (U15), and this seam does not answer it.
type ExternalLookupAnswer struct {
	// Key is the identity the inquiry asked about.
	Key string
	// Outcome is one of externalcall.OutcomeLookupObserved,
	// externalcall.OutcomeLookupNotFound or externalcall.OutcomeLookupError.
	Outcome string
	// Detail is the boundary's own words when the inquiry could not tell.
	Detail string
}

// ExternalLookup performs one result inquiry for an earlier attempt's identity.
// It is a seam, so the caller supplies the mechanism (the external call
// boundary with a caller-chosen binding, a receipt store, an operator's reading)
// exactly as it supplies the command lifecycle for the other resolver.
//
// The returned error is a lookup failure the resolver cannot classify; the
// answer's Outcome covers the classified outcomes. A caller that has nothing to
// ask about returns an error rather than a fabricated "not found": "we could not
// ask" must not read as "nothing was sent".
type ExternalLookup interface {
	Lookup(ctx context.Context, key string) (ExternalLookupAnswer, error)
}

// ExternalLookupKeyFor names the identity an earlier attempt sent under. A run
// plan names capabilities; the external boundary records attempts under the
// caller's idempotency key. The mapping is the caller's business, so this
// package does not invent one.
type ExternalLookupKeyFor func(operation core.CanonicalID) string

// ExternalEffectDecision answers what an observed inquiry means for the earlier
// attempt's effect. It is the caller's decision because the projection that
// names the vocabulary (DelegationLookup) explicitly leaves this undecided
// (U15): a lookup's state, digest and conformance are not the business answer.
//
// A nil decision is not "applied by default". It means the caller has not
// decided, and the resolver says so instead of reading the observation as a
// completed effect.
type ExternalEffectDecision func(ctx context.Context, operation core.CanonicalID, answer ExternalLookupAnswer) (Resolution, error)

// ResolveFromExternalLookup builds a StepResolver over the external call
// boundary's existing three lookup outcomes.
//
// The mapping is the whole point and it is deliberately asymmetric:
//
//   - `lookup-not-found`: nothing was sent under the identity that was asked
//     about. There is no effect to duplicate, so the step may run again.
//   - `lookup-error`: the inquiry could not tell. The answer is an error, and
//     the run blocks with the boundary's own words; an error here is not a
//     permission to run.
//   - `lookup-observed`: the receiver answered, and that is all this package can
//     say. Whether the answer means the effect landed is the caller's decision
//     (ExternalEffectDecision). Without a decision the resolver returns an error
//     naming that gap, so "observed" is never silently read as "applied".
//
// A decision that returns a word outside the closed set is an error: a resolver's
// typo must not read as a decision.
func ResolveFromExternalLookup(lookup ExternalLookup, keyFor ExternalLookupKeyFor, decide ExternalEffectDecision) StepResolver {
	return func(ctx context.Context, operation core.CanonicalID) (Resolution, error) {
		if ctx == nil {
			return "", fmt.Errorf("no context for the lookup of %s", operation)
		}
		if err := ctx.Err(); err != nil {
			return "", err
		}
		if lookup == nil {
			return "", fmt.Errorf("no external lookup is configured")
		}
		if keyFor == nil {
			return "", fmt.Errorf("operation %s has no external lookup identity", operation)
		}
		key := keyFor(operation)
		if key == "" {
			// Without an identity there is nothing to ask about, and answering
			// "not applied" would release a send on the strength of a key that
			// was never recorded.
			return "", fmt.Errorf("operation %s has no external lookup identity to ask about", operation)
		}
		answer, err := lookup.Lookup(ctx, key)
		if ctxErr := ctx.Err(); ctxErr != nil {
			return "", ctxErr
		}
		if err != nil {
			return "", fmt.Errorf("the lookup of %s failed: %v", key, err)
		}
		switch answer.Outcome {
		case externalcall.OutcomeLookupNotFound:
			return ResolutionNotApplied, nil
		case externalcall.OutcomeLookupError:
			detail := answer.Detail
			if detail == "" {
				detail = "the inquiry did not answer"
			}
			return "", fmt.Errorf("the lookup of %s could not tell: %s", key, detail)
		case externalcall.OutcomeLookupObserved:
			if decide == nil {
				return "", fmt.Errorf("the lookup of %s answered, but whether its answer means the effect landed is undecided; the caller supplies that decision", key)
			}
			resolution, err := decide(ctx, operation, answer)
			if err != nil {
				return "", err
			}
			if resolution != ResolutionApplied && resolution != ResolutionNotApplied {
				return "", fmt.Errorf("the caller's decision for %s returned %q, which is not one of the two answers", key, resolution)
			}
			return resolution, nil
		default:
			return "", fmt.Errorf("the lookup of %s answered with an unreadable outcome %q", key, answer.Outcome)
		}
	}
}
