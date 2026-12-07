package webcomposition

import (
	"context"
	"errors"
)

// ConsumerOwnsRow is the smallest row-scope mechanic a B2C deployment needs:
// the consumer may read exactly the rows that record them as the owner, and no
// other rows. It is a *mechanic*, not a policy: the deployment decides which
// resource records carry the owner, and this type only compares the verified
// principal against the recorded owner.
//
// What this type does not do:
//
//   - It does not read a database. OwnerOf is the deployment's read path.
//   - It does not decide columns. #1656 keeps that Owner. A deployment that
//     also needs a column decision composes it after this mechanic returns.
//   - It does not authenticate. The Host verifies the session first.
//   - It does not become a business subject. The result carries the principal
//     only; #1656's row scope is a read filter, not a grant.
type ConsumerOwnsRow struct {
	// OwnerOf reports the application principal that owns the named resource
	// row. found=false means the resource does not record an owner; a store
	// failure is an execution error, never a denial.
	OwnerOf func(ctx context.Context, resource string) (ownerPrincipalID string, found bool, err error)
}

// ErrNoOwnerLookup is a construction defect: without the lookup this mechanic
// would have to invent ownership, which is exactly what row scope must not do.
var ErrNoOwnerLookup = errors.New("consumer row ownership requires an owner lookup")

// Decide reports whether the verified principal owns the named resource row.
// It is one honest row-scope answer for #1656's smallest slice: the consumer's
// own rows are readable, every other row is not, and the difference between
// "not owned" and "cannot tell" is kept.
func (m ConsumerOwnsRow) Decide(ctx context.Context, principal ConsumerPrincipal, resource string) (ConsumerScope, error) {
	if ctx == nil {
		return ConsumerScope{}, errors.New("no context is specified for a consumer row decision")
	}
	if m.OwnerOf == nil {
		return ConsumerScope{}, ErrNoOwnerLookup
	}
	if principal.PrincipalID == "" {
		return ConsumerScope{}, errors.New("no verified application principal was supplied")
	}
	if resource == "" {
		return ConsumerScope{}, errors.New("no resource row is named")
	}
	owner, found, err := m.OwnerOf(ctx, resource)
	if err != nil {
		return ConsumerScope{}, errors.New("the owner of the resource row could not be read")
	}
	if !found {
		// A resource that records no owner is not the consumer's. It is also
		// not evidence that the principal is wrong, so the answer stays a
		// denial with the same shape as every other not-owned row.
		return ConsumerScope{Rows: nil, Columns: nil}, nil
	}
	if owner != principal.PrincipalID {
		return ConsumerScope{Rows: nil, Columns: nil}, nil
	}
	return ConsumerScope{Rows: resource, Columns: nil}, nil
}

// OwnsRow exposes the decision without wrapping it in a scope, for callers
// that compose the row filter themselves.
func (m ConsumerOwnsRow) OwnsRow(ctx context.Context, principal ConsumerPrincipal, resource string) (bool, error) {
	scope, err := m.Decide(ctx, principal, resource)
	if err != nil {
		return false, err
	}
	return scope.Rows != nil, nil
}
