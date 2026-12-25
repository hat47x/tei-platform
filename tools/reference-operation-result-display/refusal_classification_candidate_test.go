package operationresultdisplay

import (
	"errors"
	"testing"

	"tei/internal/command"
	"tei/internal/failure"
	"tei/internal/saveunit"
)

// candidateExecutorWrapper is the wrapper the Invoker currently puts around
// every executor failure other than expectedInputError. The wrapper keeps the
// cause visible to fromError; the outer ExecutionError's code and retry policy
// are the part that hides a business rejection from callers that read only the
// outer Failure.
func candidateExecutorWrapper(err error) error {
	return &command.ExecutionError{
		Code:          "COMMAND_EXECUTION_FAILED",
		Message:       err.Error(),
		Cause:         err,
		EffectUnknown: command.EffectMayBeUnknown(err),
	}
}

// candidateBusinessCode shows the display contract once a proven no-write
// refusal is normalised by the Invoker. It is deliberately test-local: this
// candidate does not change Invoker or SaveUnit classification or claim that
// the producer emits this code today.
func candidateBusinessCode(err error) error {
	return &command.ExecutionError{
		Code:    "COMMAND_BUSINESS_DENIED",
		Message: err.Error(),
		Cause:   err,
	}
}

func candidateMissingRowError() error {
	return &saveunit.SaveError{
		Code:    "SAVE_APPLY_FAILED",
		Message: "delete of sales.order_line order_line_id=3 matched no row",
		Cause: &saveunit.ReferenceFailure{
			Code:    saveunit.ReferenceRecordMissing,
			Message: "sales.order_line order_line_id=3 is not stored",
		},
	}
}

func candidateRestrictedDeleteError() error {
	return &saveunit.SaveError{
		Code: "SAVE_PG_WRITE_FAILED", Message: "delete stopped by restriction",
		Cause: errors.New("SQLSTATE 23503: foreign key constraint prevents delete"),
	}
}

func candidateDuplicateKeyError() error {
	return &saveunit.SaveError{
		Code: "SAVE_PG_KEY_NOT_UNIQUE", Message: "key matched two stored rows",
	}
}

// A refusal visible only inside the Invoker's catch-all does not establish that
// no write happened before the save failed. Only the producer's specific code
// (COMMAND_RESOURCE_CONFLICT or COMMAND_BUSINESS_DENIED) proves that.
func TestCandidateWrappedRefusalsAreNotProvenWhileSpecificCodesAre(t *testing.T) {
	conflict := &saveunit.ExpectedStateConflict{Data: "sales.order_line", Key: "order_line_id=3"}
	conflictView := mustClassify(t, Evidence{Error: candidateExecutorWrapper(conflict)})
	if conflictView.Category != CategoryFailed || conflictView.Write != WriteNotEstablished || conflictView.ResendAllowed {
		t.Fatalf("wrapped version conflict = %+v, want failed write not established", conflictView)
	}

	missingView := mustClassify(t, Evidence{Error: candidateExecutorWrapper(candidateMissingRowError())})
	if missingView.Category != CategoryFailed || missingView.Write != WriteNotEstablished || missingView.ResendAllowed {
		t.Fatalf("wrapped missing row = %+v, want failed write not established", missingView)
	}

	proven := mustClassify(t, Evidence{Error: &command.ExecutionError{
		Code: "COMMAND_RESOURCE_CONFLICT", Message: conflict.Error(), Cause: conflict,
	}})
	if proven.Category != CategoryKnownConflict || proven.Write != WriteNotAppliedConfirmed ||
		proven.ResendAllowed {
		t.Fatalf("proven conflict = %+v, want known-conflict and no resend", proven)
	}

	for _, tc := range []struct {
		name string
		err  error
	}{
		{"missing row", candidateMissingRowError()},
		{"restricted delete", candidateRestrictedDeleteError()},
		{"duplicate key", candidateDuplicateKeyError()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if command.EffectMayBeUnknown(tc.err) {
				t.Fatal("the test fixture must not be effect-unknown")
			}

			// The producer still wraps these as technical retryable failures.
			// Do not pin that as the desired end state; only ensure that the
			// current display cannot silently turn them into unknown or offer
			// a blind retry while the producer classification is being fixed.
			before := mustClassify(t, Evidence{Error: candidateExecutorWrapper(tc.err)})
			if before.Category == CategoryOutcomeUnknown || before.ResendAllowed {
				t.Fatalf("pre-normalisation display = %+v, must not claim unknown or allow resend", before)
			}

			normalised := mustClassify(t, Evidence{Error: candidateBusinessCode(tc.err)})
			if normalised.Category != CategoryKnownRejection || normalised.Write != WriteNotAppliedConfirmed ||
				normalised.Resend == ResendNow || normalised.ResendAllowed {
				t.Fatalf("normalised business denial = %+v, want known-rejection, no write, no resend", normalised)
			}
		})
	}
}

// #9367 rejects an unconnected detailGuard before saving. That is a
// configuration/connection technical failure with no write, not a business
// denial. Until the producer chooses its final code, the existing plain-error
// path reaches failed without an outcome claim or a retry. If the producer uses
// the existing UNDECLARED_COMMAND_EFFECT code, the generic display already
// gives the same technical, non-retryable failed view.
func TestCandidateUnconnectedDetailGuardIsTechnicalFailureWithoutResend(t *testing.T) {
	plain := candidateExecutorWrapper(errors.New("detailGuard digest has no wired input"))
	plainView := mustClassify(t, Evidence{Error: plain})
	if plainView.Category != CategoryFailed || plainView.Write != WriteNotEstablished || plainView.ResendAllowed {
		t.Fatalf("unconnected detailGuard through the current wrapper = %+v, want failed and no resend", plainView)
	}

	typed := &command.ExecutionError{Code: "UNDECLARED_COMMAND_EFFECT", Message: "detailGuard digest has no wired input"}
	typedView := mustClassify(t, Evidence{Error: typed})
	if typedView.Category != CategoryFailed || typedView.Write != WriteNotEstablished || typedView.ResendAllowed {
		t.Fatalf("detailGuard with existing typed technical code = %+v, want failed and no resend", typedView)
	}
}

// candidateLookupFirstOnly isolates the retry-policy axis from the effect flag.
// The normal LookupFirst failures in the repository also set HasEffectUnknown,
// so without this small test double a regression that checked the flag but not
// Retryable() would still appear covered.
type candidateLookupFirstOnly struct{}

func (*candidateLookupFirstOnly) Error() string                  { return "LOOKUP_ONLY: result must be looked up" }
func (*candidateLookupFirstOnly) FailureCode() string            { return "LOOKUP_ONLY" }
func (*candidateLookupFirstOnly) FailureMessage() string         { return "result must be looked up" }
func (*candidateLookupFirstOnly) FailureCause() error            { return nil }
func (*candidateLookupFirstOnly) Kind() failure.Kind             { return failure.TechnicalFailure }
func (*candidateLookupFirstOnly) Retryable() failure.RetryPolicy { return failure.LookupFirst }
func (*candidateLookupFirstOnly) HasEffectUnknown() bool         { return false }

// candidatePartialKindOnly isolates Kind()==PartialSuccess without setting the
// effect-unknown flag or the LookupFirst policy.
type candidatePartialKindOnly struct{}

func (*candidatePartialKindOnly) Error() string                  { return "PARTIAL_ONLY: only part was applied" }
func (*candidatePartialKindOnly) FailureCode() string            { return "PARTIAL_ONLY" }
func (*candidatePartialKindOnly) FailureMessage() string         { return "only part was applied" }
func (*candidatePartialKindOnly) FailureCause() error            { return nil }
func (*candidatePartialKindOnly) Kind() failure.Kind             { return failure.PartialSuccess }
func (*candidatePartialKindOnly) Retryable() failure.RetryPolicy { return failure.NotRetryable }
func (*candidatePartialKindOnly) HasEffectUnknown() bool         { return false }

// EffectUnknown and LookupFirst dominate a business code. PartialSuccess also
// dominates a technical failure. None of these may be flattened into a known
// rejection or into the ordinary failed view that looks settled on its face.
func TestCandidateUnknownAndPartialAxesDominateMoreSpecificLookingCauses(t *testing.T) {
	unknownSave := &saveunit.SaveError{
		Code: "SAVE_APPLY_FAILED", Message: "save result is not proven", EffectUnknown: true,
		Cause: candidateMissingRowError().(*saveunit.SaveError).Cause,
	}
	if !command.EffectMayBeUnknown(unknownSave) {
		t.Fatal("the effect-unknown fixture must be visible to the command boundary")
	}
	wrappedUnknown := candidateExecutorWrapper(unknownSave)
	if !command.EffectMayBeUnknown(wrappedUnknown) {
		t.Fatal("the wrapper lost the inner effect-unknown flag")
	}
	for _, tc := range []struct {
		name string
		err  error
	}{
		{"effect unknown under executor wrapper", wrappedUnknown},
		{"effect unknown beside business code", &command.ExecutionError{Code: "COMMAND_BUSINESS_DENIED", Message: "unproven", Cause: unknownSave, EffectUnknown: true}},
		{"LookupFirst under business code", &command.ExecutionError{Code: "COMMAND_BUSINESS_DENIED", Message: "lookup first", Cause: &candidateLookupFirstOnly{}}},
		{"PartialSuccess under technical wrapper", &command.ExecutionError{Code: "COMMAND_EXECUTION_FAILED", Message: "partial", Cause: &candidatePartialKindOnly{}}},
		{"real PartialError", &failure.PartialError{Code: "PROVIDER_PARTIAL", Message: "one row landed, one did not"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			view := mustClassify(t, Evidence{Error: tc.err})
			if view.Category != CategoryOutcomeUnknown || view.Write != WriteUnknown || view.ResendAllowed {
				t.Fatalf("dominant unknown = %+v, want outcome-unknown, unknown write, no resend", view)
			}
		})
	}
}

// The existing answer-code adapter is the generated screen's source of truth.
// These are display checks only: the caller does not change the Invoker or
// SaveUnit producer in this candidate. Raw storage codes are deliberately not
// added to the allow-list; they must wait for the producer-side contract.
func TestCandidateAnswerAdapterUsesOnlyEstablishedCodes(t *testing.T) {
	for _, tc := range []struct {
		name, code, conflict string
		wantCategory         Category
		wantWrite            WriteState
	}{
		{"business denial", "COMMAND_BUSINESS_DENIED", "", CategoryKnownRejection, WriteNotAppliedConfirmed},
		{"business denial beside conflict", "COMMAND_BUSINESS_DENIED", "row-version", CategoryOutcomeUnknown, WriteUnknown},
		{"typed technical effect-contract failure", "UNDECLARED_COMMAND_EFFECT", "", CategoryFailed, WriteNotEstablished},
		{"typed technical effect-contract failure beside conflict", "UNDECLARED_COMMAND_EFFECT", "row-version", CategoryFailed, WriteNotEstablished},
		{"raw storage missing row", "RECORD_MISSING", "", CategoryOutcomeUnknown, WriteUnknown},
		{"raw storage duplicate key", "SAVE_PG_KEY_NOT_UNIQUE", "", CategoryOutcomeUnknown, WriteUnknown},
		{"raw storage write failure", "SAVE_PG_WRITE_FAILED", "", CategoryOutcomeUnknown, WriteUnknown},
		{"existing execution failure", "COMMAND_EXECUTION_FAILED", "", CategoryFailed, WriteNotEstablished},
		{"existing timeout", "TIMEOUT", "", CategoryFailed, WriteNotEstablished},
		{"existing effect unknown", "COMMAND_EFFECT_UNKNOWN", "", CategoryOutcomeUnknown, WriteUnknown},
	} {
		t.Run(tc.name, func(t *testing.T) {
			view := mustClassify(t, DeclaredUpdateAnswerEvidence("rejected", tc.code, tc.conflict, ReadOutcome{}))
			if view.Category != tc.wantCategory || view.Write != tc.wantWrite || view.ResendAllowed {
				t.Fatalf("answer %q conflict %q = %+v, want %s %s, resend=false", tc.code, tc.conflict, view, tc.wantCategory, tc.wantWrite)
			}
		})
	}
}
