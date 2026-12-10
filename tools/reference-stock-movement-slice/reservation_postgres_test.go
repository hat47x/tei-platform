package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"tei/internal/security/effectcommit"
	effectpostgres "tei/internal/security/effectcommit/postgres"
)

// TestReservationAgainstRealPostgres places reservations through the formal
// effect-commit boundary and decides the three questions Issue #6085 asks,
// from independent reads of the tables the writes filled.
//
// The three questions and the answers this fixture implements:
//
//  1. Two orders ask for the last free unit at the same moment. At most one
//     placement holds the unit; the other stands waiting, explicitly, and no
//     counter goes negative. The owner routine takes the stock row's lock and
//     decides availability in the same transaction, so the confirmation and
//     the holding cannot come apart.
//  2. Two waiting orders and one unit arrives. The queue is served in
//     receiving order (reservation_id ascending) and the walk STOPS at the
//     first reservation the free stock cannot cover: a later, smaller order
//     does not overtake an earlier, larger one. The filling happens in the
//     arrival's own transaction (the effect rule stock.movement.fulfills_waiting).
//  3. The exclusion unit is the deployment's policy, read from stock_config.
//     Under the row unit an order aimed at an empty warehouse stands waiting —
//     its own row has nothing to hold. Under the product unit the product is
//     one pool served from rows in warehouse order, so the same order is
//     placed from another warehouse's stock. The unit's difference appears in
//     the outcome, not just in the lock.
//
// The boundary's resource version moves under concurrent submissions, so a
// caller re-reads the version and re-submits after a conflict; the helper
// below does exactly that, and the final states are asserted afterwards.
//
// A missing DSN skips the test; a skip is not a pass.
func TestReservationAgainstRealPostgres(t *testing.T) {
	dsn := os.Getenv("TEI_STOCK_MOVEMENT_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_STOCK_MOVEMENT_PG_DSN is unset; the reservation write was not run")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := pool.Ping(ctx); err != nil {
		t.Fatalf("cannot reach PostgreSQL: %v", err)
	}
	hash := sha256.Sum256([]byte(t.Name()))
	schema := "stock_effect_" + hex.EncodeToString(hash[:8])
	if _, err := pool.Exec(ctx, "DROP SCHEMA IF EXISTS "+schema+" CASCADE"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := pool.Exec(context.Background(), "DROP SCHEMA IF EXISTS "+schema+" CASCADE"); err != nil {
			t.Errorf("cannot drop the test schema: %v", err)
		}
	})
	if err := installFixture(ctx, pool, schema); err != nil {
		t.Fatalf("cannot install the fixture: %v", err)
	}
	provider, err := effectpostgres.NewWithTrustedOwnerRoutine(pool, schema)
	if err != nil {
		t.Fatalf("cannot configure the effect-commit provider: %v", err)
	}
	runner := effectcommit.Runner{Provider: provider}

	// ---- condition 1: two orders ask for the last free unit at once --------
	// SKU-B at warehouse 1 holds 50. A first placement takes 49, leaving one
	// free unit; then two placements of one unit are submitted together.
	t.Run("two concurrent placements for the last free unit", func(t *testing.T) {
		pre := reservation{Kind: "place", ReservationID: 500, WarehouseID: 1, SKU: "SKU-B", Quantity: "49", OrderRef: "SO-PRE"}
		preOut := placeWithRetry(t, ctx, runner, pool, schema, pre)
		if preOut.Business != businessRecorded || preOut.Execution != executionCompleted {
			t.Fatalf("the pre-placement failed: %+v", preOut)
		}
		if state := readReservationState(t, ctx, pool, schema, 500); state != "placed" {
			t.Fatalf("the pre-placement's state=%q, want placed", state)
		}

		var outA, outB outcome
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			outA = placeWithRetry(t, ctx, runner, pool, schema,
				reservation{Kind: "place", ReservationID: 501, WarehouseID: 1, SKU: "SKU-B", Quantity: "1", OrderRef: "SO-1"})
		}()
		go func() {
			defer wg.Done()
			outB = placeWithRetry(t, ctx, runner, pool, schema,
				reservation{Kind: "place", ReservationID: 502, WarehouseID: 1, SKU: "SKU-B", Quantity: "1", OrderRef: "SO-2"})
		}()
		wg.Wait()

		for name, out := range map[string]outcome{"501": outA, "502": outB} {
			if out.Execution != executionCompleted {
				t.Fatalf("placement %s did not complete: %+v", name, out)
			}
		}
		stateA := readReservationState(t, ctx, pool, schema, 501)
		stateB := readReservationState(t, ctx, pool, schema, 502)
		placed := 0
		for _, st := range []string{stateA, stateB} {
			switch st {
			case "placed":
				placed++
			case "waiting":
			default:
				t.Fatalf("unexpected reservation state %q", st)
			}
		}
		if placed != 1 {
			t.Fatalf("placed=%d, want exactly 1 (stateA=%q stateB=%q)", placed, stateA, stateB)
		}
		// The counters: 50 on hand, 49+1 reserved, nothing negative.
		if onHand := readOnHand(t, ctx, pool, schema, "1/SKU-B"); onHand != "50" {
			t.Fatalf("on_hand=%q, want 50", onHand)
		}
		if reserved := readReserved(t, ctx, pool, schema, 1, "SKU-B"); reserved != "50" {
			t.Fatalf("reserved=%q, want 50 (49 + the one placement)", reserved)
		}
	})

	// ---- condition 2: two waiting orders and one unit arrives --------------
	t.Run("an arrival fills the waiting queue in receiving order", func(t *testing.T) {
		// The seed left 401 (SO-1) and 402 (SO-2) waiting for SKU-W at
		// warehouse 1, whose on hand is zero. One unit arrives.
		mov := movement{MovementID: 210, WarehouseID: 1, SKU: "SKU-W", Quantity: "1", Direction: "in", MovedOn: "2026-12-01"}
		movOut := record(ctx, runner, mov, readVersionFor(t, ctx, pool, schema, sliceResource))
		if movOut.Business != businessRecorded {
			t.Fatalf("the arrival was not recorded: %+v", movOut)
		}

		// Receiving order: 401 stands earlier, so the unit is 401's. 402
		// keeps waiting — the walk stops at the first reservation the free
		// stock cannot cover, so a later, smaller order does not overtake.
		if st := readReservationState(t, ctx, pool, schema, 401); st != "placed" {
			t.Fatalf("reservation 401 state=%q, want placed (receiving order)", st)
		}
		if st := readReservationState(t, ctx, pool, schema, 402); st != "waiting" {
			t.Fatalf("reservation 402 state=%q, want waiting (no overtaking)", st)
		}
		if reserved := readReserved(t, ctx, pool, schema, 1, "SKU-W"); reserved != "1" {
			t.Fatalf("reserved=%q, want 1", reserved)
		}
		if onHand := readOnHand(t, ctx, pool, schema, "1/SKU-W"); onHand != "1" {
			t.Fatalf("on_hand=%q, want 1", onHand)
		}
	})

	// ---- condition 3: the exclusion unit changes the outcome ---------------
	t.Run("the exclusion unit decides where the stock comes from", func(t *testing.T) {
		// SKU-S: warehouse 1 holds 2, warehouse 2 holds none. Both
		// scenarios submit the same two orders together: one aimed at the
		// empty warehouse 2, one at warehouse 1.

		// Row unit (the seeded default): each warehouse's availability is
		// its own row, so the order aimed at the empty warehouse stands
		// waiting and the other holds its unit.
		var outA, outB outcome
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			outA = placeWithRetry(t, ctx, runner, pool, schema,
				reservation{Kind: "place", ReservationID: 503, WarehouseID: 2, SKU: "SKU-S", Quantity: "1", OrderRef: "SO-A"})
		}()
		go func() {
			defer wg.Done()
			outB = placeWithRetry(t, ctx, runner, pool, schema,
				reservation{Kind: "place", ReservationID: 504, WarehouseID: 1, SKU: "SKU-S", Quantity: "1", OrderRef: "SO-B"})
		}()
		wg.Wait()
		for name, out := range map[string]outcome{"503": outA, "504": outB} {
			if out.Execution != executionCompleted || out.Business != businessRecorded {
				t.Fatalf("row unit: placement %s did not record: %+v", name, out)
			}
		}
		if st := readReservationState(t, ctx, pool, schema, 503); st != "waiting" {
			t.Fatalf("row unit: the order aimed at the empty warehouse is %q, want waiting", st)
		}
		if st := readReservationState(t, ctx, pool, schema, 504); st != "placed" {
			t.Fatalf("row unit: the order aimed at the holding warehouse is %q, want placed", st)
		}
		if reserved := readReserved(t, ctx, pool, schema, 1, "SKU-S"); reserved != "1" {
			t.Fatalf("row unit: warehouse 1 reserved=%q, want 1", reserved)
		}

		// Release both, so the next scenario starts from the same stock.
		rel := func(id int64) {
			r := reservation{Kind: "release", ReservationID: id}
			out := releaseWithRetry(t, ctx, runner, pool, schema, r)
			if out.Business != businessRecorded {
				t.Fatalf("release of %d failed: %+v", id, out)
			}
		}
		rel(504)
		rel(503)
		if reserved := readReserved(t, ctx, pool, schema, 1, "SKU-S"); reserved != "0" {
			t.Fatalf("after the releases warehouse 1 reserved=%q, want 0", reserved)
		}

		// Product unit: the product is one pool across warehouses, served
		// from rows in warehouse order. The SAME order aimed at the empty
		// warehouse is now PLACED, from warehouse 1's stock — the unit's
		// difference appears in the outcome.
		if _, err := pool.Exec(ctx,
			"UPDATE "+schema+".stock_config SET exclusion_unit = 'product'"); err != nil {
			t.Fatalf("cannot switch the exclusion unit: %v", err)
		}
		var outC, outD outcome
		wg.Add(2)
		go func() {
			defer wg.Done()
			outC = placeWithRetry(t, ctx, runner, pool, schema,
				reservation{Kind: "place", ReservationID: 505, WarehouseID: 2, SKU: "SKU-S", Quantity: "1", OrderRef: "SO-C"})
		}()
		go func() {
			defer wg.Done()
			outD = placeWithRetry(t, ctx, runner, pool, schema,
				reservation{Kind: "place", ReservationID: 506, WarehouseID: 1, SKU: "SKU-S", Quantity: "1", OrderRef: "SO-D"})
		}()
		wg.Wait()
		for name, out := range map[string]outcome{"505": outC, "506": outD} {
			if out.Execution != executionCompleted || out.Business != businessRecorded {
				t.Fatalf("product unit: placement %s did not record: %+v", name, out)
			}
		}
		if st := readReservationState(t, ctx, pool, schema, 505); st != "placed" {
			t.Fatalf("product unit: the order aimed at the empty warehouse is %q, want placed (the product is one pool)", st)
		}
		if st := readReservationState(t, ctx, pool, schema, 506); st != "placed" {
			t.Fatalf("product unit: the order aimed at the holding warehouse is %q, want placed", st)
		}
		// The empty warehouse's order was served from warehouse 1: its
		// reservation names the serving warehouse.
		if wh := readReservationWarehouse(t, ctx, pool, schema, 505); wh != "1" {
			t.Fatalf("product unit: reservation 505 names warehouse %q, want 1 (served from the holding warehouse)", wh)
		}
		if reserved := readReserved(t, ctx, pool, schema, 1, "SKU-S"); reserved != "2" {
			t.Fatalf("product unit: warehouse 1 reserved=%q, want 2 (both orders hold stock there)", reserved)
		}
		if reserved := readReserved(t, ctx, pool, schema, 2, "SKU-S"); reserved != "0" {
			t.Fatalf("product unit: warehouse 2 reserved=%q, want 0", reserved)
		}
	}) // ---- lifecycle: the release lifts the waiting queue --------------------
	t.Run("a release lifts the waiting queue in receiving order", func(t *testing.T) {
		// Condition 1 left SKU-B at warehouse 1 with reservation 500 holding
		// 49, reservation 501 holding 1, and reservation 502 waiting. The
		// free stock is zero. Releasing 500 frees 49, and the SAME
		// transaction offers that capacity to the waiting queue: 502 stands
		// earlier than any later order and its one unit now fits, so the
		// walk places it. The freed capacity does not wait for the next
		// arrival.
		rel := reservation{Kind: "release", ReservationID: 500}
		out := releaseWithRetry(t, ctx, runner, pool, schema, rel)
		if out.Business != businessRecorded || out.Execution != executionCompleted {
			t.Fatalf("the release failed: %+v", out)
		}
		if st := readReservationState(t, ctx, pool, schema, 500); st != "cancelled" {
			t.Fatalf("reservation 500 state=%q, want cancelled", st)
		}
		if st := readReservationState(t, ctx, pool, schema, 502); st != "placed" {
			t.Fatalf("reservation 502 state=%q, want placed (the freed capacity lifted it)", st)
		}
		// 501 still holds its unit and 502 holds one more: two reserved.
		if reserved := readReserved(t, ctx, pool, schema, 1, "SKU-B"); reserved != "2" {
			t.Fatalf("reserved=%q, want 2", reserved)
		}
		if onHand := readOnHand(t, ctx, pool, schema, "1/SKU-B"); onHand != "50" {
			t.Fatalf("on_hand=%q, want 50", onHand)
		}
	})

	// ---- lifecycle: the shipment consumes the hold -------------------------
	t.Run("a shipment consumes the placed reservation", func(t *testing.T) {
		// SKU-A at warehouse 1 holds 100 and nothing reserved. A placement
		// takes ten, and the outbound movement that ships them names the
		// hold: the stock and the hold go down together, in the arrival's
		// own transaction, and the reservation is fulfilled.
		pre := reservation{Kind: "place", ReservationID: 700, WarehouseID: 1, SKU: "SKU-A", Quantity: "10", OrderRef: "SO-SHIP"}
		preOut := placeWithRetry(t, ctx, runner, pool, schema, pre)
		if preOut.Business != businessRecorded {
			t.Fatalf("the placement failed: %+v", preOut)
		}
		if reserved := readReserved(t, ctx, pool, schema, 1, "SKU-A"); reserved != "10" {
			t.Fatalf("reserved=%q, want 10 after the placement", reserved)
		}

		mov := movement{MovementID: 310, WarehouseID: 1, SKU: "SKU-A", Quantity: "10",
			Direction: "out", MovedOn: "2026-12-02", ReservationID: 700}
		movOut := record(ctx, runner, mov, readVersionFor(t, ctx, pool, schema, sliceResource))
		if movOut.Business != businessRecorded {
			t.Fatalf("the shipment was not recorded: %+v", movOut)
		}
		if st := readReservationState(t, ctx, pool, schema, 700); st != "fulfilled" {
			t.Fatalf("reservation 700 state=%q, want fulfilled", st)
		}
		if onHand := readOnHand(t, ctx, pool, schema, "1/SKU-A"); onHand != "90" {
			t.Fatalf("on_hand=%q, want 90 (the goods left)", onHand)
		}
		if reserved := readReserved(t, ctx, pool, schema, 1, "SKU-A"); reserved != "0" {
			t.Fatalf("reserved=%q, want 0 (the hold left with the goods)", reserved)
		}

		// Shipping the same hold again is a business refusal: the hold is
		// fulfilled, there is nothing left to consume. The movement rolls
		// back with it.
		again := movement{MovementID: 311, WarehouseID: 1, SKU: "SKU-A", Quantity: "10",
			Direction: "out", MovedOn: "2026-12-02", ReservationID: 700}
		againOut := record(ctx, runner, again, readVersionFor(t, ctx, pool, schema, sliceResource))
		if againOut.Business != businessRefused {
			t.Fatalf("a second shipment of the same hold was not refused: %+v", againOut)
		}
		if n := countMovementRows(t, ctx, pool, schema, 311); n != 0 {
			t.Fatalf("the refused shipment left %d row(s) behind", n)
		}
		if onHand := readOnHand(t, ctx, pool, schema, "1/SKU-A"); onHand != "90" {
			t.Fatalf("on_hand=%q after the refusal, want 90", onHand)
		}
	})

}

// countMovementRows counts the movements with the given id (0 or 1).
func countMovementRows(t *testing.T, ctx context.Context, pool *pgxpool.Pool, schema string, id int64) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(ctx,
		"SELECT count(*) FROM "+schema+".stock_movements WHERE movement_id=$1", id).Scan(&n); err != nil {
		t.Fatalf("cannot count movement %d: %v", id, err)
	}
	return n
}

// placeWithRetry submits a placement and, when the resource version moved
// under it, re-reads the version and re-submits — the conflict-retry a real
// caller performs. The business decision (placed or waiting) is only read
// from the tables afterwards, never from the write's own report.
func placeWithRetry(t *testing.T, ctx context.Context, runner effectcommit.Runner, pool *pgxpool.Pool, schema string, r reservation) outcome {
	t.Helper()
	out := placeReservation(ctx, runner, r, readVersionFor(t, ctx, pool, schema, reserveResource))
	for i := 0; i < 5 && out.Business == businessUndetermined &&
		strings.Contains(out.Message, "resource version moved"); i++ {
		out = placeReservation(ctx, runner, r, readVersionFor(t, ctx, pool, schema, reserveResource))
	}
	return out
}

// releaseWithRetry is placeWithRetry for releases.
func releaseWithRetry(t *testing.T, ctx context.Context, runner effectcommit.Runner, pool *pgxpool.Pool, schema string, r reservation) outcome {
	t.Helper()
	out := releaseReservation(ctx, runner, r, readVersionFor(t, ctx, pool, schema, reserveResource))
	for i := 0; i < 5 && out.Business == businessUndetermined &&
		strings.Contains(out.Message, "resource version moved"); i++ {
		out = releaseReservation(ctx, runner, r, readVersionFor(t, ctx, pool, schema, reserveResource))
	}
	return out
}

// readVersionFor reads one resource's current version.
func readVersionFor(t *testing.T, ctx context.Context, pool *pgxpool.Pool, schema, resource string) uint64 {
	t.Helper()
	var v int64
	if err := pool.QueryRow(ctx,
		"SELECT version FROM "+schema+".objects WHERE application=$1 AND resource=$2",
		sliceApplication, resource,
	).Scan(&v); err != nil {
		t.Fatalf("cannot read the version of %s: %v", resource, err)
	}
	return uint64(v)
}

// readReservationState reads one reservation's state, independently of the
// write.
func readReservationState(t *testing.T, ctx context.Context, pool *pgxpool.Pool, schema string, id int64) string {
	t.Helper()
	var st string
	if err := pool.QueryRow(ctx,
		"SELECT state FROM "+schema+".stock_reservations WHERE reservation_id=$1", id,
	).Scan(&st); err != nil {
		t.Fatalf("cannot read reservation %d: %v", id, err)
	}
	return st
}

// readReservationWarehouse reads the warehouse a reservation names: the
// serving warehouse once placed, the asked warehouse while waiting.
func readReservationWarehouse(t *testing.T, ctx context.Context, pool *pgxpool.Pool, schema string, id int64) string {
	t.Helper()
	var wh int64
	if err := pool.QueryRow(ctx,
		"SELECT warehouse_id FROM "+schema+".stock_reservations WHERE reservation_id=$1", id,
	).Scan(&wh); err != nil {
		t.Fatalf("cannot read reservation %d: %v", id, err)
	}
	return fmt.Sprint(wh)
}

// readReserved reads one stock row's reserved amount as decimal text.
func readReserved(t *testing.T, ctx context.Context, pool *pgxpool.Pool, schema string, warehouseID int64, sku string) string {
	t.Helper()
	var r string
	if err := pool.QueryRow(ctx,
		"SELECT reserved::text FROM "+schema+".stock_items WHERE warehouse_id=$1 AND sku=$2",
		warehouseID, sku,
	).Scan(&r); err != nil {
		t.Fatalf("cannot read the reserved of %d/%s: %v", warehouseID, sku, err)
	}
	return strings.TrimSuffix(strings.TrimSpace(r), ".")
}
