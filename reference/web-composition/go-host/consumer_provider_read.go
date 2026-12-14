package webcomposition

import (
	"context"
	"errors"
)

// ConsumerProviderRead is the smallest read mechanic a B2C deployment needs to
// turn a row-scope decision into actual data: the deployment names the Provider
// read, and this type only runs it after the row mechanic names the row.
// It is a *mechanic*, not a policy: what the Provider returns and how it is
// shaped for disclosure are #1656/#2516 Owner decisions.
//
// The composition order is fixed. Read runs *after* the row mechanic names the
// resource and only for that resource. A deployment that reads first and
// scopes later would hand the consumer's input to the Provider as the read
// key — the exact move the fixed resource header exists to prevent. This type
// takes the resource from its argument, which the handler fills from the
// mechanic's decision, so the caller cannot order the read before the decision
// through this type.
//
// What this type does not do:
//
//   - It does not decide rows. ConsumerOwnsRow keeps that mechanic.
//   - It does not decide columns. ConsumerColumnScope composes after this.
//   - It does not disclose. Body decides what the reader sees (#2516).
//   - It does not authenticate. The Host verifies the session first.
type ConsumerProviderRead struct {
	// ReadRow reads the one resource row the row mechanic named. found=false
	// means the Provider no longer has the row; a store failure is an
	// execution error, never a denial.
	ReadRow func(ctx context.Context, resource string) (payload []byte, found bool, err error)
}

// ErrNoProviderRead is a construction defect: without the read this mechanic
// would have to invent data, which is exactly what a read path must not do.
var ErrNoProviderRead = errors.New("consumer provider read requires a read function")

// ReadNamedRow reads the one resource row, given the row mechanic's decision.
// The rowScope argument must be a decision from ConsumerOwnsRow.Decide for the
// same principal: a nil Rows value means no row was named, and no read runs.
// The returned payload is the Provider's answer for that row, copied as-is.
// This type does not filter, reshape, or parse it.
func (m ConsumerProviderRead) ReadNamedRow(ctx context.Context, rowScope ConsumerScope) ([]byte, error) {
	if ctx == nil {
		return nil, errors.New("no context is specified for a provider read")
	}
	if m.ReadRow == nil {
		return nil, ErrNoProviderRead
	}
	if rowScope.Rows == nil {
		return nil, errors.New("no row was named by the row-scope decision")
	}
	resource, ok := rowScope.Rows.(string)
	if !ok {
		return nil, errors.New("the row-scope decision does not name a single resource row")
	}
	payload, found, err := m.ReadRow(ctx, resource)
	if err != nil {
		return nil, errors.New("the resource row could not be read")
	}
	if !found {
		// The row mechanic named this row from a recorded owner, so a missing
		// row means the Provider's copy moved or was deleted after the decision.
		// That is not evidence about the principal; it is an absent answer.
		return nil, nil
	}
	return payload, nil
}
