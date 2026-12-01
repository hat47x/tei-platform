package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

// The tests below run against a real, dedicated PostgreSQL database. Each test
// gets its own fixture schema and drops it afterwards. CI asserts that none of
// them is skipped.

type pgFixture struct {
	db     *sql.DB
	schema string
	env    lookupEnvFunc
}

func newPGFixture(t *testing.T) pgFixture {
	t.Helper()
	dsn := os.Getenv(dsnEnv)
	if dsn == "" {
		t.Skipf("%s is not set", dsnEnv)
	}
	db, err := open(os.LookupEnv)
	if err != nil {
		t.Fatal(err)
	}
	suffix := make([]byte, 4)
	_, _ = rand.Read(suffix)
	schema := "ocs_" + hex.EncodeToString(suffix)
	ctx := context.Background()
	if err := prepare(ctx, db, schema); err != nil {
		db.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := cleanup(context.Background(), db, schema); err != nil {
			t.Errorf("cleanup: %v", err)
		}
		db.Close()
	})
	return pgFixture{db: db, schema: schema, env: os.LookupEnv}
}

func (f pgFixture) confirmer(t *testing.T, gaps, reset string) confirmer {
	t.Helper()
	contract, err := resolveOrderNumbering(gaps, reset)
	if err != nil {
		t.Fatal(err)
	}
	return confirmer{db: f.db, schema: f.schema, contract: contract}
}

func mustContext(t *testing.T, date string) OperationContext {
	t.Helper()
	op, err := FixOperationContext(date, "clerk-1", "cli", fixtureTenant)
	if err != nil {
		t.Fatal(err)
	}
	return op
}

func (f pgFixture) order(t *testing.T, id int64) orderRow {
	t.Helper()
	row, err := readOrder(context.Background(), f.db, f.schema, id)
	if err != nil {
		t.Fatal(err)
	}
	return row
}

func (f pgFixture) counter(t *testing.T, key string) (int, bool) {
	t.Helper()
	v, ok, err := readCounter(context.Background(), f.db, f.schema, key)
	if err != nil {
		t.Fatal(err)
	}
	return v, ok
}

func expectConfirmed(t *testing.T, r Result, number string) {
	t.Helper()
	if err := r.Validate(); err != nil {
		t.Fatal(err)
	}
	if r.Execution.State != ExecutionCompleted || r.Business.State != BusinessConfirmed || r.Business.OrderNumber != number {
		t.Fatalf("want confirmed %s, got %+v / %+v", number, r.Execution, r.Business)
	}
}

func expectRejected(t *testing.T, r Result, reason string) {
	t.Helper()
	if err := r.Validate(); err != nil {
		t.Fatal(err)
	}
	if r.Execution.State != ExecutionCompleted || r.Business.State != BusinessRejected || r.Business.Reason != reason {
		t.Fatalf("want rejected %s, got %+v / %+v", reason, r.Execution, r.Business)
	}
}

// S1: the number's date part, the counter period and the recorded business
// date all come from the one business date, which differs from the clock.
func TestRealPostgresConfirmUsesTheOneBusinessDate(t *testing.T) {
	f := newPGFixture(t)
	ctx := context.Background()
	c := f.confirmer(t, "not-allowed", "monthly")

	op := mustContext(t, "2031-03-31") // far from the clock on purpose
	r := c.Confirm(ctx, op, 1001)
	expectConfirmed(t, r, "SO-2031030001")
	if r.Numbering.StoreKey != "sales.order.number|2031-03" || r.Numbering.CommitUnit != commitUnitSame {
		t.Fatalf("numbering = %+v", r.Numbering)
	}
	row := f.order(t, 1001)
	if row.Status != "confirmed" || row.OrderNumber != "SO-2031030001" || row.BusinessDate != "2031-03-31" || row.ConfirmedBy != "clerk-1" || row.ConfirmedVia != "cli" {
		t.Fatalf("stored order = %+v", row)
	}
	if strings.Contains(row.OrderNumber, time.Now().Format("200601")) {
		t.Fatal("the number must not carry the clock's month")
	}

	// A second confirm of the same order is a business rejection, not a failure.
	expectRejected(t, c.Confirm(ctx, op, 1001), "order-not-pending")
	// Another tenant's order is invisible to this operation context.
	expectRejected(t, c.Confirm(ctx, op, 9001), "order-not-found")
	if got := f.order(t, 9001); got.Status != "pending" {
		t.Fatalf("other tenant's order changed: %+v", got)
	}
}

// S2/#5798: yearly reset across the period boundary, on the business date.
func TestRealPostgresYearlyResetFollowsTheBusinessDate(t *testing.T) {
	f := newPGFixture(t)
	ctx := context.Background()
	c := f.confirmer(t, "not-allowed", "yearly")
	if err := setCounter(ctx, f.db, f.schema, "sales.order.number|2026", 5); err != nil {
		t.Fatal(err)
	}
	expectConfirmed(t, c.Confirm(ctx, mustContext(t, "2026-12-31"), 1001), "SO-2026120006")
	expectConfirmed(t, c.Confirm(ctx, mustContext(t, "2027-01-01"), 1002), "SO-2027010001")
	if v, _ := f.counter(t, "sales.order.number|2026"); v != 6 {
		t.Fatalf("2026 counter = %d, want 6", v)
	}
	if v, _ := f.counter(t, "sales.order.number|2027"); v != 1 {
		t.Fatalf("2027 counter = %d, want 1", v)
	}
}

// S3/#5798: exhaustion is a business rejection; neither the counter nor the
// order changes, in either commit unit.
func TestRealPostgresExhaustionIsABusinessRejection(t *testing.T) {
	for _, gaps := range []string{"not-allowed", "allowed"} {
		t.Run(gaps, func(t *testing.T) {
			f := newPGFixture(t)
			ctx := context.Background()
			c := f.confirmer(t, gaps, "yearly")
			key := "sales.order.number|2026"
			if err := setCounter(ctx, f.db, f.schema, key, 9999); err != nil {
				t.Fatal(err)
			}
			r := c.Confirm(ctx, mustContext(t, "2026-11-24"), 1001)
			expectRejected(t, r, "sequence-exhausted")
			if r.ExitCode() != ExitBusinessRejected {
				t.Fatalf("exit = %d", r.ExitCode())
			}
			if v, _ := f.counter(t, key); v != 9999 {
				t.Fatalf("counter = %d, want 9999", v)
			}
			if row := f.order(t, 1001); row.Status != "pending" || row.OrderNumber != "" {
				t.Fatalf("order changed: %+v", row)
			}
		})
	}
}

var errInjected = errors.New("injected failure after the write")

func failAt(stage string) func(string) error {
	return func(s string) error {
		if s == stage {
			return errInjected
		}
		return nil
	}
}

// S2: gaps: not-allowed puts the counter in the business transaction, so a
// failure after the write rolls the counter back with the order.
func TestRealPostgresNotAllowedRollsTheCounterBackWithTheOrder(t *testing.T) {
	f := newPGFixture(t)
	ctx := context.Background()
	c := f.confirmer(t, "not-allowed", "yearly")
	c.afterStage = failAt(stageWritten)
	r := c.Confirm(ctx, mustContext(t, "2026-11-24"), 1001)
	if err := r.Validate(); err != nil {
		t.Fatal(err)
	}
	if r.Execution.State != ExecutionTechnicalFailure || r.ExitCode() != ExitTechnicalFailure {
		t.Fatalf("result = %+v", r.Execution)
	}
	if _, exists := f.counter(t, "sales.order.number|2026"); exists {
		t.Fatal("the counter row must roll back with the business transaction")
	}
	if row := f.order(t, 1001); row.Status != "pending" {
		t.Fatalf("order = %+v", row)
	}
	c.afterStage = nil
	expectConfirmed(t, c.Confirm(ctx, mustContext(t, "2026-11-24"), 1001), "SO-2026110001")
}

// S2: gaps: allowed commits the counter in its own short transaction, so the
// same failure leaves one consumed number: the declared gap.
func TestRealPostgresAllowedLeavesTheDeclaredGap(t *testing.T) {
	f := newPGFixture(t)
	ctx := context.Background()
	c := f.confirmer(t, "allowed", "yearly")
	c.afterStage = failAt(stageWritten)
	r := c.Confirm(ctx, mustContext(t, "2026-11-24"), 1001)
	if r.Execution.State != ExecutionTechnicalFailure || r.Numbering.CommitUnit != commitUnitSeparate {
		t.Fatalf("result = %+v %+v", r.Execution, r.Numbering)
	}
	if v, _ := f.counter(t, "sales.order.number|2026"); v != 1 {
		t.Fatalf("counter = %d, want 1 (the gap)", v)
	}
	if row := f.order(t, 1001); row.Status != "pending" {
		t.Fatalf("order = %+v", row)
	}
	c.afterStage = nil
	expectConfirmed(t, c.Confirm(ctx, mustContext(t, "2026-11-24"), 1001), "SO-2026110002")
}

// S2/#5798: two confirms in the same period. The second waits on the counter
// row lock held by the first business transaction; no duplicate, no gap.
func TestRealPostgresConcurrentConfirmsWaitOnTheCounterRow(t *testing.T) {
	// "existing period": only the row lock can make the second confirm wait.
	// "new period": both confirms open the period's row at the same time.
	t.Run("existing period", func(t *testing.T) { concurrentConfirms(t, true) })
	t.Run("new period", func(t *testing.T) { concurrentConfirms(t, false) })
}

func concurrentConfirms(t *testing.T, seed bool) {
	f := newPGFixture(t)
	ctx := context.Background()
	op := mustContext(t, "2026-11-24")
	if seed {
		if err := setCounter(ctx, f.db, f.schema, "sales.order.number|2026", 0); err != nil {
			t.Fatal(err)
		}
	}

	holding := make(chan struct{})
	release := make(chan struct{})
	first := f.confirmer(t, "not-allowed", "yearly")
	first.afterStage = func(stage string) error {
		if stage == stageReserved {
			close(holding)
			<-release
		}
		return nil
	}
	firstDone := make(chan Result, 1)
	go func() { firstDone <- first.Confirm(ctx, op, 1001) }()
	<-holding

	second := f.confirmer(t, "not-allowed", "yearly")
	secondDone := make(chan Result, 1)
	go func() { secondDone <- second.Confirm(ctx, op, 1002) }()

	// Observe the wait in the database instead of inferring it from timing.
	deadline := time.Now().Add(10 * time.Second)
	for {
		var waiting int
		if err := f.db.QueryRowContext(ctx,
			`SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock' AND query LIKE '%numbering_counters%'`).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting > 0 {
			break
		}
		select {
		case r := <-secondDone:
			close(release)
			t.Fatalf("the second confirm finished without waiting: %+v", r.Business)
		default:
		}
		if time.Now().After(deadline) {
			close(release)
			t.Fatal("the second confirm never waited on the counter row lock")
		}
		time.Sleep(50 * time.Millisecond)
	}
	close(release)
	a, b := <-firstDone, <-secondDone
	expectConfirmed(t, a, "SO-2026110001")
	expectConfirmed(t, b, "SO-2026110002")
	if v, _ := f.counter(t, "sales.order.number|2026"); v != 2 {
		t.Fatalf("counter = %d, want 2", v)
	}
}

// S3 through the CLI: the same run seen by a shell (exit code, stderr) and by
// a program (stdout JSON), on the real database.
func TestRealPostgresCLIProjection(t *testing.T) {
	f := newPGFixture(t)
	ctx := context.Background()
	args := []string{"-mode", "confirm", "-schema", f.schema, "-order", "1001", "-business-date", "2026-11-24",
		"-actor", "clerk-1", "-tenant", fixtureTenant, "-numbering-gaps", "not-allowed", "-numbering-reset", "yearly"}

	call := func(args []string) (int, Result, string) {
		var stdout, stderr bytes.Buffer
		code := run(ctx, args, f.env, &stdout, &stderr)
		var r Result
		if err := json.Unmarshal(stdout.Bytes(), &r); err != nil {
			t.Fatalf("stdout must be one JSON document: %v\n%s", err, stdout.String())
		}
		return code, r, stderr.String()
	}

	code, r, stderr := call(args)
	if code != ExitConfirmed || r.Business.OrderNumber != "SO-2026110001" || stderr != "" {
		t.Fatalf("first: exit %d, %+v, stderr %q", code, r.Business, stderr)
	}
	code, r, stderr = call(args)
	if code != ExitBusinessRejected || r.Business.Reason != "order-not-pending" || !strings.Contains(stderr, "order-not-pending") {
		t.Fatalf("second: exit %d, %+v, stderr %q", code, r.Business, stderr)
	}
	if err := setCounter(ctx, f.db, f.schema, "sales.order.number|2026", 9999); err != nil {
		t.Fatal(err)
	}
	code, r, _ = call(replace(args, "-order", "1002"))
	if code != ExitBusinessRejected || r.Business.Reason != "sequence-exhausted" {
		t.Fatalf("exhausted: exit %d, %+v", code, r.Business)
	}
}
