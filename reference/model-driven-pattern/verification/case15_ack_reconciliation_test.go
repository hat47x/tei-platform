package mdpverify

import (
	"context"
	"database/sql"
	"testing"
)

// TestAckReconciliationNamesTheCombinationOfBothRecords closes U5's remaining
// question: should the receiver's acknowledgement be bound to the confirmed
// record? The records stay separate, but one read can say where they stand.
//
// The four states are the whole vocabulary. In particular "the receiver
// acknowledged but the local side did not commit" is its own state, not a silent
// success and not an orphan to ignore.
func TestAckReconciliationNamesTheCombinationOfBothRecords(t *testing.T) {
	dsn := disposableDSN(t)
	writer, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open writer: %v", err)
	}
	t.Cleanup(func() { writer.Close() })
	reader := independentReader(t, dsn)

	world, resolver := loadWorld(t)
	ensureTables(t, writer, world)
	seedFixture(t, writer)

	receiverDB, runner, grant := newExternalFixture(t, dsn)
	adapter := &externalNotifyAdapter{runner: runner, grant: grant, receiver: receiverDB}
	bindings := externalBindings{adapter: adapter}
	ctx := context.Background()

	// 1. Committed + acknowledged -> observed.
	request := notifyRequest{StudentID: 101, Notification: "R-101", Channel: "email"}
	observed, err := resolver.InvokeCapability(ctx, applicationID, "school.student.notify", bindings, request)
	if err != nil {
		t.Fatalf("acknowledged notify: %v", err)
	}
	payload := observed.Result.Payload.(map[string]any)
	observedID := payload["operationId"].(string)
	got, err := reconcileAck(ctx, writer, receiverDB, observedID)
	if err != nil {
		t.Fatalf("reconcile observed: %v", err)
	}
	if got.State != AckObserved || !got.LocalReceipt || got.ReceiverAck == "" {
		t.Fatalf("observed reconciliation=%+v", got)
	}

	// 2. Committed + not acknowledged -> pending, and the effect still stands.
	adapter.ackFails = true
	pendingRequest := notifyRequest{StudentID: 102, Notification: "R-102", Channel: "email"}
	pendingResult, err := resolver.InvokeCapability(ctx, applicationID, "school.student.notify", bindings, pendingRequest)
	if err != nil {
		t.Fatalf("unacknowledged notify: %v", err)
	}
	pendingID := pendingResult.Result.Payload.(map[string]any)["operationId"].(string)
	got, err = reconcileAck(ctx, writer, receiverDB, pendingID)
	if err != nil {
		t.Fatalf("reconcile pending: %v", err)
	}
	if got.State != AckPending || !got.LocalReceipt || got.ReceiverAck != "" {
		t.Fatalf("pending reconciliation=%+v", got)
	}
	// The local effect is still there: pending does not mean the save was undone.
	var notifications int
	if err := reader.QueryRow(`SELECT count(*) FROM public.school_notifications WHERE notification_id='R-102'`).Scan(&notifications); err != nil {
		t.Fatalf("independent notification read: %v", err)
	}
	if notifications != 1 {
		t.Fatalf("the local effect is missing although it committed: %d", notifications)
	}

	// 3. Neither -> not-recorded.
	got, err = reconcileAck(ctx, writer, receiverDB, "no-such-operation")
	if err != nil {
		t.Fatalf("reconcile none: %v", err)
	}
	if got.State != AckNotRecorded || got.LocalReceipt || got.ReceiverAck != "" {
		t.Fatalf("not-recorded reconciliation=%+v", got)
	}

	// 4. Acknowledged but not committed -> orphaned. This is the disagreement the
	// join exists to name: neither record describes the other.
	if _, err := receiverDB.ExecContext(ctx,
		`INSERT INTO "`+externalEffectSchema+`"."acks" (operation_id, receiver) VALUES ('orphan-op','reference-receiver')
		 ON CONFLICT (operation_id) DO NOTHING`); err != nil {
		t.Fatalf("seed the orphan ack: %v", err)
	}
	got, err = reconcileAck(ctx, writer, receiverDB, "orphan-op")
	if err != nil {
		t.Fatalf("reconcile orphan: %v", err)
	}
	if got.State != AckOrphaned || got.LocalReceipt || got.ReceiverAck == "" {
		t.Fatalf("orphaned reconciliation=%+v", got)
	}

	// The states are distinct: a reader can tell them apart without prose.
	states := map[AckState]bool{
		AckObserved: true, AckPending: true, AckNotRecorded: true, AckOrphaned: true,
	}
	if len(states) != 4 {
		t.Fatalf("the state vocabulary collapsed")
	}
}
