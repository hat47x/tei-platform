package saveunit_test

import (
	"context"
	"database/sql"
	"os"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/saveunit"
)

// The #8096 owner-proxy proposal names a counterexample to reading a missing
// receipt as "the operation did not apply": a record lost after the commit
// leaves the rows confirmed while LookupReceipt answers found=false. This fixes
// that state on a REAL database, so the vocabulary cannot drift back to
// "found=false means not applied".
//
// The state is built deterministically: the save commits with its record, an
// independent read sees the row, and then the record is removed (the loss the
// proposal describes). What the test measures is the answer the caller gets
// afterwards, not how the loss happened.
//
//	TEI_SAVEUNIT_PG_DSN='postgres://.../tei_saveunit_e2e?sslmode=disable' \
//	  TEI_SAVEUNIT_PG_CONFIRM_ISOLATED=tei_saveunit_e2e \
//	  go test ./internal/saveunit -run TestARecordLostAfterCommitLeavesTheRowConfirmedAndTheLookupUnknown -v
func TestARecordLostAfterCommitLeavesTheRowConfirmedAndTheLookupUnknown(t *testing.T) {
	dsn := os.Getenv("TEI_SAVEUNIT_PG_DSN")
	if dsn == "" {
		t.Skip("real PostgreSQL evidence unavailable: TEI_SAVEUNIT_PG_DSN unset")
	}
	if os.Getenv("TEI_SAVEUNIT_PG_CONFIRM_ISOLATED") != "tei_saveunit_e2e" {
		t.Fatal("refusing to create fixture tables without the explicit disposable database confirmation")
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
	for _, ddl := range []string{
		`DROP TABLE IF EXISTS public.sl_lost_receipts`,
		`DROP TABLE IF EXISTS public.sl_lost_orders`,
		`CREATE TABLE public.sl_lost_orders (order_id bigint PRIMARY KEY, status text NOT NULL)`,
	} {
		if _, err := db.ExecContext(ctx, ddl); err != nil {
			t.Fatalf("fixture: %v", err)
		}
	}
	t.Cleanup(func() {
		_, _ = db.ExecContext(context.Background(), `DROP TABLE IF EXISTS public.sl_lost_receipts`)
		_, _ = db.ExecContext(context.Background(), `DROP TABLE IF EXISTS public.sl_lost_orders`)
	})

	const table = saveunit.ReceiptTable("public.sl_lost_receipts")
	ddl, err := saveunit.ReceiptTableDDL(table)
	if err != nil {
		t.Fatalf("build the receipt table DDL: %v", err)
	}
	if _, err := db.ExecContext(ctx, ddl); err != nil {
		t.Fatalf("create the receipt table: %v", err)
	}

	world := lostReceiptWorld{}
	store, err := saveunit.NewPostgresStore(db, world, []saveunit.PostgresStoreMapping{{
		Mapping: persistence.Mapping{
			ID: "lost.order", SemanticData: "lost.order", Table: "public.sl_lost_orders",
			Columns: []persistence.ColumnMapping{
				{Attribute: "lost.order.order_id", Column: "order_id", Storage: persistence.StorageInt64, Nullability: persistence.Required},
				{Attribute: "lost.order.status", Column: "status", Storage: persistence.StorageVarchar, Nullability: persistence.Required},
			},
			PrimaryKey: []core.CanonicalID{"lost.order.order_id"},
		},
		Key: []saveunit.KeyPart{{Label: "order_id", Attribute: "lost.order.order_id"}},
	}})
	if err != nil {
		t.Fatalf("build the store: %v", err)
	}
	recorder, err := store.WithReceipts(table)
	if err != nil {
		t.Fatalf("a store cannot carry the capability without a table: %v", err)
	}

	saver := saveunit.NewSaver(
		saveunit.WithStore(recorder),
		saveunit.WithUnitOfWork(recorder.UnitOfWork()),
	)
	const operationID = "op-lost-1"
	unit := &saveunit.SaveUnit{
		Application: "lost_app",
		Pattern:     "lost_app.record_order",
		OperationID: operationID,
		World:       world,
		Changes: []saveunit.EntityChange{{
			Data: "lost.order", Kind: saveunit.ChangeKindCreate, Key: lostKey("1"),
			Fields: saveunit.PatchSet{"lost.order.status": {Value: statusPointer("open")}},
		}},
	}
	if _, err := saver.Save(ctx, unit); err != nil {
		t.Fatalf("the receipt-carrying save was refused: %v", err)
	}

	// 1. The operation is confirmed and its record can be read.
	looked, found, err := recorder.LookupReceipt(ctx, operationID)
	if err != nil || !found {
		t.Fatalf("a committed operation with a record: found=%t err=%v", found, err)
	}
	if looked.OperationID != operationID {
		t.Fatalf("looked-up record = %+v", looked)
	}

	// 2. The record is lost (the state the #8096 proposal describes: the write
	// happened, the record did not survive).
	if _, err := db.ExecContext(ctx, `DELETE FROM public.sl_lost_receipts WHERE operation_id = $1`, operationID); err != nil {
		t.Fatalf("remove the record: %v", err)
	}

	// 3. The row is still confirmed: an independent read sees it.
	var status string
	if err := db.QueryRowContext(ctx, `SELECT status FROM public.sl_lost_orders WHERE order_id = 1`).Scan(&status); err != nil {
		t.Fatalf("independent read of the saved row: %v", err)
	}
	if status != "open" {
		t.Fatalf("saved row status = %q", status)
	}

	// 4. The lookup now answers found=false. That is `unknown`, not
	// `not-applied`: step 3 proves the effect is applied. A caller that read
	// this as "nothing happened" and resent would apply the operation twice.
	_, found, err = recorder.LookupReceipt(ctx, operationID)
	if err != nil {
		t.Fatalf("looking up after the record was lost returned an error, so the answer is not even 'unknown': %v", err)
	}
	if found {
		t.Fatal("the record was removed but the lookup still found it")
	}
	lateCopies(t, db, world)
}

// lateCopies sends one save twice under one attempt, with the row put back to
// the value it was decided on in between. The record refuses the second copy.
// Without the record only a row version can: values alone match again (#9415).
func lateCopies(t *testing.T, db *sql.DB, world lostReceiptWorld) {
	ctx := context.Background()
	const table = saveunit.ReceiptTable("public.sl_lost_receipts")
	for _, c := range []struct {
		name            string
		version, remove bool
		code, want      string
	}{
		{"record kept, no version", false, false, "SAVE_RECEIPT_WRITE_FAILED", "100/3"},
		{"record kept, version", true, false, "changed since it was read", "100/3"},
		{"record removed, version", true, true, "changed since it was read", "100/3"},
		{"record removed, no version", false, true, "", "110/3"},
	} {
		t.Run(c.name, func(t *testing.T) {
			exec := func(query string) {
				t.Helper()
				if _, err := db.ExecContext(ctx, query); err != nil {
					t.Fatal(err)
				}
			}
			exec(`DROP TABLE IF EXISTS public.sl_lost_orders`)
			exec(`CREATE TABLE public.sl_lost_orders (order_id bigint PRIMARY KEY, status text NOT NULL, row_version bigint NOT NULL)`)
			exec(`INSERT INTO public.sl_lost_orders VALUES (1, '100', 1)`)
			mapping := persistence.Mapping{
				ID: "lost.order", SemanticData: "lost.order", Table: "public.sl_lost_orders",
				Columns: []persistence.ColumnMapping{
					{Attribute: "lost.order.order_id", Column: "order_id", Storage: persistence.StorageInt64, Nullability: persistence.Required},
					{Attribute: "lost.order.status", Column: "status", Storage: persistence.StorageVarchar, Nullability: persistence.Required},
				},
				PrimaryKey: []core.CanonicalID{"lost.order.order_id"},
			}
			change := saveunit.EntityChange{Data: "lost.order", Kind: saveunit.ChangeKindUpdate, Key: lostKey("1"),
				Fields:        saveunit.PatchSet{"lost.order.status": {Value: statusPointer("110")}},
				ExpectedState: map[core.CanonicalID]string{"lost.order.status": "100"}}
			if c.version {
				mapping.Columns = append(mapping.Columns, persistence.ColumnMapping{Attribute: "lost.order.row_version", Column: "row_version", Storage: persistence.StorageInt64, Nullability: persistence.Required})
				mapping.VersionAttribute = "lost.order.row_version"
				change.ExpectedVersion = statusPointer("1")
			}
			store, err := saveunit.NewPostgresStore(db, world, []saveunit.PostgresStoreMapping{{Mapping: mapping,
				Key: []saveunit.KeyPart{{Label: "order_id", Attribute: "lost.order.order_id"}}}})
			if err != nil {
				t.Fatal(err)
			}
			receipts, err := store.WithReceipts(table)
			if err != nil {
				t.Fatal(err)
			}
			attempt := "late-" + c.name
			send := func() error {
				bound, err := receipts.ForAttempt(attempt, "owner", 1)
				if err != nil {
					t.Fatal(err)
				}
				_, err = saveunit.NewSaver(saveunit.WithStore(bound), saveunit.WithUnitOfWork(bound.UnitOfWork())).Save(ctx,
					&saveunit.SaveUnit{Application: "lost_app", Pattern: "lost_app.record_order", World: world, Changes: []saveunit.EntityChange{change}})
				return err
			}
			if err := send(); err != nil {
				t.Fatal("the first copy was refused:", err)
			}
			exec(`UPDATE public.sl_lost_orders SET status = '100', row_version = 3`)
			if c.remove {
				exec(`DELETE FROM public.sl_lost_receipts`)
			}
			err = send()
			var got string
			if scan := db.QueryRowContext(ctx, `SELECT status || '/' || row_version FROM public.sl_lost_orders`).Scan(&got); scan != nil {
				t.Fatal(scan)
			}
			if got != c.want || (err == nil) != (c.code == "") || (err != nil && !strings.Contains(err.Error(), c.code)) {
				t.Fatalf("the late copy: row=%s err=%v, want %s and %q", got, err, c.want, c.code)
			}
		})
	}
}

func lostKey(id string) string {
	return saveunit.EncodeKey(saveunit.KeyValue{Attribute: "lost.order.order_id", Value: id})
}
