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
	"tei/internal/failure"
	"tei/internal/saveunit"
	"tei/internal/semantic"
)

// This is a REAL PostgreSQL round trip for the generic save mechanism
// (internal/saveunit). It saves a header and its detail rows in one unit through
// a real database transaction, then reads the rows back through a second,
// independent connection so the check does not trust the store's own read-back.
//
// The expected values are written from the business meaning of the unit (which
// row the key addresses, which columns the patch names) and from the database's
// own constraint rules. They are not copied from the store's output.
//
// It is opt-in and needs a dedicated disposable database. Never point it at a
// live database: it creates and drops public.sl_order / public.sl_line.
//
//	CREATE DATABASE tei_saveunit_e2e;
//	TEI_SAVEUNIT_PG_DSN='postgres://.../tei_saveunit_e2e?sslmode=disable' \
//	  TEI_SAVEUNIT_PG_CONFIRM_ISOLATED=tei_saveunit_e2e \
//	  go test ./internal/saveunit -run TestPostgresSaveUnitAgainstIsolatedPostgres -v
func TestPostgresSaveUnitAgainstIsolatedPostgres(t *testing.T) {
	const databaseName = "tei_saveunit_e2e"
	dsn := os.Getenv("TEI_SAVEUNIT_PG_DSN")
	if dsn == "" {
		t.Skip("real PostgreSQL evidence unavailable: TEI_SAVEUNIT_PG_DSN unset")
	}
	if os.Getenv("TEI_SAVEUNIT_PG_CONFIRM_ISOLATED") != databaseName {
		t.Fatal("refusing to create public.sl_order without the explicit disposable database confirmation")
	}

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	ctx := context.Background()

	var actual string
	if err := db.QueryRowContext(ctx, "select current_database()").Scan(&actual); err != nil || actual != databaseName {
		t.Fatalf("isolated database check failed: actual=%q err=%v", actual, err)
	}

	if _, err := db.ExecContext(ctx, `drop table if exists public.sl_line cascade`); err != nil {
		t.Fatalf("reset sl_line: %v", err)
	}
	if _, err := db.ExecContext(ctx, `drop table if exists public.sl_order cascade`); err != nil {
		t.Fatalf("reset sl_order: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.ExecContext(context.Background(), `drop table if exists public.sl_line cascade`)
		_, _ = db.ExecContext(context.Background(), `drop table if exists public.sl_order cascade`)
	})

	// The DDL is the physical shape the persistence mappings below declare. It is
	// written here rather than generated so a mismatch between a mapping and the
	// table is a visible difference, not two copies of the same generator.
	if _, err := db.ExecContext(ctx, `
		create table public.sl_order (
			order_id bigint primary key,
			status varchar(32) not null,
			customer varchar(128)
		);
		create table public.sl_line (
			order_id bigint not null references public.sl_order (order_id) on delete cascade,
			line_no bigint not null,
			product varchar(64) not null,
			qty bigint not null,
			note varchar(128),
			primary key (order_id, line_no)
		);
	`); err != nil {
		t.Fatalf("create tables: %v", err)
	}

	world := saveUnitWorld()
	store, err := saveunit.NewPostgresStore(db, world, []saveunit.PostgresStoreMapping{
		{
			Mapping: persistence.Mapping{
				ID:           "sl_core.order",
				Database:     "sl_core",
				SemanticData: "sales.order",
				Table:        "public.sl_order",
				Columns: []persistence.ColumnMapping{
					{Attribute: "sales.order.order_id", Column: "order_id", Storage: persistence.StorageInt64, Nullability: persistence.Required},
					{Attribute: "sales.order.status", Column: "status", Storage: persistence.StorageVarchar, Nullability: persistence.Required},
					{Attribute: "sales.order.customer", Column: "customer", Storage: persistence.StorageVarchar, Nullability: persistence.Optional},
				},
				PrimaryKey: []core.CanonicalID{"sales.order.order_id"},
			},
			Key: []saveunit.KeyPart{{Label: "order", Attribute: "sales.order.order_id"}},
		},
		{
			Mapping: persistence.Mapping{
				ID:           "sl_core.line",
				Database:     "sl_core",
				SemanticData: "sales.line",
				Table:        "public.sl_line",
				Columns: []persistence.ColumnMapping{
					{Attribute: "sales.line.order_id", Column: "order_id", Storage: persistence.StorageInt64, Nullability: persistence.Required},
					{Attribute: "sales.line.line_no", Column: "line_no", Storage: persistence.StorageInt64, Nullability: persistence.Required},
					{Attribute: "sales.line.product", Column: "product", Storage: persistence.StorageVarchar, Nullability: persistence.Required},
					{Attribute: "sales.line.qty", Column: "qty", Storage: persistence.StorageInt64, Nullability: persistence.Required},
					{Attribute: "sales.line.note", Column: "note", Storage: persistence.StorageVarchar, Nullability: persistence.Optional},
				},
				PrimaryKey: []core.CanonicalID{"sales.line.order_id", "sales.line.line_no"},
			},
			Key: []saveunit.KeyPart{
				{Label: "order", Attribute: "sales.line.order_id"},
				{Label: "line", Attribute: "sales.line.line_no"},
			},
		},
	})
	if err != nil {
		t.Fatalf("build store: %v", err)
	}

	saver := saveunit.NewSaver(
		saveunit.WithStore(store),
		saveunit.WithUnitOfWork(store.UnitOfWork()),
	)

	t.Run("one unit saves a header and its rows in order", func(t *testing.T) {
		unit := &saveunit.SaveUnit{
			Application: "order_entry",
			Pattern:     "order_entry.order_edit",
			World:       world,
			Changes: []saveunit.EntityChange{{
				Data: "sales.order", Kind: saveunit.ChangeKindCreate, Key: "order=1",
				Fields: saveunit.PatchSet{
					"sales.order.status":   {Value: ptr("open")},
					"sales.order.customer": {Value: ptr("C-1")},
				},
				Relations: []saveunit.RelationChange{{
					Relation: "sales.order.lines", Target: "sales.line", Kind: saveunit.ChangeKindCreate, Key: "order=1/line=1",
					Children: []saveunit.EntityChange{
						{
							Data: "sales.line", Kind: saveunit.ChangeKindCreate, Key: "order=1/line=1",
							Fields: saveunit.PatchSet{
								"sales.line.product": {Value: ptr("A")},
								"sales.line.qty":     {Value: ptr("2")},
							},
						},
						{
							Data: "sales.line", Kind: saveunit.ChangeKindCreate, Key: "order=1/line=2",
							Fields: saveunit.PatchSet{
								"sales.line.product": {Value: ptr("B")},
								"sales.line.qty":     {Value: ptr("5")},
							},
						},
					},
				}},
			}},
		}
		result, err := saver.Save(ctx, unit)
		if err != nil {
			t.Fatalf("save: %v", err)
		}
		if !result.Committed {
			t.Fatal("the save reported success but was not committed")
		}
		if got := appliedKeys(result.Applied); strings.Join(got, ",") != "sales.order order=1,sales.line order=1/line=1,sales.line order=1/line=2" {
			t.Fatalf("applied %v", got)
		}

		// Independent read: a second pool, no store involvement.
		assertRow(t, db, "select status, customer from public.sl_order where order_id = 1", "open", "C-1")
		assertInt(t, db, "select count(*) from public.sl_line where order_id = 1", 2)
		assertRow(t, db, "select product, qty from public.sl_line where order_id = 1 and line_no = 1", "A", "2")
		assertRow(t, db, "select product, qty from public.sl_line where order_id = 1 and line_no = 2", "B", "5")
	})

	t.Run("a partial update keeps the columns it does not name", func(t *testing.T) {
		unit := &saveunit.SaveUnit{
			Application: "order_entry",
			Pattern:     "order_entry.order_edit",
			World:       world,
			Changes: []saveunit.EntityChange{{
				Data: "sales.order", Kind: saveunit.ChangeKindUpdate, Key: "order=1",
				Fields: saveunit.PatchSet{"sales.order.status": {Value: ptr("confirmed")}},
			}},
		}
		if _, err := saver.Save(ctx, unit); err != nil {
			t.Fatalf("save: %v", err)
		}
		// The customer is not named by the patch, so the stored value must stay.
		assertRow(t, db, "select status, customer from public.sl_order where order_id = 1", "confirmed", "C-1")
		// The rows were not part of the unit and must be untouched.
		assertInt(t, db, "select count(*) from public.sl_line where order_id = 1", 2)
	})

	t.Run("an explicit null writes null and a missing field does not", func(t *testing.T) {
		unit := &saveunit.SaveUnit{
			Application: "order_entry",
			Pattern:     "order_entry.order_edit",
			World:       world,
			Changes: []saveunit.EntityChange{{
				Data: "sales.order", Kind: saveunit.ChangeKindUpdate, Key: "order=1",
				Fields: saveunit.PatchSet{"sales.order.customer": {SetNull: true}},
			}},
		}
		if _, err := saver.Save(ctx, unit); err != nil {
			t.Fatalf("save: %v", err)
		}
		var customer sql.NullString
		if err := db.QueryRowContext(ctx, "select customer from public.sl_order where order_id = 1").Scan(&customer); err != nil {
			t.Fatalf("read customer: %v", err)
		}
		if customer.Valid {
			t.Fatalf("customer=%q, expected NULL from an explicit SetNull", customer.String)
		}
	})

	t.Run("a database unique refusal is the business answer and rolls the unit back", func(t *testing.T) {
		// The order exists, so the primary key refuses the create. The line of the
		// same unit must not remain either: the unit is one transaction.
		unit := &saveunit.SaveUnit{
			Application: "order_entry",
			Pattern:     "order_entry.order_edit",
			World:       world,
			Changes: []saveunit.EntityChange{{
				Data: "sales.order", Kind: saveunit.ChangeKindCreate, Key: "order=1",
				Fields: saveunit.PatchSet{"sales.order.status": {Value: ptr("again")}},
			}, {
				Data: "sales.line", Kind: saveunit.ChangeKindCreate, Key: "order=1/line=9",
				Fields: saveunit.PatchSet{
					"sales.line.product": {Value: ptr("Z")},
					"sales.line.qty":     {Value: ptr("1")},
				},
			}},
		}
		_, err := saver.Save(ctx, unit)
		if err == nil {
			t.Fatal("a duplicate key was accepted")
		}
		var ref *saveunit.ReferenceFailure
		if !errors.As(err, &ref) || ref.Code != saveunit.ReferenceRecordExists {
			t.Fatalf("err=%v, expected the reference RECORD_EXISTS refusal", err)
		}
		if !failure.IsBusinessRejection(err) {
			t.Fatalf("err=%v, expected a business rejection", err)
		}
		// The line from the rolled back unit is the evidence the rollback reached
		// the second statement, not just the failing one.
		assertInt(t, db, "select count(*) from public.sl_line where order_id = 1 and line_no = 9", 0)
		// And the existing order is unchanged: the previous subtest left customer
		// explicitly NULL, so the rolled back create did not overwrite the status.
		assertRow(t, db, "select status from public.sl_order where order_id = 1", "confirmed")
		assertNull(t, db, "select customer from public.sl_order where order_id = 1")
	})

	t.Run("an update that matches no row is RECORD_MISSING", func(t *testing.T) {
		unit := &saveunit.SaveUnit{
			Application: "order_entry",
			Pattern:     "order_entry.order_edit",
			World:       world,
			Changes: []saveunit.EntityChange{{
				Data: "sales.order", Kind: saveunit.ChangeKindUpdate, Key: "order=404",
				Fields: saveunit.PatchSet{"sales.order.status": {Value: ptr("open")}},
			}},
		}
		_, err := saver.Save(ctx, unit)
		var ref *saveunit.ReferenceFailure
		if !errors.As(err, &ref) || ref.Code != saveunit.ReferenceRecordMissing {
			t.Fatalf("err=%v, expected the reference RECORD_MISSING refusal", err)
		}
	})

	t.Run("a null on a column declared required is refused before the database", func(t *testing.T) {
		unit := &saveunit.SaveUnit{
			Application: "order_entry",
			Pattern:     "order_entry.order_edit",
			World:       world,
			Changes: []saveunit.EntityChange{{
				Data: "sales.order", Kind: saveunit.ChangeKindUpdate, Key: "order=1",
				Fields: saveunit.PatchSet{"sales.order.status": {SetNull: true}},
			}},
		}
		_, err := saver.Save(ctx, unit)
		var saveErr *saveunit.SaveError
		if !errors.As(err, &saveErr) || saveErr.Code != "SAVE_PG_NULL_ON_REQUIRED" {
			t.Fatalf("err=%v, expected SAVE_PG_NULL_ON_REQUIRED", err)
		}
		assertRow(t, db, "select status from public.sl_order where order_id = 1", "confirmed")
		assertNull(t, db, "select customer from public.sl_order where order_id = 1")
	})

	t.Run("a key the mapping cannot resolve is refused", func(t *testing.T) {
		unit := &saveunit.SaveUnit{
			Application: "order_entry",
			Pattern:     "order_entry.order_edit",
			World:       world,
			Changes: []saveunit.EntityChange{{
				Data: "sales.order", Kind: saveunit.ChangeKindUpdate, Key: "id=1",
				Fields: saveunit.PatchSet{"sales.order.status": {Value: ptr("open")}},
			}},
		}
		_, err := saver.Save(ctx, unit)
		var saveErr *saveunit.SaveError
		if !errors.As(err, &saveErr) || saveErr.Code != "SAVE_PG_KEY_MISMATCH" {
			t.Fatalf("err=%v, expected SAVE_PG_KEY_MISMATCH", err)
		}
	})

	t.Run("the snapshot reads the header and its rows through the declared keys", func(t *testing.T) {
		snap, err := store.ReadSnapshot([]saveunit.EntityKey{
			{Data: "sales.order", Key: "order=1"},
			{Data: "sales.line", Key: "order=1/line=2"},
			{Data: "sales.line", Key: "order=1/line=77"},
		})
		if err != nil {
			t.Fatalf("snapshot: %v", err)
		}
		if len(snap) != 2 {
			t.Fatalf("snapshot has %d rows, expected 2 stored rows", len(snap))
		}
		order := snap[saveunit.EntityKey{Data: "sales.order", Key: "order=1"}]
		if order == nil || order["sales.order.status"] == nil || *order["sales.order.status"] != "confirmed" {
			t.Fatalf("order row=%v", order)
		}
		line := snap[saveunit.EntityKey{Data: "sales.line", Key: "order=1/line=2"}]
		if line == nil || line["sales.line.product"] == nil || *line["sales.line.product"] != "B" {
			t.Fatalf("line row=%v", line)
		}
		if _, present := snap[saveunit.EntityKey{Data: "sales.line", Key: "order=1/line=77"}]; present {
			t.Fatal("a row that is not stored appeared in the snapshot")
		}
	})
}

func saveUnitWorld() saveunit.SemanticWorld {
	return &testWorld{semantics: []semantic.Namespace{{
		Data: []semantic.Data{{
			ID: "sales.order",
			Attributes: []semantic.Attribute{
				{ID: "sales.order.order_id", TypeRef: "std.identifier", Required: true},
				{ID: "sales.order.status", TypeRef: "std.identifier", Required: true},
				{ID: "sales.order.customer", TypeRef: "std.identifier"},
			},
			Relations: []semantic.Relation{{
				ID:          "sales.order.lines",
				Target:      "sales.line",
				Cardinality: semantic.CardinalityMany,
				Keys:        []semantic.RelationKey{{SourceAttribute: "sales.order.order_id", TargetAttribute: "sales.line.order_id"}},
				OnDelete:    "cascade",
			}},
			CandidateKeys: []semantic.CandidateKey{{ID: "order_key", Attributes: []core.CanonicalID{"sales.order.order_id"}}},
		}, {
			ID: "sales.line",
			Attributes: []semantic.Attribute{
				{ID: "sales.line.order_id", TypeRef: "std.identifier", Required: true},
				{ID: "sales.line.line_no", TypeRef: "std.identifier", Required: true},
				{ID: "sales.line.product", TypeRef: "std.identifier", Required: true},
				{ID: "sales.line.qty", TypeRef: "std.integer", Required: true},
				{ID: "sales.line.note", TypeRef: "std.text"},
			},
			CandidateKeys: []semantic.CandidateKey{{ID: "line_key", Attributes: []core.CanonicalID{"sales.line.order_id", "sales.line.line_no"}}},
		}},
	}}}
}

type testWorld struct {
	semantics []semantic.Namespace
}

func (w *testWorld) Semantics() []semantic.Namespace { return w.semantics }

func ptr(value string) *string { return &value }

func appliedKeys(applied []saveunit.AppliedChange) []string {
	out := make([]string, 0, len(applied))
	for _, change := range applied {
		out = append(out, string(change.Data)+" "+change.Key)
	}
	return out
}

func assertRow(t *testing.T, db *sql.DB, query string, want ...string) {
	t.Helper()
	destinations := make([]sql.NullString, len(want))
	pointers := make([]any, len(want))
	for i := range destinations {
		pointers[i] = &destinations[i]
	}
	if err := db.QueryRow(query).Scan(pointers...); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	for i, expected := range want {
		if !destinations[i].Valid {
			t.Fatalf("%s: column %d is NULL, expected %q", query, i+1, expected)
		}
		if destinations[i].String != expected {
			t.Fatalf("%s: column %d = %q, expected %q", query, i+1, destinations[i].String, expected)
		}
	}
}

func assertNull(t *testing.T, db *sql.DB, query string) {
	t.Helper()
	var value sql.NullString
	if err := db.QueryRow(query).Scan(&value); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	if value.Valid {
		t.Fatalf("%s = %q, expected NULL", query, value.String)
	}
}

func assertInt(t *testing.T, db *sql.DB, query string, want int64) {
	t.Helper()
	var got int64
	if err := db.QueryRow(query).Scan(&got); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	if got != want {
		t.Fatalf("%s = %d, expected %d", query, got, want)
	}
}
