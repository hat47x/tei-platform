package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"tei/internal/effectlog"
	"tei/internal/execution"
	"tei/internal/security/effectcommit"
	effectpostgres "tei/internal/security/effectcommit/postgres"
	"tei/internal/semantic"
	"tei/internal/workspace"
)

// TestCompensationAgainstRealPostgres measures the COMPENSATION as a business
// example: the stock ledger declares two after-commit effects on the same
// capability and the same data (the reorder hold and the safety hold), and
// when one of them fails, the product's CompensationsFor picks exactly the
// compensation rule — the release of the hold the other effect placed — and
// execution.Compensate runs it outside the transaction, journaled.
//
// The rules themselves are read from the Workspace's declarations, not rebuilt
// here: a test that constructed the rules would measure its own copy.
//
// A missing DSN skips the test; a skip is not a pass.
func TestCompensationAgainstRealPostgres(t *testing.T) {
	dsn := os.Getenv("TEI_STOCK_MOVEMENT_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_STOCK_MOVEMENT_PG_DSN is unset; the compensation was not run")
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

	// The rules come from the Workspace.
	loaded, err := workspace.Load("../../examples/stock-ledger")
	if err != nil {
		t.Fatalf("cannot load the stock ledger workspace: %v", err)
	}
	var allRules []semantic.EffectRule
	byID := map[string]semantic.EffectRule{}
	for _, namespace := range loaded.World.Semantics {
		allRules = append(allRules, namespace.EffectRules...)
		for _, r := range namespace.EffectRules {
			byID[string(r.ID)] = r
		}
	}
	reorder, ok := byID["stock.movement.reserves_reorder"]
	if !ok {
		t.Fatalf("the Workspace declares no reorder rule")
	}
	safety, ok := byID["stock.movement.reserves_safety"]
	if !ok {
		t.Fatalf("the Workspace declares no safety rule")
	}
	if _, ok := byID["stock.movement.releases_reorder"]; !ok {
		t.Fatalf("the Workspace declares no release compensation rule")
	}
	projects, ok := byID["stock.movement.projects_last_movement"]
	if !ok {
		t.Fatalf("the Workspace declares no projection rule")
	}

	// An outbound movement is recorded through the boundary first: the
	// after-commit effects run after THIS transaction has committed.
	mov := movement{MovementID: 500, WarehouseID: 1, SKU: "SKU-A", Quantity: "3",
		Direction: "out", MovedOn: "2026-12-06"}
	movOut := record(ctx, runner, mov, readVersionFor(t, ctx, pool, schema, sliceResource))
	if movOut.Business != businessRecorded {
		t.Fatalf("the movement was not recorded: %+v", movOut)
	}

	invoker := effectInvoker{runner: runner, pool: pool, schema: schema}
	journalPath := filepath.Join(t.TempDir(), "effect-journal.jsonl")
	journal := effectlog.File{Path: journalPath}

	// The reorder hold is placed after the commit: the hold exists, with the
	// quantity the invoker asked for, and the stock row's reserved moves.
	rec, err := execution.RunEffect(ctx, invoker, nil, journal, sliceApplication, reorder, nil, mov)
	if err != nil {
		t.Fatalf("RunEffect for the reorder hold failed: %v", err)
	}
	if !rec.Succeeded {
		t.Fatalf("the reorder hold did not succeed: %+v", rec)
	}
	if st := readReservationState(t, ctx, pool, schema, 10500); st != "placed" {
		t.Fatalf("the reorder hold is %q, want placed", st)
	}
	if reserved := readReserved(t, ctx, pool, schema, 1, "SKU-A"); reserved != "25" {
		t.Fatalf("reserved=%q, want 25 (the hold the reorder placed)", reserved)
	}

	// The safety hold REFUSES itself (its quantity is zero, which the owner
	// routine refuses as invalid input). RunEffect records the failure in the
	// journal and returns no error: a failed effect is a record, not a panic.
	recSafety, err := execution.RunEffect(ctx, invoker, nil, journal, sliceApplication, safety, nil, mov)
	if err != nil {
		t.Fatalf("RunEffect must record the failure instead of returning it: %v", err)
	}
	if recSafety.Succeeded {
		t.Fatalf("the safety hold succeeded although its payload is refused: %+v", recSafety)
	}

	// CompensationsFor picks exactly the release rule: the failed effect's
	// capability and data name it. The projection's failure would pick
	// nothing — its data is the stock item, not the reservation.
	picked := execution.CompensationsFor(allRules, safety)
	if len(picked) != 1 || picked[0].ID != "stock.movement.releases_reorder" {
		t.Fatalf("CompensationsFor=%+v, want exactly the release rule", picked)
	}
	if got := execution.CompensationsFor(allRules, projects); len(got) != 0 {
		t.Fatalf("the projection's failure picked %+v; a different data names no compensation", got)
	}
	if !execution.NeedsCompensation(safety) {
		t.Fatal("the safety rule declares on-failure compensate")
	}
	if execution.NeedsCompensation(projects) {
		t.Fatal("the projection declares no compensation")
	}

	// The compensation runs outside the transaction and releases the hold the
	// reorder placed. The journal now carries all three records.
	records, err := execution.Compensate(ctx, invoker, nil, journal, sliceApplication, allRules, safety, nil, mov)
	if err != nil {
		t.Fatalf("Compensate failed: %v", err)
	}
	if len(records) != 1 || !records[0].Succeeded {
		t.Fatalf("the compensation's records=%+v", records)
	}
	if st := readReservationState(t, ctx, pool, schema, 10500); st != "cancelled" {
		t.Fatalf("the reorder hold is %q, want cancelled (the compensation released it)", st)
	}
	if reserved := readReserved(t, ctx, pool, schema, 1, "SKU-A"); reserved != "0" {
		t.Fatalf("reserved=%q, want 0 (the hold left)", reserved)
	}

	// The journal carries the whole story: the reorder succeeded, the safety
	// hold failed, the release succeeded.
	jr, err := journal.Records()
	if err != nil {
		t.Fatalf("cannot read the journal: %v", err)
	}
	if len(jr) != 3 {
		t.Fatalf("journal holds %d record(s), want 3", len(jr))
	}
	if !jr[0].Succeeded || jr[1].Succeeded || !jr[2].Succeeded {
		t.Fatalf("journal=%+v", jr)
	}
	if jr[0].Stage != "after-commit" || jr[2].Stage != "compensation" {
		t.Fatalf("journal stages=%+v", jr)
	}
}
