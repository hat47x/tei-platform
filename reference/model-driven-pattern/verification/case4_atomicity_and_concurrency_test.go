package mdpverify

import (
	"context"
	"database/sql"
	"sync"
	"testing"
)

// TestHandwrittenNotifyPartialFailureRollsBack covers the atomicity question the
// previous cases left open: when one part of the same transaction fails, none of
// the parts may remain. Here the receipt insert fails (a trigger rejects it),
// which is the "provenance could not be recorded" case; the business row and the
// external-effect stand-in must be gone with it.
func TestHandwrittenNotifyPartialFailureRollsBack(t *testing.T) {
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

	// Reject every receipt write inside the transaction that also applies the
	// effect, so the failure happens after the effect statements ran.
	if _, err := fixture.pool.Exec(context.Background(), `
CREATE OR REPLACE FUNCTION `+effectSchema+`.reject_receipt() RETURNS trigger
LANGUAGE plpgsql AS $f$ BEGIN RAISE EXCEPTION 'reference: receipt unavailable'; END $f$`); err != nil {
		t.Fatalf("install receipt rejection: %v", err)
	}
	if _, err := fixture.pool.Exec(context.Background(), `
CREATE TRIGGER reject_receipt BEFORE INSERT ON `+effectSchema+`.receipts
FOR EACH ROW EXECUTE FUNCTION `+effectSchema+`.reject_receipt()`); err != nil {
		t.Fatalf("create receipt trigger: %v", err)
	}
	t.Cleanup(func() {
		_, _ = fixture.pool.Exec(context.Background(), `DROP TRIGGER IF EXISTS reject_receipt ON `+effectSchema+`.receipts`)
		_, _ = fixture.pool.Exec(context.Background(), `DROP FUNCTION IF EXISTS `+effectSchema+`.reject_receipt()`)
	})

	adapter := fixture.adapter(fixture.runner)
	bindings := handwrittenBindings{adapter: adapter}
	request := notifyRequest{StudentID: 304, Notification: "N-304", Channel: "email"}

	if _, err := resolver.InvokeCapability(context.Background(), applicationID, notifyCapability, bindings, request); err == nil {
		t.Fatal("a receipt that could not be recorded was reported as a completed effect")
	}

	// The whole transaction must be gone: business row, external effect and receipt.
	var notifications, outbox int
	if err := reader.QueryRow(
		`SELECT count(*) FROM public.school_notifications WHERE notification_id='N-304'`,
	).Scan(&notifications); err != nil {
		t.Fatalf("independent read of school_notifications: %v", err)
	}
	if notifications != 0 {
		t.Fatalf("a rolled-back effect left %d notification rows", notifications)
	}
	if err := reader.QueryRow(
		`SELECT count(*) FROM public.notify_outbox WHERE operation_id='notify/304/N-304'`,
	).Scan(&outbox); err != nil {
		t.Fatalf("independent read of notify_outbox: %v", err)
	}
	if outbox != 0 {
		t.Fatalf("a rolled-back effect left %d external-effect rows", outbox)
	}
	if receipts := fixture.countReceipts(t); receipts != 0 {
		t.Fatalf("a rolled-back effect left %d receipts", receipts)
	}

	// The same OperationID can be used again once the cause is fixed: nothing was
	// consumed, so this is a fresh attempt and not a replay.
	if _, err := fixture.pool.Exec(context.Background(),
		`DROP TRIGGER IF EXISTS reject_receipt ON `+effectSchema+`.receipts`); err != nil {
		t.Fatalf("drop receipt trigger: %v", err)
	}
	retried, err := resolver.InvokeCapability(context.Background(), applicationID, notifyCapability, bindings, request)
	if err != nil {
		t.Fatalf("the retry after the rollback failed: %v", err)
	}
	if retried.Result.Outcome != "notified" {
		t.Fatalf("retry outcome=%q", retried.Result.Outcome)
	}
	if err := reader.QueryRow(
		`SELECT count(*) FROM public.school_notifications WHERE notification_id='N-304'`,
	).Scan(&notifications); err != nil {
		t.Fatalf("independent read after the retry: %v", err)
	}
	if notifications != 1 {
		t.Fatalf("the retry stored %d notification rows", notifications)
	}
	if fixture.countReceipts(t) != 1 {
		t.Fatalf("the retry left %d receipts", fixture.countReceipts(t))
	}
}

// TestStandardUpdateTwoConcurrentWritersOnlyOneApplies measures the expectation
// that a consumed expected state cannot be reused, under real concurrency rather
// than one call after another: two independent connections each hold the status
// they read, and then both try to apply the same change.
func TestStandardUpdateTwoConcurrentWritersOnlyOneApplies(t *testing.T) {
	dsn := disposableDSN(t)
	writer, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open writer: %v", err)
	}
	t.Cleanup(func() { writer.Close() })
	reader := independentReader(t, dsn)
	second, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open the second writer: %v", err)
	}
	t.Cleanup(func() { second.Close() })
	second.SetMaxOpenConns(1)

	world, _ := loadWorld(t)
	ensureTables(t, writer, world)
	seedFixture(t, writer)

	first := newStandardAdapter(world, writer)
	other := newStandardAdapter(world, second)
	// Seed one dedicated row for this race, then let both writers read it.
	if _, err := writer.Exec(
		`INSERT INTO public.school_students (student_id, class_id, full_name, score, status)
		 VALUES (105, 2, 'Race', 40.0, 'enrolled')`); err != nil {
		t.Fatalf("seed the raced row: %v", err)
	}
	var before saveRequest
	before.StudentID = 105
	if err := reader.QueryRow(`SELECT status FROM public.school_students WHERE student_id=105`).Scan(&before.ExpectedStatus); err != nil {
		t.Fatalf("read the raced row: %v", err)
	}
	request := saveRequest{StudentID: 105, ExpectedStatus: before.ExpectedStatus, NewStatus: "suspended"}
	type outcome struct {
		kind string
		err  error
	}
	results := make(chan outcome, 2)
	var start sync.WaitGroup
	start.Add(2)
	run := func(adapter *standardAdapter) {
		start.Done()
		start.Wait()
		result, err := adapter.updateStudentStatus(context.Background(), "school.student.save", request)
		if err != nil {
			results <- outcome{err: err}
			return
		}
		results <- outcome{kind: string(result.Outcome)}
	}
	go run(first)
	go run(other)
	saved, conflicted := 0, 0
	for i := 0; i < 2; i++ {
		got := <-results
		switch {
		case got.err != nil:
			t.Fatalf("a concurrent update failed as an execution error: %v", got.err)
		case got.kind == "saved":
			saved++
		case got.kind == "conflict":
			conflicted++
		default:
			t.Fatalf("unexpected outcome %q", got.kind)
		}
	}
	if saved != 1 || conflicted != 1 {
		t.Fatalf("concurrent writers: saved=%d conflict=%d, want 1/1", saved, conflicted)
	}

	var status string
	if err := reader.QueryRow(`SELECT status FROM public.school_students WHERE student_id=105`).Scan(&status); err != nil {
		t.Fatalf("independent read after the race: %v", err)
	}
	if status != "suspended" {
		t.Fatalf("the raced row ended as %q", status)
	}
}

// ensure the race helper compiles against the same typed request the case uses.
var _ = func() saveRequest { return saveRequest{} }
var _ = func() context.Context { return nil }
