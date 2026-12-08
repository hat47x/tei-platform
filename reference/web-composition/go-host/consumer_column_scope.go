package webcomposition

import (
	"context"
	"errors"
)

// ConsumerColumnScope is the smallest column-scope mechanic a B2C deployment
// needs: the Owner decides which columns of one resource row the consumer may
// read, and this type only carries that decision alongside the row decision.
// It is a *mechanic*, not a policy: the deployment decides which columns
// exist and which of them are disclosable, and this type only hands the
// Owner's answer to the handler's Body.
//
// #1656's Owner keeps the column decision. This type exists so the decision
// has a place to land that the row mechanic cannot overwrite: the row
// mechanic answers "which rows", this type answers "which columns of that
// row", and neither can invent the other's answer.
//
// What this type does not do:
//
//   - It does not read a database. ColumnsOf is the deployment's read path.
//   - It does not authenticate. The Host verifies the session first.
//   - It does not decide rows. ConsumerOwnsRow keeps that mechanic.
//   - It does not disclose. Body decides what the reader sees (#2516).
type ConsumerColumnScope struct {
	// ColumnsOf reports the columns of one resource row that the verified
	// principal may read. found=false means the resource does not record a
	// column decision; a store failure is an execution error, never a denial.
	ColumnsOf func(ctx context.Context, principal ConsumerPrincipal, resource string) (columns []string, found bool, err error)
}

// ErrNoColumnLookup is a construction defect: without the lookup this
// mechanic would have to invent a column decision, which is exactly what
// column scope must not do.
var ErrNoColumnLookup = errors.New("consumer column scope requires a column lookup")

// DecideColumns reports the columns of the named resource row the verified
// principal may read. It composes after ConsumerOwnsRow.Decide: the row
// mechanic answers first, and this type only runs for a row the consumer
// owns. A row that is not owned gets no column decision, because the column
// decision for a row the consumer cannot read would be an invented grant.
//
// The returned columns are exactly what ColumnsOf reported. This type does
// not filter, sort, or de-duplicate them: the Owner's column decision is a
// copy, not a re-derivation.
func (m ConsumerColumnScope) DecideColumns(ctx context.Context, principal ConsumerPrincipal, resource string) ([]string, error) {
	if ctx == nil {
		return nil, errors.New("no context is specified for a consumer column decision")
	}
	if m.ColumnsOf == nil {
		return nil, ErrNoColumnLookup
	}
	if principal.PrincipalID == "" {
		return nil, errors.New("no verified application principal was supplied")
	}
	if resource == "" {
		return nil, errors.New("no resource row is named")
	}
	columns, found, err := m.ColumnsOf(ctx, principal, resource)
	if err != nil {
		return nil, errors.New("the column decision for the resource row could not be read")
	}
	if !found {
		// A resource that records no column decision discloses no columns.
		// This is the same reading as a row that records no owner: the
		// absence of a decision is not evidence that the principal is wrong.
		return nil, nil
	}
	return columns, nil
}
