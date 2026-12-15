package webcomposition

import (
	"context"
	"errors"
	"fmt"
	"time"

	"tei/internal/security/decidedbinding"
)

// ConsumerRoute is the read-only B2C path: a signed-in consumer reads their own
// resource, without an organisation Membership and without a business subject.
//
// B2C must not require an organisation. The B2B path in
// NewCanonicalActionAuthorizer resolves a link to a business subject and runs
// security.authorize for a Command. A consumer has neither, and inventing a
// business subject for one would grant business authority the person does not
// hold. This type exists so the B2C route is expressed as its own boundary
// instead of being forced through the B2B one.
//
// What this type guarantees:
//
//   - A consumer route only runs for a principal-only link. A business-subject
//     link is refused, because reaching a business subject from a consumer
//     route is exactly the confusion this boundary prevents.
//   - The verified application principal must be the one the link names. The
//     consumer reads their own data, not another consumer's.
//   - Absent, revoked and expired links are one indistinguishable denial, and
//     are not execution errors.
//
// What this type does not do, and must not be read as doing:
//
//   - It does not decide what a consumer may read. Row and column scope is
//     #1656's owner; disclosure is #2516's. The Owner callback decides that,
//     and this type only hands it a principal that was actually verified.
//   - It does not authenticate. The Host verifies the session before calling.
//   - It does not grant organisation access. A principal-only consumer has no
//     Membership, and this route does not create one.
type ConsumerRoute struct {
	// Store resolves the external identity to a link. It is the same Store the
	// B2B path uses.
	Store decidedbinding.LinkStore
	// Now is the clock used for link expiry. It is required.
	Now func() time.Time
}

// ConsumerReadRequest is one consumer read. OwnerScope is the Owner's decision
// about which rows and columns this principal may see; this boundary does not
// derive it.
type ConsumerReadRequest struct {
	// External is the identity the Host verified for this request.
	External ExternalSubject
	// VerifiedPrincipalID is the application principal the Host verified. The
	// link must name this principal.
	VerifiedPrincipalID string
	// OwnerScope is the Owner's read scope for this principal. A nil value is
	// refused: this boundary does not invent a default scope.
	OwnerScope func(context.Context, ConsumerPrincipal) (ConsumerScope, error)
}

// ConsumerPrincipal is the verified consumer identity handed to the Owner's
// scope callback. It deliberately carries no business subject.
type ConsumerPrincipal struct {
	ProviderID  string
	Issuer      string
	Subject     string
	PrincipalID string
}

// ConsumerScope is the Owner's answer for one consumer read. It is opaque here:
// this boundary does not interpret rows or columns.
type ConsumerScope struct {
	// Rows is the Owner's row selection. It is not derived from the request.
	Rows any
	// Columns is the Owner's column selection. It is not derived from the
	// request.
	Columns any
}

// ConsumerReadResult is the outcome of one consumer read.
type ConsumerReadResult struct {
	// Linked reports whether a current principal-only link resolved.
	Linked bool
	// Principal is the verified consumer identity. It carries no business
	// subject.
	Principal ConsumerPrincipal
	// Scope is the Owner's answer. It is only set when Linked is true.
	Scope ConsumerScope
}

// Read runs one consumer read.
//
// A business-subject link, a link for another principal, or no current link is
// a denial reported through Linked=false. Store failures and a missing Owner
// scope are execution errors, never denials: a directory outage must not read
// as "this consumer has no account".
func (r ConsumerRoute) Read(ctx context.Context, request ConsumerReadRequest) (ConsumerReadResult, error) {
	if ctx == nil {
		return ConsumerReadResult{}, errors.New("no context is specified for a consumer read")
	}
	if r.Store == nil {
		return ConsumerReadResult{}, errors.New("no identity link store is configured for the consumer route")
	}
	if r.Now == nil {
		return ConsumerReadResult{}, errors.New("no clock is configured for the consumer route")
	}
	if request.OwnerScope == nil {
		// Without the Owner's scope this boundary would have to invent one.
		return ConsumerReadResult{}, errors.New("no owner read scope is configured for the consumer route")
	}
	if request.VerifiedPrincipalID == "" {
		return ConsumerReadResult{}, errors.New("no verified application principal was supplied")
	}

	resolution, err := decidedbinding.ResolveLink(ctx, r.Store, decidedbinding.ExternalIdentity{
		ProviderID: request.External.ProviderID,
		Issuer:     request.External.Issuer,
		Subject:    request.External.Subject,
	}, r.Now)
	if err != nil {
		return ConsumerReadResult{}, fmt.Errorf("consumer identity link resolution failed: %w", err)
	}
	if !resolution.Linked() {
		return ConsumerReadResult{}, nil
	}
	link := resolution.Link

	// A consumer route must not reach a business subject. A business-subject
	// link means this identity belongs on the B2B path; running it here would
	// either grant business authority or silently drop it.
	if link.Scope != decidedbinding.ScopePrincipalOnly {
		return ConsumerReadResult{}, fmt.Errorf("consumer route received a %q link; consumer reads require a principal-only link", link.Scope)
	}
	// The consumer reads their own data.
	if link.PrincipalID != request.VerifiedPrincipalID {
		return ConsumerReadResult{}, errors.New("identity link does not match the verified application principal")
	}

	principal := ConsumerPrincipal{
		ProviderID:  link.ProviderID,
		Issuer:      link.Issuer,
		Subject:     link.Subject,
		PrincipalID: link.PrincipalID,
	}
	scope, err := request.OwnerScope(ctx, principal)
	if err != nil {
		return ConsumerReadResult{}, fmt.Errorf("owner read scope could not be decided: %w", err)
	}
	return ConsumerReadResult{Linked: true, Principal: principal, Scope: scope}, nil
}
