package webcomposition

import (
	"context"
	"errors"
	"net/http"
)

// ConsumerHandler is the B2C read path as one real HTTP handler:
//
//	ID token → verified Principal → identity link → Owner scope → read
//
// It exists so the B2C route is a chain a caller cannot reorder. The token is
// verified before any link is read; the link decides whether this is a
// principal-only consumer at all; the Owner decides what rows and columns that
// consumer may read. Each step refuses the whole request rather than passing a
// partial identity forward.
//
// What this handler deliberately does NOT do:
//
//   - It does not authenticate beyond the token. Cookies and CSRF are #1043's
//     owner and are not wired here.
//   - It does not decide rows or columns. That is #1656's owner, reached through
//     OwnerScope.
//   - It does not create a session. The token is verified per request, so there
//     is no server-side session state to invalidate.
//   - It does not serve a business-subject identity. That is the B2B path; a
//     consumer route that accepted one would grant business authority.
//
// A refusal is one status with no reason detail, so the response does not become
// an oracle for which check failed. The audit record carries the classification
// for operators instead.
type ConsumerHandler struct {
	// Verifier authenticates the request and yields the application principal.
	Verifier TokenSessionVerifier
	// Route resolves the consumer link and asks the Owner for a scope.
	Route ConsumerRoute
	// OwnerScope is the Owner's row and column decision. A nil value refuses
	// every request: this handler does not invent a scope.
	OwnerScope func(context.Context, ConsumerPrincipal) (ConsumerScope, error)
	// Body writes the allowed response. A nil value refuses every request: this
	// handler does not invent a response shape for the Owner.
	Body func(w http.ResponseWriter, principal ConsumerPrincipal, scope ConsumerScope) error
	// Audit records one attempt. It must not receive the token.
	Audit func(ConsumerAuditRecord)
}

// ConsumerAuditRecord is one attempt at a consumer read.
// It carries classifications, not identity values that could leak.
type ConsumerAuditRecord struct {
	// Stage is "completed", "rejected" or "error".
	Stage string
	// Reason is a short classification for operators. It never reaches the
	// response body.
	Reason string
}

// ServeHTTP runs one consumer read.
//
// An unauthenticated request and an authenticated request with no consumer link
// both get 403. Telling them apart would confirm to an attacker that a token is
// valid, which is exactly what the identity-link boundary refuses to disclose.
func (h ConsumerHandler) ServeHTTP(w http.ResponseWriter, request *http.Request) {
	stage := "rejected"
	reason := "unauthenticated"
	defer func() {
		if h.Audit != nil {
			h.Audit(ConsumerAuditRecord{Stage: stage, Reason: reason})
		}
	}()
	// A panic must not be reported as a completed read.
	defer func() {
		if recover() != nil {
			stage, reason = "error", "panic"
			http.Error(w, "internal error", http.StatusInternalServerError)
		}
	}()

	if h.Body == nil || h.OwnerScope == nil {
		stage, reason = "error", "handler is not fully configured"
		http.Error(w, "access denied", http.StatusForbidden)
		return
	}

	// Step 1: the token. Nothing downstream runs for an unverified request.
	principal, err := h.Verifier.VerifySession(request)
	if err != nil {
		stage, reason = "rejected", "token not verified"
		http.Error(w, "access denied", http.StatusForbidden)
		return
	}

	// Step 2: the link and the Owner's scope.
	result, err := h.Route.Read(request.Context(), ConsumerReadRequest{
		External: ExternalSubject{
			ProviderID: principal.ProviderID,
			Issuer:     principal.Issuer,
			Subject:    principal.Subject,
		},
		VerifiedPrincipalID: principal.PrincipalID,
		OwnerScope:          h.OwnerScope,
	})
	if err != nil {
		// A store defect or a scope defect is an operator problem, not a denial.
		// It still gets the same status: the response is not a diagnostic channel.
		stage, reason = "error", "consumer read could not be decided"
		http.Error(w, "access denied", http.StatusForbidden)
		return
	}
	if !result.Linked {
		stage, reason = "rejected", "no current consumer link"
		http.Error(w, "access denied", http.StatusForbidden)
		return
	}

	// Step 3: the Owner writes the response.
	if err := h.Body(w, result.Principal, result.Scope); err != nil {
		stage, reason = "error", "consumer body could not be written"
		return
	}
	stage, reason = "completed", "consumed"
}

var errConsumerHandlerNotConfigured = errors.New("consumer handler is not fully configured")

// Validate reports whether the handler has every dependency it needs. It is for
// composition-time checks, so a missing Owner or Body is found at startup rather
// than on the first request.
func (h ConsumerHandler) Validate() error {
	if h.Verifier.HeaderName == "" {
		return errors.New("consumer handler has no token header")
	}
	if h.Verifier.PrincipalID == nil {
		return errors.New("consumer handler has no principal mapping")
	}
	if h.Verifier.Now == nil {
		return errors.New("consumer handler has no clock")
	}
	if h.Route.Store == nil {
		return errors.New("consumer handler has no identity link store")
	}
	if h.Route.Now == nil {
		return errors.New("consumer handler has no route clock")
	}
	if h.OwnerScope == nil {
		return errConsumerHandlerNotConfigured
	}
	if h.Body == nil {
		return errConsumerHandlerNotConfigured
	}
	return nil
}
