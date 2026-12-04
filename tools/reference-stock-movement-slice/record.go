package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"tei/internal/security/effectcommit"
	"tei/internal/security/legacyauthorization"
)

// The operation this slice records. It is the stock ledger's own capability,
// taken from examples/stock-ledger/semantic/stock/stock.tei, not a new one.
const (
	sliceApplication = "stock_ledger"
	sliceCapability  = "stock.movement.record"
	sliceAction      = "create"
	sliceResource    = "stock.movement"
	sliceSubject     = "clerk-1"
)

// movement is the business payload of one recorded movement. Its field names
// are the Semantic attributes' local names, which is what the owner routine
// reads out of the payload.
type movement struct {
	MovementID  int64  `json:"movementId"`
	WarehouseID int64  `json:"warehouseId"`
	SKU         string `json:"sku"`
	Quantity    string `json:"quantity"`
	Direction   string `json:"direction"`
	MovedOn     string `json:"movedOn"`
	CountedOn   string `json:"countedOn"`
}

// recordRequest builds the effect-commit Request for one movement.
//
// The OperationID is derived from the movement's own identity, so a caller that
// re-sends the same movement reaches the same receipt instead of creating a
// second one. ExpectedVersion is the resource row's version, which the fixture
// starts at 0 and each applied movement advances by one.
func recordRequest(m movement, expectedVersion uint64) (effectcommit.Request, error) {
	payload, err := json.Marshal(m)
	if err != nil {
		return effectcommit.Request{}, err
	}
	return effectcommit.Request{
		Scope: effectcommit.Scope{
			Application: sliceApplication,
			Capability:  sliceCapability,
			Subject:     sliceSubject,
			Action:      sliceAction,
			Resource:    sliceResource,
		},
		OperationID:     fmt.Sprintf("stock-movement/%d", m.MovementID),
		ExpectedVersion: expectedVersion,
		Payload:         payload,
	}, nil
}

// grant is the authority the caller holds for this capability.
//
// The epochs are the VALUES the fixture installs in the authority row. They are
// supplied here because this slice drives the Runner directly; a real Host
// would read them from its authority store in the same transaction. The point
// of the slice is the write, not the store.
func grant() legacyauthorization.AuthorizationGrant {
	return legacyauthorization.AuthorizationGrant{
		SubjectID: sliceSubject,
		Action:    sliceAction,
		Resource:  sliceResource,
		Epochs: &legacyauthorization.AuthorityEpochs{
			Source:      fixtureSource,
			SubjectLink: 1,
			Membership:  1,
			Policy:      1,
		},
	}
}

const fixtureSource = "reference/fixture"

// record runs one movement through the formal Runner and maps the outcome onto
// the three axes.
//
// The axes are kept apart because a business refusal and a technical failure are
// different answers: a non-positive quantity is the business saying no, and a
// rolled-back transaction is the system saying it could not. Reporting both as
// "failed" would lose the distinction the run exists to make.
func record(ctx context.Context, runner effectcommit.Runner, m movement, expectedVersion uint64) outcome {
	out := outcome{Input: inputAccepted, MovementID: m.MovementID}
	req, err := recordRequest(m, expectedVersion)
	if err != nil {
		out.Execution = executionNotStarted
		out.Business = businessNotAttempted
		out.Message = "the movement payload could not be encoded"
		return out
	}
	result, err := runner.Execute(ctx, req, grant())
	if err != nil {
		// The boundary distinguishes a business denial from a technical fault.
		// A denial reached a business decision; a fault did not. Merging them
		// into one "failed" is the collapse this slice exists to avoid.
		if errors.Is(err, effectcommit.ErrBusinessDenied) {
			out.Execution = executionCompleted
			out.Business = businessRefused
			out.Message = "the owner routine refused the movement"
			return out
		}
		out.Execution = executionTechnicalFailure
		out.Business = businessNotAttempted
		out.Message = "the effect-commit boundary failed"
		return out
	}
	out.Execution = executionCompleted
	switch result.Status {
	case effectcommit.StatusCommitted:
		out.Business = businessRecorded
		out.ResourceVersion = result.Receipt.ResourceVersion
	case effectcommit.StatusReplayed:
		out.Business = businessRecorded
		out.Replayed = true
		out.ResourceVersion = result.Receipt.ResourceVersion
	case effectcommit.StatusDenied:
		out.Business = businessRefused
		out.Message = "the owner routine refused the movement"
	case effectcommit.StatusConflict:
		out.Business = businessRefused
		out.Message = "the movement identity or the resource version conflicts"
	default:
		out.Business = businessUndetermined
		out.Message = "the boundary returned an unrecognized status"
	}
	return out
}

// lookup asks the boundary what happened to one movement, without applying it.
// It is what a caller uses after an unknown outcome instead of re-sending.
//
// The movement is supplied, not just its id: the boundary finds the receipt by
// OperationID and then compares the stored request with the one given, so a
// lookup that sent a different payload would be answered with a conflict rather
// than the movement's own outcome.
func lookup(ctx context.Context, runner effectcommit.Runner, m movement, expectedVersion uint64) outcome {
	out := outcome{Input: inputAccepted, MovementID: m.MovementID}
	req, err := recordRequest(m, expectedVersion)
	if err != nil {
		out.Execution = executionNotStarted
		out.Business = businessNotAttempted
		return out
	}
	result, err := runner.Lookup(ctx, req, grant())
	if err != nil {
		out.Execution = executionTechnicalFailure
		out.Business = businessNotAttempted
		out.Message = "the receipt lookup failed"
		return out
	}
	out.Execution = executionCompleted
	switch result.Status {
	case effectcommit.StatusCommitted, effectcommit.StatusReplayed:
		out.Business = businessRecorded
		out.ResourceVersion = result.Receipt.ResourceVersion
	case effectcommit.StatusNotRecorded:
		out.Business = businessNotRecorded
	default:
		out.Business = businessUndetermined
	}
	return out
}
