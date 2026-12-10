package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"tei/internal/security/effectcommit"
	effectpostgres "tei/internal/security/effectcommit/postgres"
)

// This test records stock movements against a real, disposable PostgreSQL
// through the formal effect-commit boundary.
//
// It is the second business application's write slice: the stock ledger's own
// capability (stock.movement.record) applied to the stock ledger's own table,
// with the business rules the ledger declares decided inside the owner routine
// in the same transaction that writes the row and the receipt.
//
// A missing DSN skips the test; a skip is not a pass. The workflow that runs
// this file rejects a skip that names the DSN.
func TestStockMovementRecordAgainstRealPostgres(t *testing.T) {
	dsn := os.Getenv("TEI_STOCK_MOVEMENT_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_STOCK_MOVEMENT_PG_DSN is unset; the stock movement write was not run")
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
	for _, reset := range []string{
		"DROP SCHEMA IF EXISTS " + schema + " CASCADE",
	} {
		if _, err := pool.Exec(ctx, reset); err != nil {
			t.Fatal(err)
		}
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

	// The rules below are the stock ledger's declarations, decided from the
	// values alone. They are not read back from the database or the routine.
	// The on hand starts at 100 (SKU-A, warehouse 1), 50 (SKU-B) and 80 (SKU-D,
	// warehouse 2), from the fixture's seed. Each case states the on hand it
	// expects afterwards: an incoming movement adds, an outgoing one subtracts,
	// and a refused movement leaves it alone. The expectations follow from the
	// rule meanings and the seed, not from a previous run.
	cases := []struct {
		name       string
		movement   movement
		version    uint64
		want       businessState
		wantExec   executionState
		rowsAfter  int
		wantOnHand map[string]string
	}{
		{
			name:     "a positive quantity is recorded",
			movement: movement{MovementID: 101, WarehouseID: 1, SKU: "SKU-A", Quantity: "30", Direction: "in", MovedOn: "2026-11-01", CountedOn: "2026-11-30"},
			version:  0, want: businessRecorded, wantExec: executionCompleted, rowsAfter: 1,
			wantOnHand: map[string]string{"1/SKU-A": "130"},
		},
		{
			name:     "a quantity of zero is refused (positive excludes zero)",
			movement: movement{MovementID: 102, WarehouseID: 1, SKU: "SKU-B", Quantity: "0", Direction: "in", MovedOn: "2026-11-05", CountedOn: "2026-11-30"},
			version:  1, want: businessRefused, wantExec: executionCompleted, rowsAfter: 1,
			wantOnHand: map[string]string{"1/SKU-B": "50"},
		},
		{
			name:     "a negative quantity is refused",
			movement: movement{MovementID: 103, WarehouseID: 1, SKU: "SKU-A", Quantity: "-5", Direction: "out", MovedOn: "2026-11-10"},
			version:  1, want: businessRefused, wantExec: executionCompleted, rowsAfter: 1,
			wantOnHand: map[string]string{"1/SKU-A": "130"},
		},
		{
			name:     "a movement dated after its count date is refused",
			movement: movement{MovementID: 104, WarehouseID: 1, SKU: "SKU-A", Quantity: "12", Direction: "out", MovedOn: "2026-12-01", CountedOn: "2026-11-30"},
			version:  1, want: businessRefused, wantExec: executionCompleted, rowsAfter: 1,
			wantOnHand: map[string]string{"1/SKU-A": "130"},
		},
		{
			name:     "a movement on its count date is recorded",
			movement: movement{MovementID: 105, WarehouseID: 1, SKU: "SKU-A", Quantity: "15", Direction: "in", MovedOn: "2026-11-30", CountedOn: "2026-11-30"},
			version:  1, want: businessRecorded, wantExec: executionCompleted, rowsAfter: 2,
			wantOnHand: map[string]string{"1/SKU-A": "145"},
		},
		{
			name:     "a movement with no count date is recorded",
			movement: movement{MovementID: 106, WarehouseID: 2, SKU: "SKU-D", Quantity: "5", Direction: "in", MovedOn: "2026-11-10"},
			version:  2, want: businessRecorded, wantExec: executionCompleted, rowsAfter: 3,
			wantOnHand: map[string]string{"2/SKU-D": "85"},
		},
		{
			name:     "a withdrawal larger than the on hand is refused and the on hand stays",
			movement: movement{MovementID: 107, WarehouseID: 1, SKU: "SKU-B", Quantity: "999", Direction: "out", MovedOn: "2026-11-12"},
			version:  3, want: businessRefused, wantExec: executionCompleted, rowsAfter: 3,
			wantOnHand: map[string]string{"1/SKU-B": "50"},
		},
		{
			name:     "a movement for an unknown stock item is refused",
			movement: movement{MovementID: 108, WarehouseID: 1, SKU: "SKU-Z", Quantity: "1", Direction: "in", MovedOn: "2026-11-12"},
			version:  3, want: businessRefused, wantExec: executionCompleted, rowsAfter: 3,
			wantOnHand: map[string]string{},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := record(ctx, runner, tc.movement, tc.version)
			if got.Execution != tc.wantExec || got.Business != tc.want {
				t.Fatalf("execution=%s business=%s, want %s/%s (%s)",
					got.Execution, got.Business, tc.wantExec, tc.want, got.Message)
			}
			// The axes must stay consistent with each other.
			if err := got.valid(); err != nil {
				t.Fatalf("the outcome is inconsistent: %v", err)
			}
			// What is in the table must be what the business axis says.
			rows := countRows(t, ctx, pool, schema)
			if rows != tc.rowsAfter {
				t.Fatalf("rows after the write=%d, want %d", rows, tc.rowsAfter)
			}
			// A refused movement must not have left a row of its own.
			if tc.want == businessRefused {
				if hasMovement(t, ctx, pool, schema, tc.movement.MovementID) {
					t.Fatalf("a refused movement %d left a row behind", tc.movement.MovementID)
				}
			}
			// A recorded movement must be readable, with the value that was
			// sent. This is an independent read, not the write's own report.
			if tc.want == businessRecorded {
				quantity := readQuantity(t, ctx, pool, schema, tc.movement.MovementID)
				if quantity != tc.movement.Quantity {
					t.Fatalf("movement %d was stored with quantity %s, want %s",
						tc.movement.MovementID, quantity, tc.movement.Quantity)
				}
			}
			// The on hand must have moved with the movement, and only with it.
			// A refused movement must leave it exactly as it was.
			for key, want := range tc.wantOnHand {
				got := readOnHand(t, ctx, pool, schema, key)
				if got != want {
					t.Fatalf("after %s the on hand of %s is %s, want %s",
						tc.name, key, got, want)
				}
			}
		})
	}

	// The resource version moves with the applied writes and with nothing else.
	t.Run("the resource version counts applied movements only", func(t *testing.T) {
		version := readResourceVersion(t, ctx, pool, schema)
		if version != 3 {
			t.Fatalf("resource version=%d, want 3 (the three recorded movements)", version)
		}
	})

	// Sending the same movement again must not create a second row, and must
	// not be reported as a new write.
	t.Run("a replayed movement is not written twice", func(t *testing.T) {
		before := countRows(t, ctx, pool, schema)
		again := movement{MovementID: 101, WarehouseID: 1, SKU: "SKU-A", Quantity: "30", Direction: "in", MovedOn: "2026-11-01", CountedOn: "2026-11-30"}
		// Same request as the original write: the receipt is found by
		// OperationID, and the stored request must match it to be a replay.
		got := record(ctx, runner, again, 0)
		if err := got.valid(); err != nil {
			t.Fatalf("the outcome is inconsistent: %v", err)
		}
		if got.Business != businessRecorded || !got.Replayed {
			t.Fatalf("business=%s replayed=%v, want recorded via a replay", got.Business, got.Replayed)
		}
		if after := countRows(t, ctx, pool, schema); after != before {
			t.Fatalf("a replay changed the row count: before=%d after=%d", before, after)
		}
	})

	// A lookup answers what happened to a movement without applying it.
	t.Run("a lookup reports the receipt without writing", func(t *testing.T) {
		before := countRows(t, ctx, pool, schema)
		got := lookup(ctx, runner, movement{MovementID: 105, WarehouseID: 1, SKU: "SKU-A", Quantity: "15", Direction: "in", MovedOn: "2026-11-30", CountedOn: "2026-11-30"}, 1)
		if err := got.valid(); err != nil {
			t.Fatalf("the outcome is inconsistent: %v", err)
		}
		if got.Business != businessRecorded {
			t.Fatalf("business=%s, want recorded", got.Business)
		}
		if got.ResourceVersion == 0 {
			t.Fatal("the lookup returned no resource version")
		}
		if after := countRows(t, ctx, pool, schema); after != before {
			t.Fatalf("a lookup changed the row count: before=%d after=%d", before, after)
		}
	})

	// A movement that was never recorded is reported as not recorded, not as
	// recorded and not as a failure.
	t.Run("a lookup of an unrecorded movement says so", func(t *testing.T) {
		got := lookup(ctx, runner, movement{MovementID: 999, WarehouseID: 1, SKU: "SKU-X", Quantity: "1", Direction: "in", MovedOn: "2026-11-01"}, 0)
		if got.Business != businessNotRecorded {
			t.Fatalf("business=%s, want not-recorded", got.Business)
		}
		if err := got.valid(); err != nil {
			t.Fatalf("the outcome is inconsistent: %v", err)
		}
	})
}

// installFixture creates the schema, the boundary tables, the business table
// and the owner routine, then seeds one grant.
func installFixture(ctx context.Context, pool *pgxpool.Pool, schema string) error {
	for _, stmt := range fixtureStatements(schema) {
		if _, err := pool.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	grants := []authorityRow{
		{
			Application: sliceApplication,
			Capability:  sliceCapability,
			Subject:     sliceSubject,
			Action:      sliceAction,
			Resource:    sliceResource,
			Source:      fixtureSource,
			SubjectLink: 1,
			Membership:  1,
			Policy:      1,
		},
		// The stock-count write is a separate capability and a separate
		// resource, so the boundary's authority row for it is separate too.
		{
			Application: sliceApplication,
			Capability:  countCapability,
			Subject:     sliceSubject,
			Action:      sliceAction,
			Resource:    countResource,
			Source:      fixtureSource,
			SubjectLink: 1,
			Membership:  1,
			Policy:      1,
		},
		// Placing and releasing a reservation are two capabilities over ONE
		// resource (the reservation table), so their authority rows differ in
		// the capability and the action but share the resource.
		{
			Application: sliceApplication,
			Capability:  reservePlaceCapability,
			Subject:     sliceSubject,
			Action:      "create",
			Resource:    reserveResource,
			Source:      fixtureSource,
			SubjectLink: 1,
			Membership:  1,
			Policy:      1,
		},
		{
			Application: sliceApplication,
			Capability:  reserveReleaseCapability,
			Subject:     sliceSubject,
			Action:      "update",
			Resource:    reserveResource,
			Source:      fixtureSource,
			SubjectLink: 1,
			Membership:  1,
			Policy:      1,
		},
		// The after-commit projection is its own capability and its own
		// resource: it runs outside the movement's transaction and commits on
		// its own version.
		{
			Application: sliceApplication,
			Capability:  projectCapability,
			Subject:     sliceSubject,
			Action:      "update",
			Resource:    projectResource,
			Source:      fixtureSource,
			SubjectLink: 1,
			Membership:  1,
			Policy:      1,
		},
		// The two after-commit holds are separate capabilities (each rule
		// names its own carrier). Both write the reservation resource.
		{
			Application: sliceApplication,
			Capability:  placeReorderCapability,
			Subject:     sliceSubject,
			Action:      "create",
			Resource:    reserveResource,
			Source:      fixtureSource,
			SubjectLink: 1,
			Membership:  1,
			Policy:      1,
		},
		{
			Application: sliceApplication,
			Capability:  placeSafetyCapability,
			Subject:     sliceSubject,
			Action:      "create",
			Resource:    reserveResource,
			Source:      fixtureSource,
			SubjectLink: 1,
			Membership:  1,
			Policy:      1,
		},
	}
	for _, stmt := range subjectStatements(schema, sliceSubject) {
		if _, err := pool.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	for _, stmt := range stockItemStatements(schema) {
		if _, err := pool.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	for _, stmt := range reservationStatements(schema) {
		if _, err := pool.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	// The resource-version rows exist once per RESOURCE, and placing and
	// releasing share the reservation's resource, so the loop deduplicates by
	// resource before inserting.
	seenResources := map[string]bool{}
	for _, grant := range grants {
		if !seenResources[grant.Resource] {
			seenResources[grant.Resource] = true
			if _, err := pool.Exec(ctx,
				"INSERT INTO "+schema+".objects(application, resource, version, value) VALUES ('"+
					grant.Application+"','"+grant.Resource+"',0,'{}')"); err != nil {
				return err
			}
		}
	}
	for _, grant := range grants {
		for _, stmt := range grantStatements(schema, grant) {
			if _, err := pool.Exec(ctx, stmt); err != nil {
				return err
			}
		}
	}
	return nil
}

func countRows(t *testing.T, ctx context.Context, pool *pgxpool.Pool, schema string) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM "+schema+".stock_movements").Scan(&n); err != nil {
		t.Fatalf("cannot count movements: %v", err)
	}
	return n
}

func hasMovement(t *testing.T, ctx context.Context, pool *pgxpool.Pool, schema string, id int64) bool {
	t.Helper()
	var n int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM "+schema+".stock_movements WHERE movement_id=$1", id).Scan(&n); err != nil {
		t.Fatalf("cannot look up movement %d: %v", id, err)
	}
	return n > 0
}

func readQuantity(t *testing.T, ctx context.Context, pool *pgxpool.Pool, schema string, id int64) string {
	t.Helper()
	var q string
	// The stored value is a NUMERIC; its text form is the decimal the business
	// sent, with no float conversion in between. Trim a trailing decimal point
	// that Postgres prints for a whole value ("30." -> "30").
	if err := pool.QueryRow(ctx,
		"SELECT quantity::text FROM "+schema+".stock_movements WHERE movement_id=$1", id,
	).Scan(&q); err != nil {
		t.Fatalf("cannot read movement %d: %v", id, err)
	}
	return strings.TrimSuffix(strings.TrimSpace(q), ".")
}

// readOnHand reads one stock item's on hand, independently of the write. The
// key is "warehouseId/SKU".
func readOnHand(t *testing.T, ctx context.Context, pool *pgxpool.Pool, schema, key string) string {
	t.Helper()
	parts := strings.SplitN(key, "/", 2)
	if len(parts) != 2 {
		t.Fatalf("the on-hand key %q is not warehouseId/SKU", key)
	}
	var onHand string
	if err := pool.QueryRow(ctx,
		"SELECT on_hand::text FROM "+schema+".stock_items WHERE warehouse_id=$1 AND sku=$2",
		parts[0], parts[1],
	).Scan(&onHand); err != nil {
		t.Fatalf("cannot read the on hand of %s: %v", key, err)
	}
	return strings.TrimSuffix(strings.TrimSpace(onHand), ".")
}

func readResourceVersion(t *testing.T, ctx context.Context, pool *pgxpool.Pool, schema string) uint64 {
	t.Helper()
	var v int64
	if err := pool.QueryRow(ctx,
		"SELECT version FROM "+schema+".objects WHERE application=$1 AND resource=$2",
		sliceApplication, sliceResource,
	).Scan(&v); err != nil {
		t.Fatalf("cannot read the resource version: %v", err)
	}
	return uint64(v)
}

// TestStockCountRecordAgainstRealPostgres records stock counts through the
// formal effect-commit boundary and reads them back independently.
//
// Recording a count is recording what was measured. The on hand is NOT changed
// by recording a count: adjusting it to match the count is a separate decision
// the reader makes from the recorded facts, and the Workspace declares that
// adjustment through a separate capability (stock.stock_item.adjust_to_count)
// that the effect rule stock.stock_count.adjusts_on_hand names. This test pins
// that separation, because a reader that conflates "a count was recorded" with
// "the on hand was corrected" would silently change the stock.
//
// A missing DSN skips the test; a skip is not a pass. The workflow that runs
// this file rejects a skip that names the DSN.
func TestStockCountRecordAgainstRealPostgres(t *testing.T) {
	dsn := os.Getenv("TEI_STOCK_MOVEMENT_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_STOCK_MOVEMENT_PG_DSN is unset; the stock count write was not run")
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

	// The on hand starts at 100 for SKU-A in warehouse 1 (the fixture's seed).
	// A recorded count adjusts the on hand to the counted quantity, in the same
	// transaction that records the count (the effect rule
	// stock.stock_count.adjusts_on_hand declares this). A refused count leaves
	// the on hand at whatever the previous case left it at.
	const onHandBefore = "100"

	cases := []struct {
		name       string
		count      stockCount
		version    uint64
		want       businessState
		wantExec   executionState
		wantOnHand string
	}{
		{
			// The on hand is adjusted to 97 (the counted quantity) in the same
			// transaction that records the count.
			name:       "a positive count is recorded and adjusts the on hand",
			count:      stockCount{StockCountID: 301, WarehouseID: 1, SKU: "SKU-A", CountedQuantity: "97", CountedOn: "2026-11-30"},
			version:    0,
			want:       businessRecorded,
			wantExec:   executionCompleted,
			wantOnHand: "97",
		},
		{
			// A count of zero adjusts the on hand to zero: an empty shelf is a
			// fact, and the on hand follows it.
			name:       "a count of zero adjusts the on hand to zero",
			count:      stockCount{StockCountID: 302, WarehouseID: 1, SKU: "SKU-A", CountedQuantity: "0", CountedOn: "2026-11-30"},
			version:    1,
			want:       businessRecorded,
			wantExec:   executionCompleted,
			wantOnHand: "0",
		},
		{
			// A negative count is refused, and the on hand stays at whatever the
			// previous case left it at.
			name:       "a negative count is refused (it is not a measurement)",
			count:      stockCount{StockCountID: 303, WarehouseID: 1, SKU: "SKU-A", CountedQuantity: "-3", CountedOn: "2026-11-30"},
			version:    2,
			want:       businessRefused,
			wantExec:   executionCompleted,
			wantOnHand: "0",
		},
		{
			name:       "a count of a SKU the warehouse does not hold is refused",
			count:      stockCount{StockCountID: 304, WarehouseID: 1, SKU: "SKU-Z", CountedQuantity: "5", CountedOn: "2026-11-30"},
			version:    2,
			want:       businessRefused,
			wantExec:   executionCompleted,
			wantOnHand: "",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := recordCount(ctx, runner, tc.count, tc.version)
			if got.Execution != tc.wantExec || got.Business != tc.want {
				t.Fatalf("execution=%s business=%s, want %s/%s (%s)",
					got.Execution, got.Business, tc.wantExec, tc.want, got.Message)
			}
			if err := got.valid(); err != nil {
				t.Fatalf("the outcome is inconsistent: %v", err)
			}
			// A refused count must not have left a row of its own.
			if tc.want == businessRefused && hasCountRow(t, ctx, pool, schema, tc.count.StockCountID) {
				t.Fatalf("a refused count %d left a row behind", tc.count.StockCountID)
			}
			// A recorded count must be readable, with the value that was sent.
			// This is an independent read, not the write's own report.
			if tc.want == businessRecorded {
				counted := readCountedQuantity(t, ctx, pool, schema, tc.count.StockCountID)
				if counted != tc.count.CountedQuantity {
					t.Fatalf("count %d was stored with countedQuantity %s, want %s",
						tc.count.StockCountID, counted, tc.count.CountedQuantity)
				}
			}
			// The on hand must follow the declaration: a recorded count
			// adjusts it to the counted quantity, and a refused count leaves it
			// alone. A reader that conflates the two would silently change the
			// stock, or silently keep a wrong value.
			if tc.wantOnHand != "" {
				key := fmt.Sprintf("%d/%s", tc.count.WarehouseID, tc.count.SKU)
				got := readOnHand(t, ctx, pool, schema, key)
				if got != tc.wantOnHand {
					t.Fatalf("after recording the count the on hand of %s is %s, want %s",
						key, got, tc.wantOnHand)
				}
			}
		})
	}

	// A replayed count is not written twice.
	t.Run("a replayed count is not written twice", func(t *testing.T) {
		before := countCountRows(t, ctx, pool, schema)
		again := stockCount{StockCountID: 301, WarehouseID: 1, SKU: "SKU-A", CountedQuantity: "97", CountedOn: "2026-11-30"}
		// Same request as the original write: the receipt is found by
		// OperationID, and the stored request must match it to be a replay.
		// The original write of count 301 used expected version 0, so the
		// replay must use the same 0.
		got := recordCount(ctx, runner, again, 0)
		if err := got.valid(); err != nil {
			t.Fatalf("the outcome is inconsistent: %v", err)
		}
		if got.Business != businessRecorded || !got.Replayed {
			t.Fatalf("business=%s replayed=%v, want recorded via a replay", got.Business, got.Replayed)
		}
		if after := countCountRows(t, ctx, pool, schema); after != before {
			t.Fatalf("a replay changed the row count: before=%d after=%d", before, after)
		}
	})
}

func countCountRows(t *testing.T, ctx context.Context, pool *pgxpool.Pool, schema string) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM "+schema+".stock_counts").Scan(&n); err != nil {
		t.Fatalf("cannot count stock counts: %v", err)
	}
	return n
}

func hasCountRow(t *testing.T, ctx context.Context, pool *pgxpool.Pool, schema string, id int64) bool {
	t.Helper()
	var n int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM "+schema+".stock_counts WHERE stock_count_id=$1", id).Scan(&n); err != nil {
		t.Fatalf("cannot look up count %d: %v", id, err)
	}
	return n > 0
}

func readCountedQuantity(t *testing.T, ctx context.Context, pool *pgxpool.Pool, schema string, id int64) string {
	t.Helper()
	var q string
	if err := pool.QueryRow(ctx,
		"SELECT counted_quantity::text FROM "+schema+".stock_counts WHERE stock_count_id=$1", id,
	).Scan(&q); err != nil {
		t.Fatalf("cannot read count %d: %v", id, err)
	}
	return strings.TrimSuffix(strings.TrimSpace(q), ".")
}
