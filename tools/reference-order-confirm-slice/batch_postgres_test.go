package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

// The batch tests run against the real, dedicated PostgreSQL database, like
// the single-confirm tests. The fixture has six pending orders of tenant-a:
// 1001, 1002 (cust-a), 1003, 1004 (cust-b), 1005, 1006 (cust-c).

var allFixtureOrders = TargetSelection{Explicit: []int64{1001, 1002, 1003, 1004, 1005, 1006}}

func (f pgFixture) batcher(t *testing.T, unit BatchUnit, gaps string) batcher {
	t.Helper()
	return batcher{confirmer: f.confirmer(t, gaps, "monthly"), unit: unit}
}

// expectOrders checks the database, read independently of the batch result.
// An empty number means the order must still be pending.
func (f pgFixture) expectOrders(t *testing.T, want map[int64]string) {
	t.Helper()
	for id, number := range want {
		row := f.order(t, id)
		if number == "" {
			if row.Status != "pending" || row.OrderNumber != "" {
				t.Errorf("order %d: want pending, got %+v", id, row)
			}
			continue
		}
		if row.Status != "confirmed" || row.OrderNumber != number || row.BusinessDate != "2026-11-24" {
			t.Errorf("order %d: want confirmed %s on 2026-11-24, got %+v", id, number, row)
		}
	}
}

// expectReported checks what the batch result says about each order:
// a number for confirmed, a reason for rejected, or a business state.
func expectReported(t *testing.T, r BatchResult, want map[int64]string) {
	t.Helper()
	if err := r.Validate(); err != nil {
		t.Fatal(err)
	}
	got := map[int64]string{}
	for _, u := range r.Units {
		for _, o := range u.Orders {
			switch o.Business.State {
			case BusinessConfirmed:
				got[o.Business.OrderID] = o.Business.OrderNumber
			case BusinessRejected:
				got[o.Business.OrderID] = "rejected:" + o.Business.Reason
			default:
				got[o.Business.OrderID] = string(o.Business.State)
			}
		}
	}
	if len(got) != len(want) {
		t.Errorf("result reports %d orders, want %d: %v", len(got), len(want), got)
	}
	for id, w := range want {
		if got[id] != w {
			t.Errorf("order %d: result says %q, want %q", id, got[id], w)
		}
	}
}

func (f pgFixture) counterIs(t *testing.T, want int) {
	t.Helper()
	v, ok := f.counter(t, "sales.order.number|2026-11")
	if want == 0 {
		if ok {
			t.Errorf("counter row must not exist, got %d", v)
		}
		return
	}
	if !ok || v != want {
		t.Errorf("counter = %d (exists %v), want %d", v, ok, want)
	}
}

// S1: the target set is resolved once, before the first unit. Orders added
// after that, one sorting before the first unit's orders and one in the last
// unit's group, are not confirmed, although each later unit could see them.
func TestRealPostgresBatchTargetSetIsFixedOnce(t *testing.T) {
	f := newPGFixture(t)
	ctx := context.Background()
	b := f.batcher(t, BatchUnitPerCustomer, "not-allowed")
	b.afterResolve = func() error {
		if err := insertPendingOrder(ctx, f.db, f.schema, 1000, fixtureTenant, "cust-a"); err != nil {
			return err
		}
		return insertPendingOrder(ctx, f.db, f.schema, 1099, fixtureTenant, "cust-c")
	}
	r := b.ConfirmBatch(ctx, mustContext(t, "2026-11-24"), TargetSelection{Search: searchPending})
	if r.TargetSet == nil || r.TargetSet.Source != "search" || !r.TargetSet.FixedBeforeFirstUnit ||
		len(r.TargetSet.OrderIDs) != 6 || r.TargetSet.OrderIDs[0] != 1001 || r.TargetSet.OrderIDs[5] != 1006 {
		t.Fatalf("target set = %+v", r.TargetSet)
	}
	expectReported(t, r, map[int64]string{
		1001: "SO-2026110001", 1002: "SO-2026110002", 1003: "SO-2026110003",
		1004: "SO-2026110004", 1005: "SO-2026110005", 1006: "SO-2026110006",
	})
	if r.ExitCode() != ExitConfirmed || r.Summary.Outcome != "all-confirmed" || len(r.Units) != 3 {
		t.Fatalf("exit %d, summary %+v, units %d", r.ExitCode(), r.Summary, len(r.Units))
	}
	f.expectOrders(t, map[int64]string{
		1000: "", 1099: "",
		1001: "SO-2026110001", 1002: "SO-2026110002", 1003: "SO-2026110003",
		1004: "SO-2026110004", 1005: "SO-2026110005", 1006: "SO-2026110006",
	})
	f.counterIs(t, 6)

	// An explicit set is taken as given, in ascending id order, and an id of
	// another tenant stays in it and is rejected, not dropped.
	b2 := f.batcher(t, BatchUnitPerOrder, "not-allowed")
	r2 := b2.ConfirmBatch(ctx, mustContext(t, "2026-11-24"), TargetSelection{Explicit: []int64{1099, 9001, 1000}})
	if r2.TargetSet.Source != "explicit" || len(r2.TargetSet.OrderIDs) != 3 || r2.TargetSet.OrderIDs[0] != 1000 {
		t.Fatalf("explicit target set = %+v", r2.TargetSet)
	}
	expectReported(t, r2, map[int64]string{1000: "SO-2026110007", 1099: "SO-2026110008", 9001: "rejected:order-not-found"})
	if got := f.order(t, 9001); got.Status != "pending" {
		t.Fatalf("the other tenant's order changed: %+v", got)
	}
}

// S2: the declared commit unit decides how far one rejection reaches. Order
// 1003 is confirmed beforehand (it takes 0001), so confirming it again in the
// batch is a business rejection.
func TestRealPostgresBatchRejectionReachesTheDeclaredUnit(t *testing.T) {
	cases := []struct {
		unit     BatchUnit
		reported map[int64]string
		stored   map[int64]string
		counter  int
		outcome  string
	}{
		{
			unit: BatchUnitWhole,
			reported: map[int64]string{
				1001: "rejected:unit-rejected", 1002: "rejected:unit-rejected", 1003: "rejected:order-not-pending",
				1004: "rejected:unit-rejected", 1005: "rejected:unit-rejected", 1006: "rejected:unit-rejected",
			},
			stored:  map[int64]string{1001: "", 1002: "", 1003: "SO-2026110001", 1004: "", 1005: "", 1006: ""},
			counter: 1, outcome: "none-confirmed",
		},
		{
			unit: BatchUnitPerCustomer,
			reported: map[int64]string{
				1001: "SO-2026110002", 1002: "SO-2026110003", 1003: "rejected:order-not-pending",
				1004: "rejected:unit-rejected", 1005: "SO-2026110004", 1006: "SO-2026110005",
			},
			stored:  map[int64]string{1001: "SO-2026110002", 1002: "SO-2026110003", 1003: "SO-2026110001", 1004: "", 1005: "SO-2026110004", 1006: "SO-2026110005"},
			counter: 5, outcome: "partial",
		},
		{
			unit: BatchUnitPerOrder,
			reported: map[int64]string{
				1001: "SO-2026110002", 1002: "SO-2026110003", 1003: "rejected:order-not-pending",
				1004: "SO-2026110004", 1005: "SO-2026110005", 1006: "SO-2026110006",
			},
			stored:  map[int64]string{1001: "SO-2026110002", 1002: "SO-2026110003", 1003: "SO-2026110001", 1004: "SO-2026110004", 1005: "SO-2026110005", 1006: "SO-2026110006"},
			counter: 6, outcome: "partial",
		},
	}
	for _, tc := range cases {
		t.Run(string(tc.unit), func(t *testing.T) {
			f := newPGFixture(t)
			ctx := context.Background()
			op := mustContext(t, "2026-11-24")
			expectConfirmed(t, f.confirmer(t, "not-allowed", "monthly").Confirm(ctx, op, 1003), "SO-2026110001")
			r := f.batcher(t, tc.unit, "not-allowed").ConfirmBatch(ctx, op, allFixtureOrders)
			expectReported(t, r, tc.reported)
			if r.ExitCode() != ExitBusinessRejected || r.Summary.Outcome != tc.outcome {
				t.Fatalf("exit %d, summary %+v", r.ExitCode(), r.Summary)
			}
			f.expectOrders(t, tc.stored)
			f.counterIs(t, tc.counter)
		})
	}
}

// S2 on a set: with gaps: allowed the numbers drawn before a whole-set
// rollback stay consumed, which is the declared gap; with not-allowed they
// are rolled back with the set (the whole case above leaves the counter at 1).
func TestRealPostgresBatchAllowedGapsSurviveAWholeRollback(t *testing.T) {
	f := newPGFixture(t)
	ctx := context.Background()
	op := mustContext(t, "2026-11-24")
	expectConfirmed(t, f.confirmer(t, "allowed", "monthly").Confirm(ctx, op, 1003), "SO-2026110001")
	r := f.batcher(t, BatchUnitWhole, "allowed").ConfirmBatch(ctx, op, allFixtureOrders)
	if r.Summary.Outcome != "none-confirmed" || r.Numbering.CommitUnit != commitUnitSeparate {
		t.Fatalf("summary %+v, numbering %+v", r.Summary, r.Numbering)
	}
	f.expectOrders(t, map[int64]string{1001: "", 1002: "", 1003: "SO-2026110001", 1004: ""})
	f.counterIs(t, 3) // 1001 and 1002 drew 0002 and 0003 before 1003 was rejected
	expectConfirmed(t, f.confirmer(t, "allowed", "monthly").Confirm(ctx, op, 1004), "SO-2026110004")
}

// S3: a technical failure stops the batch. Committed units stay committed and
// are reported as confirmed, the failed unit is rolled back, and later units
// are reported as not started; the database agrees.
func TestRealPostgresBatchStopsAtATechnicalFailure(t *testing.T) {
	failOn := func(key string) func(string) error {
		return func(unit string) error {
			if unit == key {
				return errors.New("simulated failure before commit")
			}
			return nil
		}
	}
	t.Run("per-customer", func(t *testing.T) {
		f := newPGFixture(t)
		b := f.batcher(t, BatchUnitPerCustomer, "not-allowed")
		b.beforeCommit = failOn("customer:cust-b")
		r := b.ConfirmBatch(context.Background(), mustContext(t, "2026-11-24"), TargetSelection{Search: searchPending})
		expectReported(t, r, map[int64]string{
			1001: "SO-2026110001", 1002: "SO-2026110002",
			1003: "not-attempted", 1004: "not-attempted", 1005: "not-attempted", 1006: "not-attempted",
		})
		if r.Units[1].Execution.State != ExecutionTechnicalFailure || r.Units[2].Execution.State != ExecutionNotStarted || r.Units[2].Execution.Code != "batch-stopped" {
			t.Fatalf("units = %+v / %+v", r.Units[1].Execution, r.Units[2].Execution)
		}
		if r.ExitCode() != ExitTechnicalFailure || r.Summary.Outcome != "partial" {
			t.Fatalf("exit %d, summary %+v", r.ExitCode(), r.Summary)
		}
		f.expectOrders(t, map[int64]string{1001: "SO-2026110001", 1002: "SO-2026110002", 1003: "", 1004: "", 1005: "", 1006: ""})
		f.counterIs(t, 2)
	})
	t.Run("whole", func(t *testing.T) {
		f := newPGFixture(t)
		b := f.batcher(t, BatchUnitWhole, "not-allowed")
		b.beforeCommit = failOn("whole")
		r := b.ConfirmBatch(context.Background(), mustContext(t, "2026-11-24"), TargetSelection{Search: searchPending})
		if r.ExitCode() != ExitTechnicalFailure || r.Summary.Outcome != "none-confirmed" || r.Summary.NotAttempted != 6 {
			t.Fatalf("exit %d, summary %+v", r.ExitCode(), r.Summary)
		}
		f.expectOrders(t, map[int64]string{1001: "", 1002: "", 1003: "", 1004: "", 1005: "", 1006: ""})
		f.counterIs(t, 0)
	})
}

// S3: when a commit's outcome is lost on the way back, the unit is reported as
// undetermined with lookup_first and the batch stops. The independent read
// shows why a blind retry is wrong: the unit did land.
func TestRealPostgresBatchUnknownCommitMustBeLookedUp(t *testing.T) {
	f := newPGFixture(t)
	b := f.batcher(t, BatchUnitPerCustomer, "not-allowed")
	b.afterCommit = func(unit string) error {
		if unit == "customer:cust-a" {
			return errors.New("connection lost after commit was sent")
		}
		return nil
	}
	r := b.ConfirmBatch(context.Background(), mustContext(t, "2026-11-24"), TargetSelection{Search: searchPending})
	expectReported(t, r, map[int64]string{
		1001: "undetermined", 1002: "undetermined",
		1003: "not-attempted", 1004: "not-attempted", 1005: "not-attempted", 1006: "not-attempted",
	})
	if r.ExitCode() != ExitOutcomeUnknown || r.Summary.Outcome != "undetermined" || r.Units[0].Execution.Retry != "lookup_first" {
		t.Fatalf("exit %d, summary %+v, unit %+v", r.ExitCode(), r.Summary, r.Units[0].Execution)
	}
	f.expectOrders(t, map[int64]string{1001: "SO-2026110001", 1002: "SO-2026110002", 1003: "", 1004: ""})
}

// The CLI projects the batch onto one exit code; partial success and the
// per-order reasons are only in the stdout JSON.
func TestRealPostgresBatchCLIProjection(t *testing.T) {
	f := newPGFixture(t)
	ctx := context.Background()
	common := []string{"-schema", f.schema, "-business-date", "2026-11-24", "-actor", "clerk-1", "-tenant", fixtureTenant,
		"-numbering-gaps", "not-allowed", "-numbering-reset", "monthly"}
	var stdout, stderr bytes.Buffer
	if got := run(ctx, append([]string{"-mode", "confirm", "-order", "1003"}, common...), f.env, &stdout, &stderr); got != ExitConfirmed {
		t.Fatalf("single confirm exit %d: %s", got, stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	args := append([]string{"-mode", "confirm-batch", "-orders", "1006,1001,1003,1002,1004,1005", "-batch-unit", "per-customer"}, common...)
	if got := run(ctx, args, f.env, &stdout, &stderr); got != ExitBusinessRejected {
		t.Fatalf("batch exit %d: %s", got, stderr.String())
	}
	var r BatchResult
	if err := json.Unmarshal(stdout.Bytes(), &r); err != nil {
		t.Fatalf("stdout must be one JSON document: %v\n%s", err, stdout.String())
	}
	if r.Summary.Outcome != "partial" || r.Summary.Confirmed != 4 || r.Summary.Rejected != 2 {
		t.Fatalf("summary %+v", r.Summary)
	}
	if !strings.Contains(stderr.String(), "batch partial: 4 confirmed, 2 rejected") || strings.Count(stderr.String(), "\n") != 1 {
		t.Fatalf("stderr = %q", stderr.String())
	}
	f.expectOrders(t, map[int64]string{1001: "SO-2026110002", 1004: "", 1006: "SO-2026110005"})
}
