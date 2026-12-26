package saveunit_test

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/saveunit"
	"tei/internal/semantic"
)

// receiptTestWorld is the smallest world a store needs to be built; this test
// only exercises the receipt journal, not a save.
type receiptTestWorld struct{}

func (receiptTestWorld) Semantics() []semantic.Namespace { return nil }

// The confirmed-result record of a save that carries an operation identity is
// written to a table the composition names. The store does not invent schema:
// ReceiptTableDDL is what a composition runs, and the recorder writes only to
// the table it was given.
//
// This is a REAL PostgreSQL round trip of the recorder. The ordering guarantee
// (refuse before write when no recorder exists; unknown effect when the record
// fails after commit) is fixed by the fake-store tests in
// receipt_contract_test.go, which do not need a database.
//
//	TEI_SAVEUNIT_PG_DSN='postgres://.../tei_saveunit_e2e?sslmode=disable' \
//	  TEI_SAVEUNIT_PG_CONFIRM_ISOLATED=tei_saveunit_e2e \
//	  go test ./internal/saveunit -run TestPostgresRecordsAConfirmedResult -v
func TestPostgresRecordsAConfirmedResult(t *testing.T) {
	dsn := os.Getenv("TEI_SAVEUNIT_PG_DSN")
	if dsn == "" {
		t.Skip("real PostgreSQL evidence unavailable: TEI_SAVEUNIT_PG_DSN unset")
	}
	if os.Getenv("TEI_SAVEUNIT_PG_CONFIRM_ISOLATED") != "tei_saveunit_e2e" {
		t.Fatal("refusing to create a receipt table without the explicit disposable database confirmation")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	ctx := context.Background()

	var current string
	if err := db.QueryRowContext(ctx, "select current_database()").Scan(&current); err != nil || current != "tei_saveunit_e2e" {
		t.Fatalf("isolated database check failed: actual=%q err=%v", current, err)
	}
	const table = saveunit.ReceiptTable("public.sl_receipts")
	if _, err := db.ExecContext(ctx, `DROP TABLE IF EXISTS public.sl_receipts`); err != nil {
		t.Fatalf("reset: %v", err)
	}
	ddl, err := saveunit.ReceiptTableDDL(table)
	if err != nil {
		t.Fatalf("build the receipt table DDL: %v", err)
	}
	if _, err := db.ExecContext(ctx, ddl); err != nil {
		t.Fatalf("create the receipt table: %v", err)
	}
	t.Cleanup(func() { _, _ = db.ExecContext(context.Background(), `DROP TABLE IF EXISTS public.sl_receipts`) })

	store, err := saveunit.NewPostgresStore(db, receiptTestWorld{}, []saveunit.PostgresStoreMapping{{
		Mapping: persistence.Mapping{
			ID: "receipt_probe", SemanticData: "probe.data", Table: "public.sl_unused",
			Columns:    []persistence.ColumnMapping{{Attribute: "probe.data.id", Column: "id", Storage: persistence.StorageInt64, Nullability: persistence.Required}},
			PrimaryKey: []core.CanonicalID{"probe.data.id"},
		},
		Key: []saveunit.KeyPart{{Label: "id", Attribute: "probe.data.id"}},
	}})
	if err != nil {
		t.Fatalf("build the store: %v", err)
	}
	recorder, err := store.WithReceipts(table)
	if err != nil {
		t.Fatalf("a store cannot carry the capability without a table: %v", err)
	}

	receipt := saveunit.SaveReceipt{
		OperationID: "op-receipt-1",
		Owner:       "worker-1",
		Generation:  7,
		Application: "order_entry",
		Pattern:     "order_entry.order_record",
		Applied:     []saveunit.AppliedChange{{Kind: saveunit.ChangeKindCreate, Data: "sales.order", Key: "order=1"}},
	}
	if err := recorder.RecordReceipt(ctx, receipt); err != nil {
		t.Fatalf("record the confirmed result: %v", err)
	}

	// Independent read: the record exists and names the operation.
	var owner, application, pattern string
	var generation int
	if err := db.QueryRowContext(ctx,
		`SELECT owner, generation, application, pattern FROM public.sl_receipts WHERE operation_id = $1`,
		receipt.OperationID).Scan(&owner, &generation, &application, &pattern); err != nil {
		t.Fatalf("independent read of the record: %v", err)
	}
	if owner != "worker-1" || generation != 7 || application != "order_entry" || pattern != "order_entry.order_record" {
		t.Fatalf("record content = %q/%d/%q/%q", owner, generation, application, pattern)
	}

	// One operation identity has one confirmed result: a replay cannot record a
	// second one, so a retry is forced to look the operation up.
	if err := recorder.RecordReceipt(ctx, receipt); err == nil {
		t.Fatal("a replay of the same operation recorded a second confirmed result")
	} else if !strings.Contains(err.Error(), "SAVE_RECEIPT_WRITE_FAILED") {
		t.Fatalf("a replay error does not name the write refusal: %v", err)
	}

	// 2. A retry looks the operation up instead of applying it again: the record
	// that exists is readable and carries the operation's identity and effect.
	looked, found, err := recorder.LookupReceipt(ctx, receipt.OperationID)
	if err != nil {
		t.Fatalf("look the operation up: %v", err)
	}
	if !found {
		t.Fatal("the recorded operation was not found by its identity")
	}
	if looked.OperationID != receipt.OperationID || looked.Owner != receipt.Owner ||
		looked.Application != receipt.Application || len(looked.Applied) != len(receipt.Applied) {
		t.Fatalf("looked-up receipt = %+v", looked)
	}
	if len(looked.Applied) != 1 || looked.Applied[0].Data != "sales.order" {
		t.Fatalf("the applied effect was not read back: %+v", looked.Applied)
	}

	// 3. A missing record is a state, not an error: a caller must be able to tell
	// "no record for this operation" from "the answer is not known yet".
	if _, found, err := recorder.LookupReceipt(ctx, "op-never-run"); err != nil || found {
		t.Fatalf("an unknown operation: found=%t err=%v", found, err)
	}

	// 4. A resumable attempt needs the nullable bytea column and a request. The
	// table made above has no such column until a deployment adds it.
	resumable := func(step, want string, request []byte) {
		t.Helper()
		bound, err := recorder.ForResumableAttempt(ctx, "op-resume", "worker-1", 1, request)
		var refused *saveunit.SaveError
		if want == "" {
			if err != nil || bound == nil {
				t.Fatalf("%s: store=%v err=%v, want a bound store", step, bound, err)
			}
		} else if bound != nil || !errors.As(err, &refused) || refused.Code != want {
			t.Fatalf("%s: store=%v err=%v, want %s and no store", step, bound, err, want)
		}
	}
	alter := func(statement string) {
		t.Helper()
		if _, err := db.ExecContext(ctx, `ALTER TABLE public.sl_receipts `+statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
	request := []byte(`{"id":"1"}`)
	resumable("no column", "SAVE_RECEIPT_UNAVAILABLE", request)
	alter(`ADD COLUMN resume_request text`)
	resumable("a column of another type", "SAVE_RECEIPT_UNAVAILABLE", request)
	alter(`DROP COLUMN resume_request`)
	resumable("a dropped column", "SAVE_RECEIPT_UNAVAILABLE", request)
	alter(`ADD COLUMN resume_request bytea`)
	resumable("no request", "SAVE_RECEIPT_UNAVAILABLE", nil)
	resumable("the column and a request", "", request)
	// The receipt recorded before the column existed holds no request to resume.
	if owner, held, err := recorder.ResumeRequest(ctx, receipt.OperationID, 1<<16); err != nil || owner != "" || held != nil {
		t.Fatalf("an earlier receipt offered a request: owner=%q request=%q err=%v", owner, held, err)
	}

	// A store without a receipt table cannot carry the capability at all, so the
	// Saver refuses before writing instead of failing after the commit.
	if _, err := store.WithReceipts(""); err == nil {
		t.Fatal("a store accepted the capability without a table")
	}

	t.Run("pending attempts", func(t *testing.T) { checkPendingReceiptPages(t, db, recorder) })
}

func checkPendingReceiptPages(t *testing.T, db *sql.DB, journal *saveunit.ReceiptableStore) {
	ctx := context.Background()
	const owner = "session-independent-owner"
	if _, err := db.Exec(`ALTER TABLE public.sl_receipts ADD COLUMN IF NOT EXISTS resume_request bytea`); err != nil {
		t.Fatal(err)
	}
	material := []byte("input")
	if _, err := journal.ForResumableAttempt(ctx, "v1", "attempt", 1, material); err != nil {
		t.Fatal(err)
	}
	if _, err := journal.ForPendingAttempt(ctx, "v2", "attempt", 1, material, owner); err == nil {
		t.Fatal("accepted a pending save without the column")
	}
	if _, err := db.Exec(`ALTER TABLE public.sl_receipts ADD COLUMN pending_owner text`); err != nil {
		t.Fatal(err)
	}
	if _, err := journal.ForPendingAttempt(ctx, "v2", "attempt", 1, material, owner); err != nil {
		t.Fatal(err)
	}

	// All candidates have the same timestamp. The 101 newest candidates
	// are denied and must not hide the 101 visible attempts behind them.
	if _, err := db.Exec(`INSERT INTO public.sl_receipts
		(operation_id,owner,generation,application,pattern,applied,resume_request,pending_owner)
		SELECT lpad(i::text,3,'0'),'attempt',1,'orders','edit','[]'::jsonb,$1,$2
		FROM generate_series(1,202) AS i`, material, owner); err != nil {
		t.Fatal(err)
	}
	allowed := func(id string) (bool, error) { return id <= "101", nil }
	ids, err := journal.PendingAttempts(ctx, owner, allowed)
	if err != nil || len(ids) != 100 || ids[0] != "101" || ids[99] != "002" {
		t.Fatalf("first page: %v err=%v", ids, err)
	}
	for i := 1; i < len(ids); i++ {
		if ids[i-1] <= ids[i] {
			t.Fatal("IDs missing or repeated", ids)
		}
	}
	if other, err := journal.PendingAttempts(ctx, "another owner", allowed); err != nil || other == nil || len(other) != 0 {
		t.Fatalf("other owner: %v err=%v", other, err)
	}
	receipt, found, err := journal.LookupReceipt(ctx, "101")
	if err != nil || !found {
		t.Fatal("lost receipt during discovery", err)
	}
	if ok, err := journal.AcknowledgeReceipt(ctx, receipt, []byte("changed"), owner); err != nil || ok {
		t.Fatal("accepted changed request", err)
	}
	if ok, err := journal.AcknowledgeReceipt(ctx, receipt, material, "another owner"); err != nil || ok {
		t.Fatal("accepted wrong index", err)
	}
	var before, after string
	readVersion := func(out *string) {
		if err := db.QueryRow(`SELECT ctid::text FROM public.sl_receipts WHERE operation_id='101'`).Scan(out); err != nil {
			t.Fatal(err)
		}
	}
	for _, version := range []*string{&before, &after} {
		if ok, err := journal.AcknowledgeReceipt(ctx, receipt, material, owner); err != nil || !ok {
			t.Fatal("acknowledgment failed", err)
		}
		readVersion(version)
	}
	if before != after {
		t.Fatal("acknowledgment retry rewrote the row")
	}
	ids, err = journal.PendingAttempts(ctx, owner, allowed)
	if err != nil || len(ids) != 100 || ids[0] != "100" || ids[99] != "001" {
		t.Fatalf("after acknowledgment: %v err=%v", ids, err)
	}
	if binding, raw, err := journal.ResumeRequest(ctx, "101", 100); err != nil || binding != "attempt" || string(raw) != "input" {
		t.Fatal("acknowledgment removed the original receipt", err)
	}
}
