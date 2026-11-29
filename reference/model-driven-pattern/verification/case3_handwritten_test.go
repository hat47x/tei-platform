package mdpverify

import (
	"context"
	"database/sql"
	"testing"

	"tei/internal/security/effectcommit"
	"tei/internal/security/effectcommit/submit"
	"tei/internal/semantic/capabilityinvoke"
)

// TestHandwrittenNotifyWithIndependentRead is case 3 of #1127: a handwritten
// capability is connected to the same operation contract, its effect and receipt
// commit in one transaction, and the stored result is confirmed by a second
// connection.
//
// The handler body is the deployment's PG routine; the operation contract's
// typed input, business key and outcome vocabulary are what the caller supplies.
// The Runner supplies authority, receipt, CAS and commit order.
func TestHandwrittenNotifyWithIndependentRead(t *testing.T) {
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
	fixture := newNotifyFixture(t, dsn)

	// The binding must be the declared realization of the handwritten capability,
	// not something this test invented quietly.
	resolved, err := resolver.ResolveCapabilityBinding("roster", notifyCapability)
	if err != nil {
		t.Fatalf("resolve the notify binding: %v", err)
	}
	if resolved.Binding.Identity() != "roster/school.student.notify" {
		t.Fatalf("notify binding=%s", resolved.Binding.Identity())
	}

	adapter := fixture.adapter(fixture.runner)
	bindings := handwrittenBindings{adapter: adapter}
	request := notifyRequest{StudentID: 301, Notification: "N-301", Channel: "email"}

	first, err := resolver.InvokeCapability(context.Background(), applicationID, notifyCapability, bindings, request)
	if err != nil {
		t.Fatalf("handwritten notify failed: %v", err)
	}
	if first.Result.Mode != capabilityinvoke.ResultOutcome || first.Result.Outcome != "notified" {
		t.Fatalf("handwritten notify result=%+v", first.Result)
	}

	// Independent read: the row, the external-effect stand-in and the receipt are
	// three separate questions, each observed on a second connection.
	var channel string
	if err := reader.QueryRow(
		`SELECT channel FROM public.school_notifications WHERE notification_id='N-301'`,
	).Scan(&channel); err != nil {
		t.Fatalf("independent read of school_notifications: %v", err)
	}
	if channel != "email" {
		t.Fatalf("stored channel=%q", channel)
	}
	var outbox int
	if err := reader.QueryRow(
		`SELECT count(*) FROM public.notify_outbox WHERE operation_id='notify/301/N-301'`,
	).Scan(&outbox); err != nil {
		t.Fatalf("independent read of notify_outbox: %v", err)
	}
	if outbox != 1 {
		t.Fatalf("external-effect rows=%d, want 1", outbox)
	}
	receipts := fixture.countReceipts(t)
	if receipts != 1 {
		t.Fatalf("receipt rows=%d, want 1", receipts)
	}

	// Replay with the same OperationID performs no second write. This is the
	// declared Replayed disposition, kept apart from a successful new send.
	replay, err := resolver.InvokeCapability(context.Background(), applicationID, notifyCapability, bindings, request)
	if err != nil {
		t.Fatalf("replayed notify is an execution error: %v", err)
	}
	if replay.Result.Outcome != "not_sent" {
		t.Fatalf("replay outcome=%q", replay.Result.Outcome)
	}
	if fixture.countReceipts(t) != 1 || fixture.countOutbox(t) != 1 {
		t.Fatal("a replay added a receipt or an external-effect row")
	}

	// A different payload under the same OperationID is a conflict, not a second
	// send, and it does not change any stored state.
	changed := request
	changed.Channel = "sms"
	conflictAdapter := fixture.adapter(fixture.runner)
	conflictingIntent, err := notifyIntent(changed)
	if err != nil {
		t.Fatalf("build the conflicting intent: %v", err)
	}
	conflictingReq, err := submit.RequestFromGrant(notifySpec, fixture.grant, conflictingIntent)
	if err != nil {
		t.Fatalf("build the conflicting request: %v", err)
	}
	result, err := fixture.runner.Execute(context.Background(), conflictingReq, fixture.grant)
	if err != nil {
		t.Fatalf("conflicting notify is an execution error: %v", err)
	}
	if result.Status != effectcommit.StatusConflict {
		t.Fatalf("conflicting notify status=%s", result.Status)
	}
	_ = conflictAdapter
	if fixture.countOutbox(t) != 1 {
		t.Fatal("a conflicting payload added an external-effect row")
	}

	// Authority revocation is a business denial before any effect, and the
	// already-committed call is still findable by the same OperationID.
	if _, err := fixture.pool.Exec(context.Background(),
		`UPDATE `+effectSchema+`.authority SET enabled=FALSE`); err != nil {
		t.Fatalf("revoke the authority row: %v", err)
	}
	newRequest := notifyRequest{StudentID: 302, Notification: "N-302", Channel: "email"}
	denied, err := resolver.InvokeCapability(context.Background(), applicationID, notifyCapability, bindings, newRequest)
	if err != nil {
		t.Fatalf("denied notify is an execution error: %v", err)
	}
	if denied.Result.Outcome != "not_sent" {
		t.Fatalf("denied notify outcome=%q", denied.Result.Outcome)
	}
	var deniedRows int
	if err := reader.QueryRow(
		`SELECT count(*) FROM public.school_notifications WHERE notification_id='N-302'`,
	).Scan(&deniedRows); err != nil {
		t.Fatalf("independent read after denial: %v", err)
	}
	if deniedRows != 0 {
		t.Fatalf("a denied notify stored %d rows", deniedRows)
	}
	if _, err := fixture.pool.Exec(context.Background(),
		`UPDATE `+effectSchema+`.authority SET enabled=TRUE`); err != nil {
		t.Fatalf("restore the authority row: %v", err)
	}
	lookup, err := adapter.lookupNotify(context.Background(), request)
	if err != nil {
		t.Fatalf("lookup after replay: %v", err)
	}
	if lookup.Disposition != submit.Replayed {
		t.Fatalf("lookup disposition=%s", lookup.Disposition)
	}
}

// countReceipts and countOutbox read the effect tables through the fixture's own
// pool; they are test bookkeeping, not the case's independent observation.
func (f *notifyFixture) countReceipts(t *testing.T) int {
	t.Helper()
	var n int
	if err := f.pool.QueryRow(context.Background(),
		`SELECT count(*) FROM `+effectSchema+`.receipts`).Scan(&n); err != nil {
		t.Fatalf("count receipts: %v", err)
	}
	return n
}

func (f *notifyFixture) countOutbox(t *testing.T) int {
	t.Helper()
	var n int
	if err := f.pool.QueryRow(context.Background(),
		`SELECT count(*) FROM public.notify_outbox`).Scan(&n); err != nil {
		t.Fatalf("count outbox: %v", err)
	}
	return n
}
