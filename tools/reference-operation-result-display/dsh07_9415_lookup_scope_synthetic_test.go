package operationresultdisplay_test

import (
	"context"
	"database/sql"
	"os"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	"tei/internal/command"
	"tei/internal/receiptjournal"
	"tei/internal/security/effectcommit/submit"
	ord "tei/tools/reference-operation-result-display"
)

// This is an executable oracle for the display half of #9415. It does not
// implement the result inquiry or change a product boundary. Two real isolated
// databases supply the found/missing receipts; the test-only descriptor carries
// the original attempt fields which a lookup has to restore before it may
// interpret a record. An outcome that does not prove the original target stays
// unknown, and no path offers a resend.
type dsh079415Descriptor struct {
	db            string
	requestDigest string
	targetKey     string
	generation    int
}

// dsh079415Verdict is the acceptance rule being checked, not product code.
// A lookup answer is evidence only for the same database, target, generation
// and request digest. A wrong-scope "not found" is not NotRecorded; a same-ID
// record in another database (or for a different request) is not Replayed.
func dsh079415Verdict(a dsh079415Descriptor, db, targetKey string, generation int,
	found bool, rec receiptjournal.Receipt) submit.Outcome {
	out := submit.Outcome{Disposition: submit.Uncertain, OperationID: "dsh07-9415-op-1"}
	if db != a.db || targetKey != a.targetKey || generation != a.generation {
		return out
	}
	if !found {
		out.Disposition = submit.NotRecorded
		return out
	}
	if rec.OperationID != "dsh07-9415-op-1" || rec.RequestDigest != a.requestDigest {
		return out
	}
	out.Disposition = submit.Replayed
	return out
}

func dsh079415Open(t *testing.T, env string) *sql.DB {
	t.Helper()
	dsn := os.Getenv(env)
	if dsn == "" {
		t.Skipf("%s is unset; the two-database #9415 control was not run", env)
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	var current string
	if err := db.QueryRow(`select current_database()`).Scan(&current); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(current, "dsh07_9415_") {
		t.Fatalf("refusing to modify %q: this test requires an explicitly named dsh07_9415_* database", current)
	}
	return db
}

func dsh079415ReceiptTable(t *testing.T, db *sql.DB) receiptjournal.Table {
	t.Helper()
	table, err := receiptjournal.New("public.dsh07_9415_receipts")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`DROP TABLE IF EXISTS public.dsh07_9415_receipts`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(table.DDL()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = db.Exec(`DROP TABLE IF EXISTS public.dsh07_9415_receipts`)
	})
	return table
}

func dsh079415Clear(t *testing.T, db *sql.DB) {
	t.Helper()
	if _, err := db.Exec(`DELETE FROM public.dsh07_9415_receipts`); err != nil {
		t.Fatal(err)
	}
}

func dsh079415Record(t *testing.T, db *sql.DB, table receiptjournal.Table, rec receiptjournal.Receipt) {
	t.Helper()
	ctx := context.Background()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := table.Record(ctx, tx, rec); err != nil {
		_ = tx.Rollback()
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
}

func dsh079415Find(t *testing.T, db *sql.DB, table receiptjournal.Table, op string) (receiptjournal.Receipt, bool) {
	t.Helper()
	rec, found, err := table.Find(context.Background(), db, op)
	if err != nil {
		t.Fatal(err)
	}
	return rec, found
}

func dsh079415View(t *testing.T, out submit.Outcome, lookupAvailable bool) ord.View {
	t.Helper()
	outcopy := out
	view, err := ord.Classify(ord.Evidence{Outcome: &outcopy, OperationID: outcopy.OperationID, LookupAvailable: lookupAvailable})
	if err != nil {
		t.Fatal(err)
	}
	return view
}

func dsh079415Check(t *testing.T, view ord.View, category ord.Category, write ord.WriteState, resend ord.Resend, lookupUnavailable bool) {
	t.Helper()
	if view.Category != category || view.Write != write || view.Resend != resend || view.ResendAllowed || view.LookupUnavailable != lookupUnavailable {
		t.Fatalf("view = category=%s write=%s resend=%s allowed=%t lookupUnavailable=%t; want %s %s %s false %t (%+v)",
			view.Category, view.Write, view.Resend, view.ResendAllowed, view.LookupUnavailable, category, write, resend, lookupUnavailable, view)
	}
}

func TestDSH07Issue9415LookupScopeSyntheticControl(t *testing.T) {
	original := dsh079415Open(t, "TEI_9415_ORIGINAL_DSN")
	other := dsh079415Open(t, "TEI_9415_OTHER_DSN")
	originalTable := dsh079415ReceiptTable(t, original)
	otherTable := dsh079415ReceiptTable(t, other)
	clear := func() {
		dsh079415Clear(t, original)
		dsh079415Clear(t, other)
	}

	const operationID = "dsh07-9415-op-1"
	const requestDigest = "sha256:9415-original-request"
	const targetKey = "sales.order#1001"
	const generation = 1
	attempt := dsh079415Descriptor{db: "original", requestDigest: requestDigest, targetKey: targetKey, generation: generation}

	t.Run("other database, absent", func(t *testing.T) {
		clear()
		_, found := dsh079415Find(t, other, otherTable, operationID)
		if found {
			t.Fatal("the other database unexpectedly has the operation record")
		}
		// A missing receipt in the other database is not NotRecorded for the original.
		dsh079415Check(t, dsh079415View(t, dsh079415Verdict(attempt, "other", targetKey, generation, false, receiptjournal.Receipt{}), true),
			ord.CategoryOutcomeUnknown, ord.WriteUnknown, ord.ResendAfterLookup, false)
	})

	t.Run("other database, same operation id", func(t *testing.T) {
		clear()
		dsh079415Record(t, other, otherTable, receiptjournal.Receipt{OperationID: operationID, RequestDigest: requestDigest, Outcome: "saved"})
		rec, found := dsh079415Find(t, other, otherTable, operationID)
		if !found || rec.OperationID != operationID || rec.RequestDigest != requestDigest {
			t.Fatalf("the other database fixture did not hold the same-id record: found=%t rec=%+v", found, rec)
		}
		// The returned record is real, but the answer is for another database.
		dsh079415Check(t, dsh079415View(t, dsh079415Verdict(attempt, "other", targetKey, generation, found, rec), true),
			ord.CategoryOutcomeUnknown, ord.WriteUnknown, ord.ResendAfterLookup, false)
		// Counterexample: treating this same-id answer as a Replayed outcome
		// would promote it to WriteAppliedConfirmed for an operation on the
		// original database. The scoped rule above must reject that.
		if bad := dsh079415View(t, submit.Outcome{Disposition: submit.Replayed, OperationID: operationID}, false); bad.Write != ord.WriteAppliedConfirmed {
			t.Fatalf("the unsafe same-id interpretation did not demonstrate the hazard: %+v", bad)
		}
	})

	t.Run("original database, record absent", func(t *testing.T) {
		clear()
		_, found := dsh079415Find(t, original, originalTable, operationID)
		if found {
			t.Fatal("the original database unexpectedly has the operation record")
		}
		out := dsh079415Verdict(attempt, "original", targetKey, generation, false, receiptjournal.Receipt{})
		view := dsh079415View(t, out, true)
		dsh079415Check(t, view, ord.CategoryLookupNotRecorded, ord.WriteNotEstablished, ord.ResendAfterReread, false)

		// The same target can begin the result inquiry of its unknown operation;
		// the lookup result never enables resend.
		screen := ord.NewScreen(targetKey, "other-row")
		if !screen.Select(targetKey) || !screen.BeginOperation(operationID, targetKey) {
			t.Fatal("could not start the selected operation")
		}
		unknown := dsh079415View(t, submit.Outcome{Disposition: submit.Uncertain, OperationID: operationID}, true)
		if !screen.ReceiveResult(operationID, unknown) || screen.CanResend(operationID) {
			t.Fatal("unknown outcome offered a resend or was not recorded")
		}
		if !screen.BeginLookup(operationID, targetKey) {
			t.Fatal("a lookup offered by the unknown view was refused for its own target")
		}
		if !screen.ReceiveLookupResult(operationID, view) || screen.CanResend(operationID) {
			t.Fatal("lookup-not-recorded enabled resend or was not recorded")
		}
	})

	t.Run("original database, matching record", func(t *testing.T) {
		clear()
		dsh079415Record(t, original, originalTable, receiptjournal.Receipt{OperationID: operationID, RequestDigest: requestDigest, Outcome: "saved"})
		rec, found := dsh079415Find(t, original, originalTable, operationID)
		if !found {
			t.Fatal("the original receipt was not found")
		}
		view := dsh079415View(t, dsh079415Verdict(attempt, "original", targetKey, generation, found, rec), false)
		dsh079415Check(t, view, ord.CategoryReplayed, ord.WriteAppliedConfirmed, ord.ResendNever, false)
	})

	t.Run("original database, same id for a different input", func(t *testing.T) {
		clear()
		dsh079415Record(t, original, originalTable, receiptjournal.Receipt{OperationID: operationID, RequestDigest: "sha256:9415-different-request", Outcome: "saved"})
		rec, found := dsh079415Find(t, original, originalTable, operationID)
		if !found || rec.RequestDigest == requestDigest {
			t.Fatal("the mismatching-input fixture is not different")
		}
		dsh079415Check(t, dsh079415View(t, dsh079415Verdict(attempt, "original", targetKey, generation, found, rec), true),
			ord.CategoryOutcomeUnknown, ord.WriteUnknown, ord.ResendAfterLookup, false)
	})

	t.Run("wrong generation or target", func(t *testing.T) {
		clear()
		dsh079415Record(t, original, originalTable, receiptjournal.Receipt{OperationID: operationID, RequestDigest: requestDigest, Outcome: "saved"})
		rec, found := dsh079415Find(t, original, originalTable, operationID)
		if !found {
			t.Fatal("the fixture record was not found")
		}
		dsh079415Check(t, dsh079415View(t, dsh079415Verdict(attempt, "original", targetKey, generation+1, found, rec), true),
			ord.CategoryOutcomeUnknown, ord.WriteUnknown, ord.ResendAfterLookup, false)
		dsh079415Check(t, dsh079415View(t, dsh079415Verdict(attempt, "original", "sales.order#1002", generation, found, rec), true),
			ord.CategoryOutcomeUnknown, ord.WriteUnknown, ord.ResendAfterLookup, false)
	})

	t.Run("lookup permission revoked", func(t *testing.T) {
		view := dsh079415View(t, submit.Outcome{Disposition: submit.Uncertain, OperationID: operationID}, false)
		dsh079415Check(t, view, ord.CategoryOutcomeUnknown, ord.WriteUnknown, ord.ResendNever, true)
		if view.Action != ord.ActionLookupUnavailable || view.ResendAllowed {
			t.Fatalf("a revoked lookup entry left an action or resend: %+v", view)
		}
	})

	t.Run("original attempt and generation are restored without replay", func(t *testing.T) {
		life := command.NewLifecycle()
		if _, err := life.Dispatch(operationID, "owner-a", generation); err != nil {
			t.Fatal(err)
		}
		if err := life.MarkUnknown(operationID, "owner-a", generation, "response lost after dispatch"); err != nil {
			t.Fatal(err)
		}
		restored := command.LifecycleFromAttempts(life.Attempts())
		got, ok := restored.Attempt(operationID)
		if !ok || got.CommandID != operationID || got.Owner != "owner-a" || got.Generation != generation || got.Stage != command.StageUnknown {
			t.Fatalf("the original attempt was not restored: ok=%t attempt=%+v", ok, got)
		}
		if restored.MayReplay(operationID) {
			t.Fatal("the restored unknown attempt offered a replay")
		}
		if _, err := restored.Dispatch(operationID, "owner-a", generation); err == nil {
			t.Fatal("the same owner/generation could be re-dispatched after unknown")
		}
	})
}
