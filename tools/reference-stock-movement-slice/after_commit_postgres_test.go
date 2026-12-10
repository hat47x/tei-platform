package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"tei/internal/effectlog"
	"tei/internal/execution"
	"tei/internal/security/effectcommit"
	effectpostgres "tei/internal/security/effectcommit/postgres"
	"tei/internal/semantic"
	"tei/internal/workspace"
)

// TestAfterCommitProjectionAgainstRealPostgres measures the AFTER-COMMIT
// derivation as a business example: the stock ledger declares that a recorded
// movement projects its date onto the stock row AFTER the movement's
// transaction has committed, and this test drives the product's
// execution.RunEffect — the journal, the independent observer — over real
// PostgreSQL.
//
// The projection is deliberately NOT part of the recording transaction: it is
// a value that may lag. A failure of the derivation is recorded in the journal
// and the committed movement stays committed. The observer derives the
// expected value independently (the latest recorded movement's date for the
// warehouse and SKU), never from the write's own report.
//
// The rule itself is read from the Workspace's declarations, not rebuilt here:
// a test that constructed the rule would measure its own copy.
//
// A missing DSN skips the test; a skip is not a pass.
func TestAfterCommitProjectionAgainstRealPostgres(t *testing.T) {
	dsn := os.Getenv("TEI_STOCK_MOVEMENT_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_STOCK_MOVEMENT_PG_DSN is unset; the after-commit projection was not run")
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

	// The rule comes from the Workspace: the projection the declarations
	// promise, not a copy of them.
	loaded, err := workspace.Load("../../examples/stock-ledger")
	if err != nil {
		t.Fatalf("cannot load the stock ledger workspace: %v", err)
	}
	var rule semantic.EffectRule
	found := false
	for _, namespace := range loaded.World.Semantics {
		for _, r := range namespace.EffectRules {
			if r.ID == "stock.movement.projects_last_movement" {
				rule = r
				found = true
			}
		}
	}
	if !found {
		t.Fatalf("the Workspace declares no after-commit projection rule")
	}
	if rule.Stage != "after-commit" {
		t.Fatalf("rule %s runs at %q, want after-commit", rule.ID, rule.Stage)
	}

	// The unattended-run precondition: an after-commit effect that cannot be
	// observed stops the run, and a real observer lets it proceed. The World
	// carries its rules per namespace, so they are collected the same way the
	// projections collect them.
	var allRules []semantic.EffectRule
	for _, namespace := range loaded.World.Semantics {
		allRules = append(allRules, namespace.EffectRules...)
	}
	preconditions := execution.EffectPreconditions(allRules, nil)
	if reason := preconditions(sliceCapability); reason == "" {
		t.Fatal("an unobservable after-commit effect must stop an unattended run")
	}
	withObserver := execution.EffectPreconditions(allRules, lastMovementObserver{pool: pool, schema: schema})
	if reason := withObserver(sliceCapability); reason != "" {
		t.Fatalf("with an observer the run must proceed, got %q", reason)
	}

	// A movement is recorded through the boundary first: the derivation runs
	// after THIS transaction has committed.
	mov := movement{MovementID: 410, WarehouseID: 1, SKU: "SKU-A", Quantity: "3",
		Direction: "in", MovedOn: "2026-12-05"}
	movOut := record(ctx, runner, mov, readVersionFor(t, ctx, pool, schema, sliceResource))
	if movOut.Business != businessRecorded {
		t.Fatalf("the movement was not recorded: %+v", movOut)
	}
	if got := readLastMovementOn(t, ctx, pool, schema, 1, "SKU-A"); got != "" {
		t.Fatalf("before the derivation the projection is %q, want empty", got)
	}

	journalPath := filepath.Join(t.TempDir(), "effect-journal.jsonl")
	journal := effectlog.File{Path: journalPath}
	invoker := effectInvoker{runner: runner, pool: pool, schema: schema}
	rec, err := execution.RunEffect(ctx, invoker,
		lastMovementObserver{pool: pool, schema: schema, warehouseID: 1, sku: "SKU-A"},
		journal, sliceApplication, rule, nil, mov)
	if err != nil {
		t.Fatalf("RunEffect failed: %v", err)
	}
	if !rec.Succeeded || !rec.Observed {
		t.Fatalf("the derivation did not succeed and observe: %+v", rec)
	}
	records, err := journal.Records()
	if err != nil {
		t.Fatalf("cannot read the journal: %v", err)
	}
	if len(records) != 1 || !records[0].Succeeded || !records[0].Observed {
		t.Fatalf("journal=%+v", records)
	}
	// The projection is independently readable: the stock row now carries the
	// recorded movement's date.
	if got := readLastMovementOn(t, ctx, pool, schema, 1, "SKU-A"); got != "2026-12-05" {
		t.Fatalf("the projection is %q, want 2026-12-05", got)
	}

	// A derivation that cannot run is RECORDED, not rolled back into the
	// movement: the projection targets a stock row that does not exist, so
	// the journal carries the failure while the committed movement stays.
	stale := movement{MovementID: 411, WarehouseID: 1, SKU: "SKU-A", Quantity: "1",
		Direction: "out", MovedOn: "2026-12-06", ReservationID: 0}
	staleOut := record(ctx, runner, stale, readVersionFor(t, ctx, pool, schema, sliceResource))
	if staleOut.Business != businessRecorded {
		t.Fatalf("the second movement was not recorded: %+v", staleOut)
	}
	// The second movement's derivation targets an unknown warehouse/SKU pair.
	unknown := movement{MovementID: 411, WarehouseID: 9, SKU: "SKU-A", Quantity: "1",
		Direction: "in", MovedOn: "2026-12-06"}
	rec2, err := execution.RunEffect(ctx, invoker,
		lastMovementObserver{pool: pool, schema: schema, warehouseID: 9, sku: "SKU-A"},
		journal, sliceApplication, rule, nil, unknown)
	if err != nil {
		t.Fatalf("RunEffect with an unknown stock row returned an error; the journal carries it instead: %v", err)
	}
	if rec2.Succeeded {
		t.Fatalf("a projection onto an unknown stock row succeeded: %+v", rec2)
	}
	records, err = journal.Records()
	if err != nil {
		t.Fatalf("cannot read the journal: %v", err)
	}
	if len(records) != 2 {
		t.Fatalf("journal holds %d record(s), want 2", len(records))
	}
	if records[1].Succeeded || records[1].Observed {
		t.Fatalf("the failed derivation's journal record=%+v", records[1])
	}
	// The committed movements stay committed, and the projection keeps the
	// last value it could write (it lags until the next run).
	if onHand := readOnHand(t, ctx, pool, schema, "1/SKU-A"); onHand != "102" {
		t.Fatalf("on_hand=%q, want 102 (100 + 3 in - 1 out; the failed projection did not touch it)", onHand)
	}
	if got := readLastMovementOn(t, ctx, pool, schema, 1, "SKU-A"); got != "2026-12-05" {
		t.Fatalf("the stale projection is %q, want 2026-12-05 (it lags)", got)
	}
}

// lastMovementObserver observes the projection independently: it derives the
// expected value (the latest recorded movement's date for this warehouse and
// SKU) and compares it with what the stock row carries. It never reads the
// derivation's own report.
type lastMovementObserver struct {
	pool        *pgxpool.Pool
	schema      string
	warehouseID int64
	sku         string
}

func (o lastMovementObserver) ObserveEffect(ctx context.Context, then effectlog.Record) (bool, string, error) {
	var latest *string
	if err := o.pool.QueryRow(ctx,
		"SELECT max(moved_on)::text FROM "+o.schema+".stock_movements WHERE warehouse_id=$1 AND sku=$2",
		o.warehouseID, o.sku,
	).Scan(&latest); err != nil {
		return false, "", err
	}
	var got *string
	if err := o.pool.QueryRow(ctx,
		"SELECT last_movement_on::text FROM "+o.schema+".stock_items WHERE warehouse_id=$1 AND sku=$2",
		o.warehouseID, o.sku,
	).Scan(&got); err != nil {
		return false, "", err
	}
	trim := func(p *string) *string {
		if p == nil {
			return nil
		}
		t := strings.TrimSuffix(strings.TrimSpace(*p), ".")
		return &t
	}
	want := trim(latest)
	have := trim(got)
	if want == nil {
		return false, "no movement is recorded for this warehouse and SKU", nil
	}
	if have == nil || *have != *want {
		return false, "the projection does not yet carry the latest recorded movement's date", nil
	}
	return true, "", nil
}

// readLastMovementOn reads the projection column as date text (empty when
// NULL).
func readLastMovementOn(t *testing.T, ctx context.Context, pool *pgxpool.Pool, schema string, warehouseID int64, sku string) string {
	t.Helper()
	var got *string
	if err := pool.QueryRow(ctx,
		"SELECT last_movement_on::text FROM "+schema+".stock_items WHERE warehouse_id=$1 AND sku=$2",
		warehouseID, sku,
	).Scan(&got); err != nil {
		t.Fatalf("cannot read the projection of %d/%s: %v", warehouseID, sku, err)
	}
	if got == nil {
		return ""
	}
	return strings.TrimSuffix(strings.TrimSpace(*got), ".")
}
