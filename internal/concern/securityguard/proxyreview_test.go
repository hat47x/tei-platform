package securityguard

import (
	"context"
	"testing"

	"tei/internal/concern"
	"tei/internal/core"
	"tei/internal/failure"
	"tei/internal/semantic/capabilityinvoke"
)

// R3: the adapter is an execution boundary. When it fails, the failure may carry
// the shared contract's effect-unknown marker and lookup-first policy (a partial
// credential check, for example). A fixed technical/not-retryable classification
// would erase that and invite a resend that the caller must not make.
func TestR3AnAdapterFailureKeepsItsEffectUncertainty(t *testing.T) {
	adapter := &stubAdapter{err: &failure.PartialError{Code: "ADAPTER_PARTIAL", Message: "half applied"}}
	guard := Authentication(adapter, authenticationCapability, "authenticated", loginInput)
	_, err := guard.Handle(context.Background(), operation(nil))
	if err == nil {
		t.Fatal("Handle() error = nil, want the adapter failure")
	}
	classified, ok := failure.AsFailure(err)
	if !ok {
		t.Fatalf("error %v implements no failure contract", err)
	}
	if !classified.HasEffectUnknown() {
		t.Fatal("HasEffectUnknown = false, want true inherited from the adapter failure")
	}
	if classified.Retryable() != failure.LookupFirst {
		t.Fatalf("retry policy = %q, want %q", classified.Retryable(), failure.LookupFirst)
	}
	if classified.Kind() != failure.TechnicalFailure {
		t.Fatalf("failure kind = %q, want technical failure: an incomplete judgement is not a business refusal", classified.Kind())
	}
}

func TestR3AnAdapterFailureThatIsClassifiedStillKeepsLookupFirst(t *testing.T) {
	adapter := &stubAdapter{err: classifiedFailure{code: "ADAPTER_LOOKUP", kind: failure.TechnicalFailure, retry: failure.LookupFirst}}
	guard := Authentication(adapter, authenticationCapability, "authenticated", loginInput)
	_, err := guard.Handle(context.Background(), operation(nil))
	if err == nil {
		t.Fatal("Handle() error = nil, want the adapter failure")
	}
	classified, ok := failure.AsFailure(err)
	if !ok {
		t.Fatalf("error %v implements no failure contract", err)
	}
	if classified.Retryable() != failure.LookupFirst {
		t.Fatalf("retry policy = %q, want %q", classified.Retryable(), failure.LookupFirst)
	}
}

// classifiedFailure is a failure with a chosen classification.
type classifiedFailure struct {
	code  string
	kind  failure.Kind
	retry failure.RetryPolicy
}

func (f classifiedFailure) Error() string                  { return f.code + ": classified" }
func (f classifiedFailure) FailureCode() string            { return f.code }
func (f classifiedFailure) FailureMessage() string         { return "classified" }
func (f classifiedFailure) FailureCause() error            { return nil }
func (f classifiedFailure) Kind() failure.Kind             { return f.kind }
func (f classifiedFailure) Retryable() failure.RetryPolicy { return f.retry }
func (f classifiedFailure) HasEffectUnknown() bool         { return false }

var _ failure.Failure = classifiedFailure{}

// Ensure the package is exercised through the public capability identifiers.
var _ core.CanonicalID = authenticationCapability
var _ capabilityinvoke.ResultMode = capabilityinvoke.ResultOutcome
var _ = concern.KindAuthentication

func TestR4GuardRefusesATypedNilAdapter(t *testing.T) {
	var adapter *stubAdapter
	guard := Authentication(adapter, authenticationCapability, "authenticated", loginInput)
	_, err := guard.Handle(context.Background(), operation(nil))
	if err == nil {
		t.Fatal("Handle() error = nil, want an adapter refusal")
	}
	classified, ok := failure.AsFailure(err)
	if !ok {
		t.Fatalf("error %v implements no failure contract", err)
	}
	if classified.FailureCode() != "CONCERN_SECURITY_ADAPTER_UNAVAILABLE" {
		t.Fatalf("failure code = %q, want CONCERN_SECURITY_ADAPTER_UNAVAILABLE", classified.FailureCode())
	}
}
