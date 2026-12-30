package execution

import (
	"context"
	"fmt"

	"tei/internal/core"
	"tei/internal/runlog"
)

// ResolveFromReceipts answers the "did the earlier attempt land?" question for a
// run plan whose steps write receipts into a durable lifecycle.
//
// The key is the one the writer used (ReceiptKeys), and the attempt is the one
// that actually sent the step, which the record carries per operation. Asking
// the latest attempt instead would be wrong whenever an attempt did nothing but
// look: that attempt wrote no receipt for the step it looked up, so the lookup
// would find nothing and release a step whose original send is still unknown.
//
// When the record cannot identify the sending attempt, or the supplied
// lifecycle has no matching receipt for it, the effect stays unresolved. The
// run journal and lifecycle are separate stores; an empty or different
// lifecycle is not evidence that a recorded unresolved effect did not land.
func ResolveFromReceipts(lookup LifecycleLookup, runKey string, last runlog.Record, found bool) StepResolver {
	return func(ctx context.Context, operation core.CanonicalID) (Resolution, error) {
		if lookup == nil {
			return "", fmt.Errorf("no durable lifecycle is configured")
		}
		if ctx == nil {
			return "", fmt.Errorf("no context for the lookup of %s", operation)
		}
		if err := ctx.Err(); err != nil {
			return "", err
		}
		if !found {
			// No record of this run exists, so nothing was dispatched under any
			// attempt of it. There is no effect to duplicate.
			return ResolutionNotApplied, nil
		}
		// The record names the attempt that actually sent. A record written
		// before the field existed cannot say which attempt sent, so the answer
		// is an error: asking the newest attempt would not be the sender, and a
		// clean "not applied" must never be invented from an unreadable identity.
		attempt := last.UnresolvedAttempts[string(operation)]
		if attempt <= 0 {
			return "", fmt.Errorf("the record of %s cannot say which attempt left the effect of %s unknown; a lookup of the newest attempt would not be the sender", runKey, operation)
		}
		resolve := ResolveFromLifecycle(lookup, ReceiptKeys(runKey, attempt))
		resolution, err := resolve(ctx, operation)
		if err != nil {
			return "", fmt.Errorf("look up %s in sending attempt %d: %w", operation, attempt, err)
		}
		return resolution, nil
	}
}
