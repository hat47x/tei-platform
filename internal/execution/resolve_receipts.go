package execution

import (
	"context"
	"fmt"

	"tei/internal/command"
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
// When the record cannot say which attempt sent (a record written before the
// field existed), the record's own attempt is used and the answer says so in an
// error rather than reading as a clean "not applied": an unreadable identity
// must not release work.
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
		commandID := ReceiptKeys(runKey, attempt)(operation)
		recorded, ok := lookup.Attempt(commandID)
		if !ok {
			// No receipt was written under the sending attempt's key, so
			// nothing was sent under it. That is different from "the sender is
			// unknown": the identity is exact and the receipt is absent.
			return ResolutionNotApplied, nil
		}
		switch recorded.Stage {
		case command.StageObserved:
			if recorded.Outcome == command.OutcomeCommitted {
				return ResolutionApplied, nil
			}
			return ResolutionNotApplied, nil
		default:
			// dispatched, unknown, or any stage this package cannot read: the
			// answer is that the lookup cannot tell, and the run blocks.
			return "", fmt.Errorf("the lifecycle cannot say whether the effect of %s landed in attempt %d", operation, attempt)
		}
	}
}
