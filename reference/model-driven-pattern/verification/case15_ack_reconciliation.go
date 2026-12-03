package mdpverify

import (
	"context"
	"database/sql"
	"fmt"
)

// AckReconciliationSchemaVersion identifies the joined read of the local
// confirmed result and the receiver's acknowledgement.
const AckReconciliationSchemaVersion = "tei.mdp.ack-reconciliation/v0"

// AckState is what a single read can say about the two records together.
type AckState string

const (
	// AckNotRecorded: the local side has no receipt. Nothing was committed
	// locally, so there is nothing for a receiver to have accepted.
	AckNotRecorded AckState = "not-recorded"
	// AckPending: the local effect is committed, the receiver has not
	// acknowledged. The effect stands; the message may or may not have arrived.
	AckPending AckState = "pending"
	// AckObserved: the local effect is committed and the receiver acknowledged.
	// Both facts hold; neither is inferred from the other.
	AckObserved AckState = "observed"
	// AckOrphaned: the receiver acknowledged an operation the local side never
	// committed. The two sides disagree, and neither record may be trusted to
	// describe the other.
	AckOrphaned AckState = "orphaned"
)

// AckReconciliation is the joined answer. It carries both source facts so a reader
// can see that the join did not replace either of them.
type AckReconciliation struct {
	SchemaVersion string   `json:"schemaVersion"`
	OperationID   string   `json:"operationId"`
	State         AckState `json:"state"`
	// LocalReceipt is whether the local side has a confirmed-result record.
	LocalReceipt bool `json:"localReceipt"`
	// ReceiverAck names the receiver that acknowledged, when one did.
	ReceiverAck string `json:"receiverAck,omitempty"`
	// Reason explains the state in words, so a caller does not have to know the
	// vocabulary to read the answer.
	Reason string `json:"reason"`
}

// reconcileAck reads the local receipt and the receiver's acknowledgement for one
// operation and names which combination it found. It does not merge the two
// records: each is read from the side that owns it.
//
// This is the answer to "should the acknowledgement be bound to the confirmed
// record?". The records are not fused — the acknowledgement arrives later, on the
// receiver's side, and can be lost — but a single read can still say where they
// stand relative to each other, including the case where they disagree.
func reconcileAck(ctx context.Context, local, receiverDB *sql.DB, operationID string) (AckReconciliation, error) {
	out := AckReconciliation{
		SchemaVersion: AckReconciliationSchemaVersion,
		OperationID:   operationID,
	}
	if operationID == "" {
		return out, fmt.Errorf("reconcile needs an operation id")
	}
	receipt, err := receiptExists(ctx, local, operationID)
	if err != nil {
		return out, err
	}
	out.LocalReceipt = receipt
	receiver, acked, err := readAck(ctx, receiverDB, operationID)
	if err != nil {
		return out, err
	}
	if acked {
		out.ReceiverAck = receiver
	}
	switch {
	case receipt && acked:
		out.State = AckObserved
		out.Reason = "the local effect is committed and the receiver acknowledged it"
	case receipt && !acked:
		out.State = AckPending
		out.Reason = "the local effect is committed, but the receiver has not acknowledged; the effect stands and the arrival is unknown"
	case !receipt && acked:
		out.State = AckOrphaned
		out.Reason = "the receiver acknowledged an operation the local side never committed; the two records disagree"
	default:
		out.State = AckNotRecorded
		out.Reason = "the local side has no confirmed-result record, so there is nothing for a receiver to have accepted"
	}
	return out, nil
}

// receiptExists reads the local confirmed-result record. It queries the receipts
// table rather than calling Lookup, because Lookup needs a whole request (payload
// and hash) and this reconciliation is keyed by the operation identity alone.
func receiptExists(ctx context.Context, local *sql.DB, operationID string) (bool, error) {
	var count int
	if err := local.QueryRowContext(ctx,
		`SELECT count(*) FROM "`+externalEffectSchema+`"."receipts" WHERE operation_id = $1`, operationID).Scan(&count); err != nil {
		return false, err
	}
	return count > 0, nil
}

// readAck reads the receiver's acknowledgement from its own table.
func readAck(ctx context.Context, receiverDB *sql.DB, operationID string) (string, bool, error) {
	var receiver string
	err := receiverDB.QueryRowContext(ctx,
		`SELECT receiver FROM "`+externalEffectSchema+`"."acks" WHERE operation_id = $1`, operationID).Scan(&receiver)
	if err == sql.ErrNoRows {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return receiver, true, nil
}
