package remotesupply

import (
	"errors"
	"fmt"
	"path/filepath"
	"testing"

	"tei/internal/externalcall"
	"tei/internal/operations"
)

// The rerun decision rests on the receiver's not-found meaning "nothing was
// sent under this identity". The published contract declares no lookup
// retention or visibility, so that meaning is not a contract statement: a
// receiver that dropped the record after its retention window would answer the
// same 404 for a send it did accept.
//
// The consumer-side adapter therefore carries its own statement of what the
// receiver's not-found means, exactly as KeyDeclarationFor states what the
// idempotency header means. Without that statement the adapter does not treat a
// not-found as permission to resend — the product boundary alone cannot tell
// the two cases apart, and this reference records the gap instead of closing it.

// LookupAssurance is the consumer's own statement about the receiver's result
// inquiry. Basis is one of the values the key declaration uses, because the
// same evidence question applies: whose words is this?
type LookupAssurance struct {
	Basis  string
	Detail string
}

const (
	// LookupBasisDeclared means the published contract states that the
	// receiver keeps and reports results for the identities it accepted.
	LookupBasisDeclared = "declared-by-contract"
	// LookupBasisCallerAsserted means the receiver's retention and visibility
	// are the consumer's own assertion, not the contract's statement.
	LookupBasisCallerAsserted = "caller-asserted"
	// LookupBasisUnstated means no one has stated what the receiver's
	// not-found means. The adapter refuses to release a resend from it.
	LookupBasisUnstated = "unstated"
)

// lookupAssurance reads what the imported contract says about the result
// inquiry. The import carries no retention or visibility field, so a basis is
// never read from it: the caller states one or the answer is unstated.
func lookupAssurance(_ operations.ExternalContract, stated LookupAssurance) LookupAssurance {
	if stated.Basis == "" {
		return LookupAssurance{Basis: LookupBasisUnstated,
			Detail: "no one has stated what the receiver's not-found means for this identity"}
	}
	return stated
}

// allowsResend answers whether a recorded lookup outcome may release the same
// key for a resend. The rule is deliberately narrower than the product's
// CheckRerun: the product answers "the receiver reported not-found", and this
// adapter answers "the consumer has stated what that report means".
func allowsResend(assurance LookupAssurance, outcome string) error {
	if outcome != externalcall.OutcomeLookupNotFound {
		return fmt.Errorf("outcome %q is not a not-found; it does not release a resend", outcome)
	}
	switch assurance.Basis {
	case LookupBasisDeclared, LookupBasisCallerAsserted:
		return nil
	case LookupBasisUnstated:
		return fmt.Errorf("%w: %s", errLookupBasisUnstated, assurance.Detail)
	default:
		return fmt.Errorf("unreadable lookup basis %q", assurance.Basis)
	}
}

var errLookupBasisUnstated = errors.New("the basis for trusting the receiver's not-found is unstated")

// TestTheConsumerMustStateWhatNotFoundMeans pins the gap the boundary leaves:
// the same not-found observation releases a resend only when the consumer has
// stated whose words the not-found rests on. The imported contract cannot state
// it, so the statement is the consumer's.
func TestTheConsumerMustStateWhatNotFoundMeans(t *testing.T) {
	contract := publishedContract(t)
	unstated := lookupAssurance(contract, LookupAssurance{})
	if unstated.Basis != LookupBasisUnstated {
		t.Fatalf("basis = %q, want unstated", unstated.Basis)
	}
	// The consumer may rely on its own assertion or on the document's words.
	// Either way the basis is stated; silence is not a basis.
	for _, basis := range []string{LookupBasisCallerAsserted, LookupBasisDeclared} {
		assurance := lookupAssurance(contract, LookupAssurance{Basis: basis, Detail: "the receiver states its retention window"})
		if err := allowsResend(assurance, externalcall.OutcomeLookupNotFound); err != nil {
			t.Fatalf("%s: %v", basis, err)
		}
	}
	if err := allowsResend(unstated, externalcall.OutcomeLookupNotFound); !errors.Is(err, errLookupBasisUnstated) {
		t.Fatalf("an unstated not-found released a resend: %v", err)
	}
	// Observed and error outcomes never release a resend, whatever the basis.
	for _, outcome := range []string{externalcall.OutcomeLookupObserved, externalcall.OutcomeLookupError} {
		if err := allowsResend(lookupAssurance(contract, LookupAssurance{Basis: LookupBasisDeclared}), outcome); err == nil {
			t.Fatalf("outcome %q released a resend", outcome)
		}
	}
}

// TestARetentionDroppedRecordLooksExactlyLikeNothingWasSent runs the real
// boundary against a receiver whose record is gone before the inquiry: the
// product's rerun is released by the not-found, and the consumer adapter
// refuses it because nobody stated what the not-found rests on. Both readings
// of the same observation are visible here; neither is silently preferred.
func TestARetentionDroppedRecordLooksExactlyLikeNothingWasSent(t *testing.T) {
	const token = "fixture-retention-dropped"
	address, _ := startSupplyProcess(t, token, "drop-record-after-acceptance")
	binary := buildCLIBinary(t)
	dir := t.TempDir()
	journal := filepath.Join(dir, "journal.jsonl")
	base := []string{"external-call", "-document", publishedDisclosurePath(t),
		"-binding", writeBinding(t, dir, address), "-operation", "POST:/supply/answers",
		"-idempotency-key", "DROPPED-1", "-journal", journal}
	request := append(append([]string(nil), base...), "-input", "inquiry_id=DROPPED-1",
		"-input", "item_code=A-100", "-input", "requested_quantity=3")
	env := []string{callerCredentialEnv + "=" + token}
	sent, code := runExternalCall(t, binary, env, request...)
	if code != 0 || !sent.envelope.OK || sent.envelope.Result.Outcome != "transport-error" ||
		sent.envelope.Result.ExternalEffect != "unknown" {
		t.Fatalf("first send: code=%d result=%+v", code, sent.envelope.Result)
	}
	lookup, code := runExternalCall(t, binary, env, append(base, "-lookup")...)
	if code != 0 || !lookup.envelope.OK || lookup.envelope.Result.Outcome != externalcall.OutcomeLookupNotFound {
		t.Fatalf("lookup: code=%d result=%+v", code, lookup.envelope.Result)
	}

	// The product boundary's reading: the receiver reported not-found, and the
	// same key is released for a resend. The reference pins this reading.
	run, code := runExternalCall(t, binary, env, append(request, "-rerun")...)
	got := run.envelope.Result
	if code != 0 || !run.envelope.OK || got.Outcome != "accepted-pending" || got.Attempt.Replay != "same-key-previously-attempted" {
		t.Fatalf("rerun: code=%d result=%+v", code, got)
	}

	// The consumer adapter's reading: nobody stated what the not-found rests
	// on, so the adapter refuses to treat it as permission. The product's
	// release and the adapter's refusal are both real; the adapter is the one
	// that answers the business question.
	assurance := lookupAssurance(publishedContract(t), LookupAssurance{})
	if err := allowsResend(assurance, externalcall.OutcomeLookupNotFound); !errors.Is(err, errLookupBasisUnstated) {
		t.Fatalf("the consumer released a resend on an unstated basis: %v", err)
	}
	// With the basis stated, the same observation does release the resend.
	stated := lookupAssurance(publishedContract(t), LookupAssurance{
		Basis:  LookupBasisCallerAsserted,
		Detail: "the receiver keeps results for the identities it accepted",
	})
	if err := allowsResend(stated, externalcall.OutcomeLookupNotFound); err != nil {
		t.Fatalf("a stated basis did not release the resend: %v", err)
	}
}
