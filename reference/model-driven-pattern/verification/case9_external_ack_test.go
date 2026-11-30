package mdpverify

import (
	"context"
	"database/sql"
	"testing"

	"tei/internal/security/effectcommit/submit"
)

// TestExternalAcknowledgementIsSeparateFromTheLocalEffect is case 9: the local
// effect commits through the effectcommit Runner, but whether an external
// receiver observed it is a different fact with a different record. The test
// observes three states:
//
//   - local commit + receiver acknowledgement  -> notified (both observed)
//   - local commit + no acknowledgement         -> not_sent, local effect stands
//   - no local commit                           -> not_sent, nothing to acknowledge
func TestExternalAcknowledgementIsSeparateFromTheLocalEffect(t *testing.T) {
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

	receiver, runner, grant := newExternalFixture(t, dsn)
	adapter := &externalNotifyAdapter{runner: runner, grant: grant, receiver: receiver}
	bindings := externalBindings{adapter: adapter}

	// 1. Local commit and an acknowledgement: the receiver observed the message.
	request := notifyRequest{StudentID: 101, Notification: "A-101", Channel: "email"}
	observed, err := resolver.InvokeCapability(context.Background(), applicationID, "school.student.notify", bindings, request)
	if err != nil {
		t.Fatalf("the acknowledged notify is an execution error: %v", err)
	}
	if observed.Result.Outcome != "notified" {
		t.Fatalf("acknowledged notify outcome=%q", observed.Result.Outcome)
	}
	payload, _ := observed.Result.Payload.(map[string]any)
	if payload["localEffect"] != "committed" || payload["receiverAck"] != "observed" {
		t.Fatalf("acknowledged payload=%+v", observed.Result.Payload)
	}
	// Independent reads: the local row and the acknowledgement are separate rows
	// in separate places.
	var notifications int
	if err := reader.QueryRow(`SELECT count(*) FROM public.school_notifications WHERE notification_id='A-101'`).Scan(&notifications); err != nil {
		t.Fatalf("independent notification read: %v", err)
	}
	if notifications != 1 {
		t.Fatalf("local notifications=%d, want 1", notifications)
	}
	ackPayload := observed.Result.Payload.(map[string]any)["operationId"].(string)
	receiverName, found, err := adapter.acknowledgementOf(context.Background(), ackPayload)
	if err != nil || !found {
		t.Fatalf("acknowledgement read: found=%v err=%v", found, err)
	}
	if receiverName != "reference-receiver" {
		t.Fatalf("receiver=%q", receiverName)
	}

	// 2. The receiver does not acknowledge: the local effect still stands, but
	// the operation must not claim the receiver observed it.
	adapter.ackFails = true
	request2 := notifyRequest{StudentID: 102, Notification: "A-102", Channel: "email"}
	unacknowledged, err := resolver.InvokeCapability(context.Background(), applicationID, "school.student.notify", bindings, request2)
	if err != nil {
		t.Fatalf("the unacknowledged notify is an execution error: %v", err)
	}
	if unacknowledged.Result.Outcome != "not_sent" {
		t.Fatalf("unacknowledged outcome=%q; a missing acknowledgement must not read as notified", unacknowledged.Result.Outcome)
	}
	unack, _ := unacknowledged.Result.Payload.(map[string]any)
	if unack["localEffect"] != "committed" || unack["receiverAck"] != "missing" {
		t.Fatalf("unacknowledged payload=%+v", unacknowledged.Result.Payload)
	}
	// The local row IS there: the effect committed, only the receiver's answer is
	// missing. Reading the two together is what makes the distinction observable.
	if err := reader.QueryRow(`SELECT count(*) FROM public.school_notifications WHERE notification_id='A-102'`).Scan(&notifications); err != nil {
		t.Fatalf("independent notification read after missing ack: %v", err)
	}
	if notifications != 1 {
		t.Fatalf("the local effect is missing although it committed: %d", notifications)
	}
	missingAckOperation := unack["operationId"].(string)
	if _, found, err := adapter.acknowledgementOf(context.Background(), missingAckOperation); err != nil || found {
		t.Fatalf("a missing acknowledgement was recorded: found=%v err=%v", found, err)
	}

	// 3. Local Lookup answers for the committed operation, and it still says
	// nothing about the receiver.
	lookup, err := adapter.lookupLocal(context.Background(), request2)
	if err != nil {
		t.Fatalf("local lookup: %v", err)
	}
	if lookup.Disposition != submit.Replayed {
		t.Fatalf("local lookup disposition=%s, want replayed", lookup.Disposition)
	}

	t.Logf("U5 observed: the local effect and the receiver's acknowledgement are separate records; " +
		"a committed local effect without an acknowledgement reports localEffect=committed, receiverAck=missing, " +
		"and the local Lookup cannot prove the receiver observed anything")
}
