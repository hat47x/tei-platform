package securityguard

import (
	"context"
	"strings"
	"testing"
	"time"

	"tei/internal/concern"
	"tei/internal/core"
	"tei/internal/failure"
	"tei/internal/security/legacyauth"
	"tei/internal/security/legacyauthorization"
	"tei/internal/semantic/capabilityinvoke"
)

const (
	authenticationCapability core.CanonicalID = "security.authenticate"
	authorizationCapability  core.CanonicalID = "security.authorize"
)

// stubAdapter is an existing capability adapter the guard delegates to.
type stubAdapter struct {
	calls          int
	result         capabilityinvoke.BusinessResult
	err            error
	seenCapability core.CanonicalID
	seenInput      any
}

func (s *stubAdapter) Invoke(_ context.Context, capability core.CanonicalID, input any) (capabilityinvoke.BusinessResult, error) {
	s.calls++
	s.seenCapability = capability
	s.seenInput = input
	return s.result, s.err
}

func allowedResult(capability core.CanonicalID, outcome core.LocalName) capabilityinvoke.BusinessResult {
	return capabilityinvoke.BusinessResult{Capability: capability, Mode: capabilityinvoke.ResultOutcome, Outcome: outcome}
}

func operation(reads map[string]string) concern.Operation {
	return concern.Operation{Name: "read/order_entry.recent_orders", Reads: reads}
}

func loginInput(op concern.Operation) (any, error) {
	return legacyauth.Input{LoginID: op.Reads["login"], Credential: op.Reads["credential"]}, nil
}

func TestAnAllowOutcomeLetsTheGuardPass(t *testing.T) {
	adapter := &stubAdapter{result: allowedResult(authenticationCapability, "authenticated")}
	guard := Authentication(adapter, authenticationCapability, "authenticated", loginInput)
	observation, err := guard.Handle(context.Background(), operation(map[string]string{"login": "legacy-order-editor", "credential": "editor-secret"}))
	if err != nil {
		t.Fatalf("Handle() error = %v, want nil", err)
	}
	if observation.Code != "authenticated" {
		t.Fatalf("observation code = %q, want authenticated", observation.Code)
	}
	if adapter.calls != 1 {
		t.Fatalf("the existing adapter ran %d times, want 1", adapter.calls)
	}
	if adapter.seenCapability != authenticationCapability {
		t.Fatalf("adapter saw capability %q", adapter.seenCapability)
	}
	input, ok := adapter.seenInput.(legacyauth.Input)
	if !ok || input.LoginID != "legacy-order-editor" {
		t.Fatalf("adapter input = %+v, want the projected legacy input", adapter.seenInput)
	}
}

func TestADeniedOutcomeIsABusinessRejectionWithTheAdaptersReason(t *testing.T) {
	adapter := &stubAdapter{
		result: capabilityinvoke.BusinessResult{
			Capability: authenticationCapability,
			Mode:       capabilityinvoke.ResultOutcome,
			Outcome:    "denied",
			Payload:    legacyauth.AuthenticationDenial{Reason: "credential_mismatch"},
		},
	}
	guard := Authentication(adapter, authenticationCapability, "authenticated", loginInput)
	guard.DenialReason = func(payload any) string {
		if denial, ok := payload.(legacyauth.AuthenticationDenial); ok {
			return denial.Reason
		}
		return ""
	}
	_, err := guard.Handle(context.Background(), operation(map[string]string{"login": "legacy-order-editor", "credential": "wrong"}))
	if err == nil {
		t.Fatal("Handle() error = nil, want the denial")
	}
	classified, ok := failure.AsFailure(err)
	if !ok {
		t.Fatalf("error %v implements no failure contract", err)
	}
	if classified.FailureCode() != "CONCERN_AUTHENTICATION_DENIED" {
		t.Fatalf("failure code = %q, want CONCERN_AUTHENTICATION_DENIED", classified.FailureCode())
	}
	if classified.Kind() != failure.BusinessRejection {
		t.Fatalf("failure kind = %q, want business rejection: a completed denial is not a technical failure", classified.Kind())
	}
	if !strings.Contains(err.Error(), "credential_mismatch") {
		t.Fatalf("failure message %q does not carry the adapter's reason", err.Error())
	}
}

func TestAnIncompleteJudgementIsATechnicalFailure(t *testing.T) {
	adapter := &stubAdapter{err: context.DeadlineExceeded}
	guard := Authentication(adapter, authenticationCapability, "authenticated", loginInput)
	_, err := guard.Handle(context.Background(), operation(nil))
	if err == nil {
		t.Fatal("Handle() error = nil, want a technical failure")
	}
	classified, ok := failure.AsFailure(err)
	if !ok {
		t.Fatalf("error %v implements no failure contract", err)
	}
	if classified.FailureCode() != "CONCERN_SECURITY_DECISION_FAILED" {
		t.Fatalf("failure code = %q, want CONCERN_SECURITY_DECISION_FAILED", classified.FailureCode())
	}
	if classified.Kind() != failure.TechnicalFailure {
		t.Fatalf("failure kind = %q, want technical failure", classified.Kind())
	}
}

func TestACapabilityMismatchIsATechnicalFailure(t *testing.T) {
	adapter := &stubAdapter{result: allowedResult(authorizationCapability, "allowed")}
	guard := Authentication(adapter, authenticationCapability, "authenticated", loginInput)
	_, err := guard.Handle(context.Background(), operation(nil))
	if err == nil {
		t.Fatal("Handle() error = nil, want a mismatch failure")
	}
	if classified, ok := failure.AsFailure(err); !ok || classified.FailureCode() != "CONCERN_SECURITY_CAPABILITY_MISMATCH" {
		t.Fatalf("failure = %v, want CONCERN_SECURITY_CAPABILITY_MISMATCH", err)
	}
}

func TestASingleOutputResultCannotBeReadAsADecision(t *testing.T) {
	adapter := &stubAdapter{result: capabilityinvoke.BusinessResult{Capability: authenticationCapability, Mode: capabilityinvoke.ResultOutput}}
	guard := Authentication(adapter, authenticationCapability, "authenticated", loginInput)
	_, err := guard.Handle(context.Background(), operation(nil))
	if err == nil {
		t.Fatal("Handle() error = nil, want a result-mode failure")
	}
	if classified, ok := failure.AsFailure(err); !ok || classified.FailureCode() != "CONCERN_SECURITY_RESULT_MODE_UNEXPECTED" {
		t.Fatalf("failure = %v, want CONCERN_SECURITY_RESULT_MODE_UNEXPECTED", err)
	}
}

func TestAMissingAdapterIsRefused(t *testing.T) {
	guard := Authentication(nil, authenticationCapability, "authenticated", loginInput)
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

func TestAnInputProjectionFailureIsRefused(t *testing.T) {
	adapter := &stubAdapter{result: allowedResult(authenticationCapability, "authenticated")}
	guard := Authentication(adapter, authenticationCapability, "authenticated", func(concern.Operation) (any, error) {
		return nil, context.Canceled
	})
	_, err := guard.Handle(context.Background(), operation(nil))
	if err == nil {
		t.Fatal("Handle() error = nil, want an input failure")
	}
	if classified, ok := failure.AsFailure(err); !ok || classified.FailureCode() != "CONCERN_SECURITY_INPUT_UNAVAILABLE" {
		t.Fatalf("failure = %v, want CONCERN_SECURITY_INPUT_UNAVAILABLE", err)
	}
	if adapter.calls != 0 {
		t.Fatalf("the adapter ran %d times after the input could not be projected, want 0", adapter.calls)
	}
}

func TestTheAuthorizationGuardUsesItsOwnDenialCode(t *testing.T) {
	adapter := &stubAdapter{
		result: capabilityinvoke.BusinessResult{
			Capability: authorizationCapability,
			Mode:       capabilityinvoke.ResultOutcome,
			Outcome:    "denied",
			Payload:    legacyauthorization.AuthorizationDenial{Reason: "not_authorized"},
		},
	}
	guard := Authorization(adapter, authorizationCapability, "allowed", nil)
	_, err := guard.Handle(context.Background(), operation(nil))
	if err == nil {
		t.Fatal("Handle() error = nil, want the denial")
	}
	if classified, ok := failure.AsFailure(err); !ok || classified.FailureCode() != "CONCERN_AUTHORIZATION_DENIED" {
		t.Fatalf("failure = %v, want CONCERN_AUTHORIZATION_DENIED", err)
	}
}

// --- integration with the existing legacy adapters ---

const (
	usersFixture = "../../../reference/legacy-auth/users.json"
	ruleFixture  = "../../../reference/legacy-auth/authorization.json"
)

type verifierFunc func(context.Context, string, string) (bool, error)

func (f verifierFunc) Verify(ctx context.Context, ref, presented string) (bool, error) {
	return f(ctx, ref, presented)
}

// referenceVerifier is a synthetic credential verifier for the reference
// fixtures: it maps the fixture's credential_ref to a known synthetic value. It
// is not a production credential check.
func referenceVerifier() verifierFunc {
	credentials := map[string]string{
		"credential-ref://legacy/order-editor":   "editor-secret",
		"credential-ref://legacy/order-viewer":   "viewer-secret",
		"credential-ref://legacy/order-locked":   "locked-secret",
		"credential-ref://legacy/order-disabled": "disabled-secret",
	}
	return func(_ context.Context, ref, presented string) (bool, error) {
		expected, known := credentials[ref]
		return known && expected == presented, nil
	}
}

func fixedNow() time.Time { return time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC) }

func loadAuthenticationAdapter(t *testing.T) legacyauth.Adapter {
	t.Helper()
	store, err := legacyauth.LoadFixtureStore(usersFixture)
	if err != nil {
		t.Fatalf("LoadFixtureStore() error = %v", err)
	}
	return legacyauth.Adapter{Store: store, Verifier: referenceVerifier(), Now: fixedNow}
}

func TestARealAuthenticationAdapterDecidesThroughTheGuard(t *testing.T) {
	adapter := loadAuthenticationAdapter(t)
	guard := Authentication(adapter, legacyauth.AuthenticationCapability, "authenticated", loginInput)
	reads := map[string]string{"login": "legacy-order-editor", "credential": "editor-secret"}
	observation, err := guard.Handle(context.Background(), operation(reads))
	if err != nil {
		t.Fatalf("Handle(correct credential) error = %v, want nil", err)
	}
	if observation.Code != "authenticated" {
		t.Fatalf("observation code = %q, want authenticated", observation.Code)
	}

	reads["credential"] = "wrong"
	_, err = guard.Handle(context.Background(), operation(reads))
	if err == nil {
		t.Fatal("Handle(wrong credential) error = nil, want the denial")
	}
	classified, ok := failure.AsFailure(err)
	if !ok {
		t.Fatalf("error %v implements no failure contract", err)
	}
	if classified.FailureCode() != "CONCERN_AUTHENTICATION_DENIED" || classified.Kind() != failure.BusinessRejection {
		t.Fatalf("failure = %q/%q, want a business denial", classified.FailureCode(), classified.Kind())
	}
}

func TestARealLockedAccountIsDeniedByTheExistingRule(t *testing.T) {
	adapter := loadAuthenticationAdapter(t)
	guard := Authentication(adapter, legacyauth.AuthenticationCapability, "authenticated", loginInput)
	guard.DenialReason = func(payload any) string {
		if denial, ok := payload.(legacyauth.AuthenticationDenial); ok {
			return denial.Reason
		}
		return ""
	}
	reads := map[string]string{"login": "legacy-order-locked", "credential": "locked-secret"}
	_, err := guard.Handle(context.Background(), operation(reads))
	if err == nil {
		t.Fatal("Handle() error = nil, want the locked-account denial")
	}
	// The adapter's own reason says why; the guard does not invent one.
	if !strings.Contains(err.Error(), "account_locked") {
		t.Fatalf("failure message %q does not carry the adapter's reason", err.Error())
	}
}

func TestARealAuthorizationAdapterDecidesThroughTheGuard(t *testing.T) {
	store, err := legacyauth.LoadFixtureStore(usersFixture)
	if err != nil {
		t.Fatalf("LoadFixtureStore() error = %v", err)
	}
	rule, err := legacyauthorization.LoadFixtureRule(ruleFixture)
	if err != nil {
		t.Fatalf("LoadFixtureRule() error = %v", err)
	}
	adapter := legacyauthorization.Adapter{Store: store, Rule: rule, Now: fixedNow}
	guard := Authorization(adapter, legacyauthorization.AuthorizationCapability, "allowed", func(op concern.Operation) (any, error) {
		return legacyauthorization.Input{
			SubjectID: op.Reads["subject"],
			Action:    op.Reads["action"],
			Resource:  op.Reads["resource"],
		}, nil
	})
	reads := map[string]string{
		"subject":  "subject-order-viewer",
		"action":   "browse",
		"resource": "order_entry.recent_orders",
	}
	if _, err := guard.Handle(context.Background(), operation(reads)); err != nil {
		t.Fatalf("Handle(viewer browse) error = %v, want allowed", err)
	}
	reads["action"] = "execute"
	reads["resource"] = "order_entry.submit_order"
	_, err = guard.Handle(context.Background(), operation(reads))
	if err == nil {
		t.Fatal("Handle(viewer execute) error = nil, want the authorization denial")
	}
	if classified, ok := failure.AsFailure(err); !ok || classified.FailureCode() != "CONCERN_AUTHORIZATION_DENIED" {
		t.Fatalf("failure = %v, want CONCERN_AUTHORIZATION_DENIED", err)
	}
}

// --- composition with the concern engine ---

func TestTheRealAuthenticationGuardRunsBeforeTheOperationInTheEngine(t *testing.T) {
	adapter := loadAuthenticationAdapter(t)
	guard := Authentication(adapter, legacyauth.AuthenticationCapability, "authenticated",
		func(op concern.Operation) (any, error) {
			return legacyauth.Input{LoginID: op.Reads["login"], Credential: op.Reads["credential"]}, nil
		})
	plan, err := concern.Resolve([]concern.Contribution{
		{
			ID:       "authentication",
			Kind:     concern.KindAuthentication,
			Join:     concern.JoinBeforeEffect,
			Role:     concern.RoleGuard,
			Order:    0,
			Required: true,
			Contract: "tei.concern/v1",
			Handler:  guard,
		},
	})
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	sink := &captureSink{}
	baseRuns := 0
	base := func(context.Context) (concern.Outcome, error) {
		baseRuns++
		return concern.Outcome{EffectApplied: false}, nil
	}

	engine := concern.Engine{Plan: plan, Sink: sink}
	_, runErr := engine.Run(context.Background(), operation(map[string]string{"login": "legacy-order-editor", "credential": "editor-secret"}), base)
	if runErr != nil {
		t.Fatalf("Run(correct credential) error = %v, want nil", runErr)
	}
	if baseRuns != 1 {
		t.Fatalf("the protected operation ran %d times, want 1", baseRuns)
	}
	if len(sink.records) != 1 || sink.records[0].Status != concern.StatusApplied {
		t.Fatalf("records = %+v, want one applied authentication record", sink.records)
	}

	baseRuns = 0
	_, runErr = engine.Run(context.Background(), operation(map[string]string{"login": "legacy-order-editor", "credential": "wrong"}), base)
	if runErr == nil {
		t.Fatal("Run(wrong credential) error = nil, want the denial")
	}
	if baseRuns != 0 {
		t.Fatalf("the protected operation ran %d times after a denied guard, want 0", baseRuns)
	}
	classified, ok := failure.AsFailure(runErr)
	if !ok || classified.FailureCode() != "CONCERN_GUARD_REFUSED" {
		t.Fatalf("engine failure = %v, want CONCERN_GUARD_REFUSED", runErr)
	}
	if len(sink.records) != 2 || sink.records[1].Status != concern.StatusRefused {
		t.Fatalf("records = %+v, want a refused authentication record", sink.records)
	}
}

// captureSink records the plan's records.
type captureSink struct{ records []concern.Record }

func (s *captureSink) Emit(_ context.Context, records []concern.Record) error {
	s.records = append(s.records, records...)
	return nil
}
