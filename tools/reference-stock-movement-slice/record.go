package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"tei/internal/core"
	"tei/internal/driver"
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
	// ReservationID names the hold this outbound movement ships, when the
	// shipment consumes a placed reservation. Zero means the movement carries
	// no hold (arrivals, and shipments that ship unreserved stock).
	ReservationID int64 `json:"reservationId,omitempty"`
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

// The stock-count constants. They are the stock ledger's own declaration: the
// capability it declares for recording a count, the action the capability
// performs, and the resource the effect changes. Keeping them next to the
// movement constants makes the two write paths comparable side by side.
const (
	countCapability = "stock.stock_count.record"
	countResource   = "stock.stock_count"
)

// stockCount is the business payload of one recorded count. Its field names are
// the Semantic attributes' local names, which is what the owner routine reads
// out of the payload.
type stockCount struct {
	StockCountID    int64  `json:"stockCountId"`
	WarehouseID     int64  `json:"warehouseId"`
	SKU             string `json:"sku"`
	CountedQuantity string `json:"countedQuantity"`
	CountedOn       string `json:"countedOn"`
}

// countRequest builds the effect-commit Request for one stock count.
//
// The OperationID is derived from the count's own identity, so a caller that
// re-sends the same count reaches the same receipt instead of recording it
// twice. The resource is the stock count's own resource, not the movement's:
// the two write paths stay apart, and the boundary's authority row is per
// resource.
func countRequest(c stockCount, expectedVersion uint64) (effectcommit.Request, error) {
	payload, err := json.Marshal(c)
	if err != nil {
		return effectcommit.Request{}, err
	}
	return effectcommit.Request{
		Scope: effectcommit.Scope{
			Application: sliceApplication,
			Capability:  countCapability,
			Subject:     sliceSubject,
			Action:      sliceAction,
			Resource:    countResource,
		},
		OperationID:     fmt.Sprintf("stock-count/%d", c.StockCountID),
		ExpectedVersion: expectedVersion,
		Payload:         payload,
	}, nil
}

// countGrant is the authority the caller holds for the stock-count capability.
// It is the same subject as the movement's grant, because the same clerk can
// both record movements and record counts; the boundary's authority row is per
// capability and resource, so the two grants are separate rows in the fixture.
func countGrant() legacyauthorization.AuthorizationGrant {
	return legacyauthorization.AuthorizationGrant{
		SubjectID: sliceSubject,
		Action:    sliceAction,
		Resource:  countResource,
		Epochs: &legacyauthorization.AuthorityEpochs{
			Source:      fixtureSource,
			SubjectLink: 1,
			Membership:  1,
			Policy:      1,
		},
	}
}

// recordCount runs one stock count through the formal Runner.
//
// Recording a count is recording what was measured. The on hand is not changed
// here: adjusting it to match the count is a separate decision the reader makes
// from the recorded facts, and the Workspace declares that adjustment through a
// separate capability (stock.stock_item.adjust_to_count) that the effect rule
// stock.stock_count.adjusts_on_hand names. A count of zero is a fact and is
// accepted; a negative count is not a measurement and is refused.
func recordCount(ctx context.Context, runner effectcommit.Runner, c stockCount, expectedVersion uint64) outcome {
	out := outcome{Input: inputAccepted, MovementID: c.StockCountID}
	req, err := countRequest(c, expectedVersion)
	if err != nil {
		out.Execution = executionTechnicalFailure
		out.Business = businessNotAttempted
		out.Message = "the count payload could not be encoded"
		return out
	}
	result, err := runner.Execute(ctx, req, countGrant())
	if err != nil {
		// A business denial reached a decision; a fault did not. Keeping them
		// apart is the reason the outcome has three axes.
		if errors.Is(err, effectcommit.ErrBusinessDenied) {
			out.Execution = executionCompleted
			out.Business = businessRefused
			out.Message = "the owner routine refused the count"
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
		out.Message = "the owner routine refused the count"
	case effectcommit.StatusConflict:
		out.Business = businessRefused
		out.Message = "the count identity or the resource version conflicts"
	default:
		out.Business = businessUndetermined
		out.Message = "the boundary returned an unrecognized status"
	}
	return out
}

// The reservation constants. Placing and releasing are two capabilities over
// ONE resource: the boundary's authority is per capability, the owner
// routine's apply function is per resource, and the payload's `kind` names the
// operation because the routine cannot see the capability.
const (
	reservePlaceCapability   = "stock.reservation.place"
	reserveReleaseCapability = "stock.reservation.release"
	reserveResource          = "stock.reservation"
)

// reservation is the business payload of one reservation write. `kind` names
// the operation ("place" or "release"); the rest is the reservation itself.
// Field names are the Semantic attributes' local names.
type reservation struct {
	Kind          string `json:"kind"`
	ReservationID int64  `json:"reservationId"`
	WarehouseID   int64  `json:"warehouseId"`
	SKU           string `json:"sku"`
	Quantity      string `json:"quantity"`
	OrderRef      string `json:"orderRef"`
}

// reservationRequest builds the effect-commit Request for one reservation
// write. The OperationID carries the kind so a place and a later release of
// the same reservation are different operations, not replays of one another.
func reservationRequest(r reservation, capability, action string, expectedVersion uint64) (effectcommit.Request, error) {
	payload, err := json.Marshal(r)
	if err != nil {
		return effectcommit.Request{}, err
	}
	return effectcommit.Request{
		Scope: effectcommit.Scope{
			Application: sliceApplication,
			Capability:  capability,
			Subject:     sliceSubject,
			Action:      action,
			Resource:    reserveResource,
		},
		OperationID:     fmt.Sprintf("stock-reservation/%s/%d", r.Kind, r.ReservationID),
		ExpectedVersion: expectedVersion,
		Payload:         payload,
	}, nil
}

// reservationGrant is the authority the caller holds for one of the
// reservation capabilities.
func reservationGrant(capability, action string) legacyauthorization.AuthorizationGrant {
	return legacyauthorization.AuthorizationGrant{
		SubjectID: sliceSubject,
		Action:    action,
		Resource:  reserveResource,
		Epochs: &legacyauthorization.AuthorityEpochs{
			Source:      fixtureSource,
			SubjectLink: 1,
			Membership:  1,
			Policy:      1,
		},
	}
}

// placeReservation runs one placement through the formal Runner.
//
// The owner routine decides placed or waiting from the stock that is free at
// the moment of the write, under the deployment's exclusion unit; the caller
// learns which by reading the reservation's state back afterwards. A conflict
// (another write took the resource version this request expected) is reported
// as the conflict outcome — the caller re-reads the version and re-submits.
func placeReservation(ctx context.Context, runner effectcommit.Runner, r reservation, expectedVersion uint64) outcome {
	out := outcome{Input: inputAccepted, MovementID: r.ReservationID}
	req, err := reservationRequest(r, reservePlaceCapability, "create", expectedVersion)
	if err != nil {
		out.Execution = executionTechnicalFailure
		out.Business = businessNotAttempted
		out.Message = "the reservation payload could not be encoded"
		return out
	}
	result, err := runner.Execute(ctx, req, reservationGrant(reservePlaceCapability, "create"))
	if err != nil {
		if errors.Is(err, effectcommit.ErrBusinessDenied) {
			out.Execution = executionCompleted
			out.Business = businessRefused
			out.Message = "the owner routine refused the placement"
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
		out.Message = "the owner routine refused the placement"
	case effectcommit.StatusConflict:
		out.Business = businessUndetermined
		out.Message = "the resource version moved under this request"
	default:
		out.Business = businessUndetermined
		out.Message = "the boundary returned an unrecognized status"
	}
	return out
}

// releaseReservation runs one release through the formal Runner. Releasing an
// unknown or already-cancelled reservation is a business refusal.
func releaseReservation(ctx context.Context, runner effectcommit.Runner, r reservation, expectedVersion uint64) outcome {
	out := outcome{Input: inputAccepted, MovementID: r.ReservationID}
	req, err := reservationRequest(r, reserveReleaseCapability, "update", expectedVersion)
	if err != nil {
		out.Execution = executionTechnicalFailure
		out.Business = businessNotAttempted
		out.Message = "the release payload could not be encoded"
		return out
	}
	result, err := runner.Execute(ctx, req, reservationGrant(reserveReleaseCapability, "update"))
	if err != nil {
		if errors.Is(err, effectcommit.ErrBusinessDenied) {
			out.Execution = executionCompleted
			out.Business = businessRefused
			out.Message = "the owner routine refused the release"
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
		out.Message = "the owner routine refused the release"
	case effectcommit.StatusConflict:
		out.Business = businessUndetermined
		out.Message = "the resource version moved under this request"
	default:
		out.Business = businessUndetermined
		out.Message = "the boundary returned an unrecognized status"
	}
	return out
}

// The projection constants. The after-commit effect rule
// stock.movement.projects_last_movement routes here after the movement's
// transaction has committed: the via-capability writes the movement's date
// into the stock row's projection column, through the SAME boundary, on its
// own resource.
const (
	projectCapability = "stock.stock_item.project_last_movement"
	projectResource   = "stock.stock_item"

	// The two after-commit holds are separate capabilities: each effect rule
	// names its own carrier, which is how the invoker (and every projection)
	// tells them apart. Both write the reservation resource.
	placeReorderCapability = "stock.reservation.place_reorder"
	placeSafetyCapability  = "stock.reservation.place_safety"
)

// projectionGrant is the authority the caller holds for the projection
// capability.
func projectionGrant() legacyauthorization.AuthorizationGrant {
	return legacyauthorization.AuthorizationGrant{
		SubjectID: sliceSubject,
		Action:    "update",
		Resource:  projectResource,
		Epochs: &legacyauthorization.AuthorityEpochs{
			Source:      fixtureSource,
			SubjectLink: 1,
			Membership:  1,
			Policy:      1,
		},
	}
}

// effectInvoker implements execution.Invoker for the after-commit and
// compensation effects: each capability it names is executed through the SAME
// effect-commit boundary, on its own resource, as one committed write outside
// the movement's transaction. An unknown capability is refused; a business
// denial or a version conflict surfaces as the error RunEffect records in the
// journal.
//
// The resource version is read from the boundary's objects table before each
// write: the caller that owns the authorization decision (here, the test-side
// adapter) supplies the version the write must see.
type effectInvoker struct {
	runner effectcommit.Runner
	pool   *pgxpool.Pool
	schema string
}

// versionFor reads one resource's current version through the pool.
func (i effectInvoker) versionFor(ctx context.Context, resource string) uint64 {
	var v int64
	if err := i.pool.QueryRow(ctx,
		"SELECT version FROM "+i.schema+".objects WHERE application=$1 AND resource=$2",
		sliceApplication, resource,
	).Scan(&v); err != nil {
		return 0
	}
	return uint64(v)
}

func (i effectInvoker) InvokeCapability(ctx context.Context, applicationID, capabilityID core.CanonicalID, _ driver.BindingAdapterResolver, input any) (driver.CapabilityInvocation, error) {
	m, ok := input.(movement)
	if !ok {
		return driver.CapabilityInvocation{}, fmt.Errorf("the effects take a movement payload, got %T", input)
	}

	switch capabilityID {
	case projectCapability:
		payload, err := json.Marshal(m)
		if err != nil {
			return driver.CapabilityInvocation{}, err
		}
		req := effectcommit.Request{
			Scope: effectcommit.Scope{
				Application: sliceApplication,
				Capability:  projectCapability,
				Subject:     sliceSubject,
				Action:      "update",
				Resource:    projectResource,
			},
			OperationID:     fmt.Sprintf("stock-projection/%d/%d", m.MovementID, m.WarehouseID),
			ExpectedVersion: i.versionFor(ctx, projectResource),
			Payload:         payload,
		}
		result, err := i.runner.Execute(ctx, req, projectionGrant())
		if err != nil {
			return driver.CapabilityInvocation{}, err
		}
		if result.Status != effectcommit.StatusCommitted && result.Status != effectcommit.StatusReplayed {
			return driver.CapabilityInvocation{}, fmt.Errorf("the projection write ended as %s", result.Status)
		}
		return driver.CapabilityInvocation{}, nil

	case placeReorderCapability, placeSafetyCapability, reserveReleaseCapability:
		// The reorder hold and the safety hold are TWO capabilities (each
		// after-commit rule names its own carrier), both writing the
		// reservation resource. The compensation releases the hold through
		// the release capability. The reservation ids are derived from the
		// movement's id so the paths are deterministic and the release can
		// name the hold the place created.
		kind := "place"
		action := "create"
		reservationID := 10000 + m.MovementID
		quantity := "25"
		if capabilityID == reserveReleaseCapability {
			kind = "release"
			action = "update"
			quantity = ""
		}
		if capabilityID == placeSafetyCapability {
			// The safety hold refuses itself: its quantity is zero, which
			// the owner routine refuses as invalid input, so the second
			// after-commit effect FAILS and the compensation runs.
			quantity = "0"
		}
		res := reservation{
			Kind:          kind,
			ReservationID: reservationID,
			WarehouseID:   m.WarehouseID,
			SKU:           m.SKU,
			Quantity:      quantity,
			OrderRef:      fmt.Sprintf("SO-M%d", m.MovementID),
		}
		payload, err := json.Marshal(res)
		if err != nil {
			return driver.CapabilityInvocation{}, err
		}
		req := effectcommit.Request{
			Scope: effectcommit.Scope{
				Application: sliceApplication,
				Capability:  string(capabilityID),
				Subject:     sliceSubject,
				Action:      action,
				Resource:    reserveResource,
			},
			OperationID:     fmt.Sprintf("stock-reservation/%s/%d", kind, reservationID),
			ExpectedVersion: i.versionFor(ctx, reserveResource),
			Payload:         payload,
		}
		result, err := i.runner.Execute(ctx, req, reservationGrant(string(capabilityID), action))
		if err != nil {
			return driver.CapabilityInvocation{}, err
		}
		if result.Status != effectcommit.StatusCommitted && result.Status != effectcommit.StatusReplayed {
			return driver.CapabilityInvocation{}, fmt.Errorf("the reservation write ended as %s", result.Status)
		}
		return driver.CapabilityInvocation{}, nil

	default:
		return driver.CapabilityInvocation{}, fmt.Errorf("no Command is bound to %s", capabilityID)
	}
}
