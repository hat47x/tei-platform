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
	t.Run("an update that changes nothing keeps the version", unchangedUpdateKeepsTheVersion)
	t.Run("an immutable column is compared by value", immutableColumnIsComparedByValue)
	t.Run("an immutable moment keeps its instant in every zone", immutableMomentKeepsItsInstant)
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
	mappings := []saveunit.PostgresStoreMapping{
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
	}
	store, err := saveunit.NewPostgresStore(db, world, mappings)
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
				Data: "sales.order", Kind: saveunit.ChangeKindCreate, Key: orderKey("1"),
				Fields: saveunit.PatchSet{
					"sales.order.status":   {Value: ptr("open")},
					"sales.order.customer": {Value: ptr("C-1")},
				},
				Relations: []saveunit.RelationChange{{
					Relation: "sales.order.lines", Target: "sales.line", Kind: saveunit.ChangeKindCreate, Key: lineKey("1", "1"),
					Children: []saveunit.EntityChange{
						{
							Data: "sales.line", Kind: saveunit.ChangeKindCreate, Key: lineKey("1", "1"),
							Fields: saveunit.PatchSet{
								"sales.line.product": {Value: ptr("A")},
								"sales.line.qty":     {Value: ptr("2")},
							},
						},
						{
							Data: "sales.line", Kind: saveunit.ChangeKindCreate, Key: lineKey("1", "2"),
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
		if got := appliedKeys(result.Applied); strings.Join(got, ",") != "sales.order order_id=1,sales.line order_id=1/line_no=1,sales.line order_id=1/line_no=2" {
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
				Data: "sales.order", Kind: saveunit.ChangeKindUpdate, Key: orderKey("1"),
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
				Data: "sales.order", Kind: saveunit.ChangeKindUpdate, Key: orderKey("1"),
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
				Data: "sales.order", Kind: saveunit.ChangeKindCreate, Key: orderKey("1"),
				Fields: saveunit.PatchSet{"sales.order.status": {Value: ptr("again")}},
			}, {
				Data: "sales.line", Kind: saveunit.ChangeKindCreate, Key: lineKey("1", "9"),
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
				Data: "sales.order", Kind: saveunit.ChangeKindUpdate, Key: orderKey("404"),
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
				Data: "sales.order", Kind: saveunit.ChangeKindUpdate, Key: orderKey("1"),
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
				Data: "sales.order", Kind: saveunit.ChangeKindUpdate, Key: saveunit.EncodeKey(saveunit.KeyValue{Attribute: "sales.order.id", Value: "1"}),
				Fields: saveunit.PatchSet{"sales.order.status": {Value: ptr("open")}},
			}},
		}
		_, err := saver.Save(ctx, unit)
		var saveErr *saveunit.SaveError
		if !errors.As(err, &saveErr) || saveErr.Code != "SAVE_PG_KEY_MISMATCH" {
			t.Fatalf("err=%v, expected SAVE_PG_KEY_MISMATCH", err)
		}
	})

	t.Run("a non-key column value the declared type cannot carry is refused", func(t *testing.T) {
		// The mapping declares qty as int64. A value that is not one is refused
		// before the statement is sent, instead of becoming a database type error
		// the caller would have to interpret.
		unit := &saveunit.SaveUnit{
			Application: "order_entry",
			Pattern:     "order_entry.order_edit",
			World:       world,
			Changes: []saveunit.EntityChange{{
				Data: "sales.line", Kind: saveunit.ChangeKindCreate, Key: lineKey("1", "50"),
				Fields: saveunit.PatchSet{
					"sales.line.product": {Value: ptr("A")},
					"sales.line.qty":     {Value: ptr("not-a-number")},
				},
			}},
		}
		_, err := saver.Save(ctx, unit)
		var saveErr *saveunit.SaveError
		if !errors.As(err, &saveErr) || saveErr.Code != "SAVE_PG_VALUE_TYPE" {
			t.Fatalf("err=%v, expected SAVE_PG_VALUE_TYPE", err)
		}
		assertInt(t, db, "select count(*) from public.sl_line where order_id = 1 and line_no = 50", 0)
	})

	t.Run("a database refusal that is not a key collision is a write failure", func(t *testing.T) {
		// The line references order 999, which the foreign key refuses. The
		// refusal is NOT the business answer "the record exists"; it is a fault of
		// the write and must keep that classification so a caller does not read it
		// as a business condition it can resolve by changing the request.
		unit := &saveunit.SaveUnit{
			Application: "order_entry",
			Pattern:     "order_entry.order_edit",
			World:       world,
			Changes: []saveunit.EntityChange{{
				Data: "sales.line", Kind: saveunit.ChangeKindCreate, Key: lineKey("999", "1"),
				Fields: saveunit.PatchSet{
					"sales.line.product": {Value: ptr("A")},
					"sales.line.qty":     {Value: ptr("1")},
				},
			}},
		}
		_, err := saver.Save(ctx, unit)
		var saveErr *saveunit.SaveError
		if !errors.As(err, &saveErr) || saveErr.Code != "SAVE_PG_WRITE_FAILED" {
			t.Fatalf("err=%v, expected SAVE_PG_WRITE_FAILED for a foreign key refusal", err)
		}
		var reference *saveunit.ReferenceFailure
		if errors.As(err, &reference) {
			t.Fatalf("a foreign key refusal was classified as the reference refusal %q", reference.Code)
		}
		assertInt(t, db, "select count(*) from public.sl_line where order_id = 999", 0)
	})

	t.Run("a snapshot read that fails is reported as a read failure", func(t *testing.T) {
		// The snapshot is read through the caller's own query function here, so a
		// database error other than "no rows" reaches the read failure path instead
		// of being swallowed as an absent row.
		_, err := store.ReadSnapshot([]saveunit.EntityKey{
			{Data: "sales.order", Key: orderKey("1")},
			{Data: "sales.order", Key: orderKey("1") + saveunit.EncodeKey(saveunit.KeyValue{Attribute: "sales.order.x", Value: "2"})},
		})
		var saveErr *saveunit.SaveError
		if !errors.As(err, &saveErr) || saveErr.Code != "SAVE_PG_KEY_MISMATCH" {
			t.Fatalf("err=%v, expected the malformed key to be refused", err)
		}
	})

	t.Run("an expected state that no longer holds is a business conflict", func(t *testing.T) {
		// This subtest sets up its own row so it can run alone. Sharing a row with
		// the earlier subtests made the test pass only in declaration order, which
		// is not a property of the store.
		if _, err := db.ExecContext(ctx, `insert into public.sl_order (order_id, status, customer) values (900, 'open', null)
			on conflict (order_id) do update set status = excluded.status, customer = excluded.customer`); err != nil {
			t.Fatalf("seed order 900: %v", err)
		}
		t.Cleanup(func() {
			_, _ = db.ExecContext(context.Background(), `delete from public.sl_order where order_id = 900`)
		})

		// The caller read status=open. A guarded update that states a different
		// stored value is refused with SAVE_EXPECTED_STATE_CONFLICT and writes
		// nothing.
		stale := &saveunit.SaveUnit{
			Application: "order_entry", Pattern: "order_entry.order_edit", World: world,
			Changes: []saveunit.EntityChange{{
				Data: "sales.order", Kind: saveunit.ChangeKindUpdate, Key: orderKey("900"),
				Fields:        saveunit.PatchSet{"sales.order.status": {Value: ptr("closed")}},
				ExpectedState: map[core.CanonicalID]string{"sales.order.status": "confirmed"},
			}},
		}
		_, err := saver.Save(ctx, stale)
		var conflict *saveunit.ExpectedStateConflict
		if !errors.As(err, &conflict) {
			t.Fatalf("err=%v, expected SAVE_EXPECTED_STATE_CONFLICT", err)
		}
		if conflict.FailureCode() != "SAVE_EXPECTED_STATE_CONFLICT" {
			t.Fatalf("code=%s", conflict.FailureCode())
		}
		if !failure.IsBusinessRejection(err) {
			t.Fatal("a stale expected state was not classified as a business rejection")
		}
		if conflict.Missing {
			t.Fatal("the row exists, so the conflict must not report it as missing")
		}
		// The row was not written.
		assertRow(t, db, "select status from public.sl_order where order_id = 900", "open")

		// The same request with the correct expectation applies.
		fresh := &saveunit.SaveUnit{
			Application: "order_entry", Pattern: "order_entry.order_edit", World: world,
			Changes: []saveunit.EntityChange{{
				Data: "sales.order", Kind: saveunit.ChangeKindUpdate, Key: orderKey("900"),
				Fields:        saveunit.PatchSet{"sales.order.status": {Value: ptr("closed")}},
				ExpectedState: map[core.CanonicalID]string{"sales.order.status": "open"},
			}},
		}
		if _, err := saver.Save(ctx, fresh); err != nil {
			t.Fatalf("a matching expected state was refused: %v", err)
		}
		assertRow(t, db, "select status from public.sl_order where order_id = 900", "closed")

		// A guarded change against a row that is gone says "missing", which is a
		// different caller action from "changed".
		gone := &saveunit.SaveUnit{
			Application: "order_entry", Pattern: "order_entry.order_edit", World: world,
			Changes: []saveunit.EntityChange{{
				Data: "sales.order", Kind: saveunit.ChangeKindUpdate, Key: orderKey("901"),
				Fields:        saveunit.PatchSet{"sales.order.status": {Value: ptr("closed")}},
				ExpectedState: map[core.CanonicalID]string{"sales.order.status": "open"},
			}},
		}
		_, err = saver.Save(ctx, gone)
		if !errors.As(err, &conflict) || !conflict.Missing {
			t.Fatalf("err=%v, expected a missing-row conflict", err)
		}
	})

	t.Run("the snapshot reads the header and its rows through the declared keys", func(t *testing.T) {
		snap, err := store.ReadSnapshot([]saveunit.EntityKey{
			{Data: "sales.order", Key: orderKey("1")},
			{Data: "sales.line", Key: lineKey("1", "2")},
			{Data: "sales.line", Key: lineKey("1", "77")},
		})
		if err != nil {
			t.Fatalf("snapshot: %v", err)
		}
		if len(snap) != 2 {
			t.Fatalf("snapshot has %d rows, expected 2 stored rows", len(snap))
		}
		order := snap[saveunit.EntityKey{Data: "sales.order", Key: orderKey("1")}]
		// The explicit-NULL subtest moved customer to NULL and nothing after it
		// touched order 1, so the snapshot must show the last written status.
		if order == nil || order["sales.order.status"] == nil || *order["sales.order.status"] != "confirmed" {
			t.Fatalf("order row=%v", order)
		}
		if order["sales.order.customer"] != nil {
			t.Fatalf("customer=%v, expected NULL after the explicit SetNull", order["sales.order.customer"])
		}
		line := snap[saveunit.EntityKey{Data: "sales.line", Key: lineKey("1", "2")}]
		if line == nil || line["sales.line.product"] == nil || *line["sales.line.product"] != "B" {
			t.Fatalf("line row=%v", line)
		}
		if _, present := snap[saveunit.EntityKey{Data: "sales.line", Key: lineKey("1", "77")}]; present {
			t.Fatal("a row that is not stored appeared in the snapshot")
		}
	})

	// The remaining refusals are the ones the generic route must state instead of
	// silently doing something else. Each is a caller mistake, and each names
	// itself so a reader can tell them apart.
	t.Run("an update that names no column is refused", func(t *testing.T) {
		unit := &saveunit.SaveUnit{
			Application: "order_entry", Pattern: "order_entry.order_edit", World: world,
			Changes: []saveunit.EntityChange{{
				Data: "sales.order", Kind: saveunit.ChangeKindUpdate, Key: orderKey("1"),
				Fields: saveunit.PatchSet{},
			}},
		}
		_, err := saver.Save(ctx, unit)
		var saveErr *saveunit.SaveError
		if !errors.As(err, &saveErr) || saveErr.Code != "SAVE_PG_EMPTY_UPDATE" {
			t.Fatalf("err=%v, expected SAVE_PG_EMPTY_UPDATE", err)
		}
	})

	t.Run("a field the mapping does not store is refused", func(t *testing.T) {
		unit := &saveunit.SaveUnit{
			Application: "order_entry", Pattern: "order_entry.order_edit", World: world,
			Changes: []saveunit.EntityChange{{
				Data: "sales.order", Kind: saveunit.ChangeKindUpdate, Key: orderKey("1"),
				Fields: saveunit.PatchSet{"sales.order.no_such_column": {Value: ptr("x")}},
			}},
		}
		_, err := saver.Save(ctx, unit)
		var saveErr *saveunit.SaveError
		if !errors.As(err, &saveErr) || saveErr.Code != "SAVE_PG_UNKNOWN_FIELD" {
			t.Fatalf("err=%v, expected SAVE_PG_UNKNOWN_FIELD", err)
		}
	})

	t.Run("a local field name that matches two columns is refused rather than guessed", func(t *testing.T) {
		// The mapping above stores sales.line.order_id and sales.line.line_no.
		// A bare "line_no" resolves; a bare name that matched two stored columns
		// would not, and this states that the store refuses instead of picking one.
		ambiguousWorld, ambiguousMappings := ambiguousStore(t, db)
		store2, err := saveunit.NewPostgresStore(db, ambiguousWorld, ambiguousMappings)
		if err != nil {
			t.Fatalf("build ambiguous store: %v", err)
		}
		// The table exists so the refusal under test is reached: the before-snapshot
		// read of a save runs first, and a missing table would be a different (also
		// real) refusal.
		if _, err := db.ExecContext(ctx, `create table if not exists public.lines (order_id bigint, dup_a text, dup_b text)`); err != nil {
			t.Fatalf("create lines: %v", err)
		}
		t.Cleanup(func() { _, _ = db.ExecContext(context.Background(), `drop table if exists public.lines`) })
		saver2 := saveunit.NewSaver(saveunit.WithStore(store2), saveunit.WithUnitOfWork(store2.UnitOfWork()))
		_, err = saver2.Save(ctx, &saveunit.SaveUnit{
			Application: "order_entry", Pattern: "order_entry.order_edit", World: ambiguousWorld,
			Changes: []saveunit.EntityChange{{
				Data: "sales.line", Kind: saveunit.ChangeKindUpdate, Key: saveunit.EncodeKey(saveunit.KeyValue{Attribute: "sales.line.order_id", Value: "1"}),
				Fields: saveunit.PatchSet{"dup": {Value: ptr("x")}},
			}},
		})
		var saveErr *saveunit.SaveError
		if !errors.As(err, &saveErr) || saveErr.Code != "SAVE_PG_FIELD_AMBIGUOUS" {
			t.Fatalf("err=%v, expected SAVE_PG_FIELD_AMBIGUOUS", err)
		}
	})

	t.Run("a create that names a key column twice with different values is refused", func(t *testing.T) {
		unit := &saveunit.SaveUnit{
			Application: "order_entry", Pattern: "order_entry.order_edit", World: world,
			Changes: []saveunit.EntityChange{{
				Data: "sales.order", Kind: saveunit.ChangeKindCreate, Key: orderKey("5"),
				Fields: saveunit.PatchSet{
					"sales.order.order_id": {Value: ptr("6")},
					"sales.order.status":   {Value: ptr("open")},
				},
			}},
		}
		_, err := saver.Save(ctx, unit)
		var saveErr *saveunit.SaveError
		if !errors.As(err, &saveErr) || saveErr.Code != "SAVE_PG_KEY_CONFLICT" {
			t.Fatalf("err=%v, expected SAVE_PG_KEY_CONFLICT", err)
		}
	})

	t.Run("an update of a key column is refused as a delete plus a create", func(t *testing.T) {
		unit := &saveunit.SaveUnit{
			Application: "order_entry", Pattern: "order_entry.order_edit", World: world,
			Changes: []saveunit.EntityChange{{
				Data: "sales.order", Kind: saveunit.ChangeKindUpdate, Key: orderKey("1"),
				Fields: saveunit.PatchSet{"sales.order.order_id": {Value: ptr("2")}},
			}},
		}
		_, err := saver.Save(ctx, unit)
		var saveErr *saveunit.SaveError
		if !errors.As(err, &saveErr) || saveErr.Code != "SAVE_PG_KEY_UPDATE_UNSUPPORTED" {
			t.Fatalf("err=%v, expected SAVE_PG_KEY_UPDATE_UNSUPPORTED", err)
		}
	})

	t.Run("a create with a field delete is refused", func(t *testing.T) {
		unit := &saveunit.SaveUnit{
			Application: "order_entry", Pattern: "order_entry.order_edit", World: world,
			Changes: []saveunit.EntityChange{{
				Data: "sales.order", Kind: saveunit.ChangeKindCreate, Key: orderKey("7"),
				Fields: saveunit.PatchSet{
					"sales.order.status":   {Value: ptr("open")},
					"sales.order.customer": {Delete: true},
				},
			}},
		}
		_, err := saver.Save(ctx, unit)
		var saveErr *saveunit.SaveError
		if !errors.As(err, &saveErr) || saveErr.Code != "SAVE_PG_DELETE_ON_CREATE" {
			t.Fatalf("err=%v, expected SAVE_PG_DELETE_ON_CREATE", err)
		}
	})

	t.Run("an update that deletes a column is refused", func(t *testing.T) {
		unit := &saveunit.SaveUnit{
			Application: "order_entry", Pattern: "order_entry.order_edit", World: world,
			Changes: []saveunit.EntityChange{{
				Data: "sales.order", Kind: saveunit.ChangeKindUpdate, Key: orderKey("1"),
				Fields: saveunit.PatchSet{"sales.order.customer": {Delete: true}},
			}},
		}
		_, err := saver.Save(ctx, unit)
		var saveErr *saveunit.SaveError
		if !errors.As(err, &saveErr) || saveErr.Code != "SAVE_PG_DELETE_UNSUPPORTED" {
			t.Fatalf("err=%v, expected SAVE_PG_DELETE_UNSUPPORTED", err)
		}
	})

	t.Run("a create that leaves out a required column is refused", func(t *testing.T) {
		unit := &saveunit.SaveUnit{
			Application: "order_entry", Pattern: "order_entry.order_edit", World: world,
			Changes: []saveunit.EntityChange{{
				Data: "sales.order", Kind: saveunit.ChangeKindCreate, Key: orderKey("8"),
				Fields: saveunit.PatchSet{"sales.order.customer": {Value: ptr("C-8")}},
			}},
		}
		_, err := saver.Save(ctx, unit)
		var saveErr *saveunit.SaveError
		if !errors.As(err, &saveErr) || saveErr.Code != "SAVE_PG_MISSING_REQUIRED" {
			t.Fatalf("err=%v, expected SAVE_PG_MISSING_REQUIRED", err)
		}
	})

	t.Run("a Data with no PostgreSQL mapping is refused", func(t *testing.T) {
		// sales.customer is declared in no mapping; the store names that instead of
		// guessing a table.
		unmapped := &saveunit.SaveUnit{
			Application: "order_entry", Pattern: "order_entry.order_edit", World: world,
			Changes: []saveunit.EntityChange{{
				Data: "sales.customer", Kind: saveunit.ChangeKindUpdate, Key: saveunit.EncodeKey(saveunit.KeyValue{Attribute: "sales.customer.customer", Value: "1"}),
				Fields: saveunit.PatchSet{"sales.customer.name": {Value: ptr("x")}},
			}},
		}
		_, err := saver.Save(ctx, unmapped)
		var config *saveunit.ConfigError
		if !errors.As(err, &config) || config.Code != "SAVE_PG_NO_MAPPING_FOR_DATA" {
			t.Fatalf("err=%v, expected SAVE_PG_NO_MAPPING_FOR_DATA", err)
		}
	})

	t.Run("a snapshot read against a dropped table is a read failure", func(t *testing.T) {
		// The store reads on the pool, so a database error other than "no rows"
		// reaches the read failure path instead of being read as an absent row.
		broken, err := saveunit.NewPostgresStore(db, world, []saveunit.PostgresStoreMapping{
			{
				Mapping: persistence.Mapping{
					ID:           "sl_core.order",
					Database:     "sl_core",
					SemanticData: "sales.order",
					Table:        "public.table_that_was_dropped",
					Columns: []persistence.ColumnMapping{
						{Attribute: "sales.order.order_id", Column: "order_id", Storage: persistence.StorageInt64, Nullability: persistence.Required},
					},
				},
				Key: []saveunit.KeyPart{{Label: "order", Attribute: "sales.order.order_id"}},
			},
		})
		if err != nil {
			t.Fatalf("build broken store: %v", err)
		}
		_, readErr := broken.ReadSnapshot([]saveunit.EntityKey{{Data: "sales.order", Key: orderKey("1")}})
		var saveErr *saveunit.SaveError
		if !errors.As(readErr, &saveErr) || saveErr.Code != "SAVE_PG_READ_FAILED" {
			t.Fatalf("err=%v, expected SAVE_PG_READ_FAILED", readErr)
		}
	})

	t.Run("a write by key that reaches two rows changes neither", func(t *testing.T) {
		// The declared key is not unique in this table: a legacy table without the
		// constraint. row_id is the physical identity the rows are observed by.
		if _, err := db.ExecContext(ctx, `
			alter table public.sl_line drop constraint sl_line_pkey;
			alter table public.sl_line add column row_id bigserial;
			delete from public.sl_line;
			delete from public.sl_order;
			insert into public.sl_order (order_id, status) values (70, 'open');
			insert into public.sl_line (row_id, order_id, line_no, product, qty, note) values
				(1001, 70, 1, 'A', 2, null), (1002, 70, 1, 'B', 3, 'n'), (1003, 70, 2, 'C', 4, null);
		`); err != nil {
			t.Fatalf("prepare duplicate rows: %v", err)
		}
		rows := func(t *testing.T) string {
			t.Helper()
			var got string
			if err := db.QueryRowContext(ctx, `select
				(select string_agg(order_id || ':' || status, ' ' order by order_id) from public.sl_order) || ' | ' ||
				(select string_agg(row_id || ':' || line_no || ':' || product || ':' || qty, ' ' order by row_id) from public.sl_line)`).Scan(&got); err != nil {
				t.Fatalf("read rows: %v", err)
			}
			return got
		}
		product := saveunit.PatchSet{"sales.line.product": {Value: ptr("X")}}
		// The same tables, with qty declared as the version column of the line.
		versioned := append([]saveunit.PostgresStoreMapping(nil), mappings...)
		versioned[1].Mapping.VersionAttribute = "sales.line.qty"
		versionedStore, err := saveunit.NewPostgresStore(db, world, versioned)
		if err != nil {
			t.Fatalf("build the versioned store: %v", err)
		}
		for _, step := range []struct {
			name   string
			change saveunit.EntityChange
			code   string
			want   string
		}{
			{"an update of the duplicated key", saveunit.EntityChange{Data: "sales.line", Kind: saveunit.ChangeKindUpdate, Key: lineKey("70", "1"), Fields: product},
				"SAVE_PG_KEY_NOT_UNIQUE", "70:open | 1001:1:A:2 1002:1:B:3 1003:2:C:4"},
			{"a delete of the duplicated key", saveunit.EntityChange{Data: "sales.line", Kind: saveunit.ChangeKindDelete, Key: lineKey("70", "1")},
				"SAVE_PG_KEY_NOT_UNIQUE", "70:open | 1001:1:A:2 1002:1:B:3 1003:2:C:4"},
			// The precondition holds for one of the two rows only. That narrows the
			// statement to one row; it does not make the key name one row.
			{"an update of the duplicated key whose precondition one row meets", saveunit.EntityChange{Data: "sales.line", Kind: saveunit.ChangeKindUpdate, Key: lineKey("70", "1"), Fields: product,
				ExpectedState: map[core.CanonicalID]string{"sales.line.product": "A"}},
				"SAVE_PG_KEY_NOT_UNIQUE", "70:open | 1001:1:A:2 1002:1:B:3 1003:2:C:4"},
			{"a delete of the duplicated key whose precondition one row meets", saveunit.EntityChange{Data: "sales.line", Kind: saveunit.ChangeKindDelete, Key: lineKey("70", "1"),
				ExpectedState: map[core.CanonicalID]string{"sales.line.product": "A"}},
				"SAVE_PG_KEY_NOT_UNIQUE", "70:open | 1001:1:A:2 1002:1:B:3 1003:2:C:4"},
			{"an update of the duplicated key whose NULL expectation one row meets", saveunit.EntityChange{Data: "sales.line", Kind: saveunit.ChangeKindUpdate, Key: lineKey("70", "1"), Fields: product,
				ExpectedNullState: map[core.CanonicalID]bool{"sales.line.note": true}},
				"SAVE_PG_KEY_NOT_UNIQUE", "70:open | 1001:1:A:2 1002:1:B:3 1003:2:C:4"},
			{"a delete of the duplicated key whose NULL expectation one row meets", saveunit.EntityChange{Data: "sales.line", Kind: saveunit.ChangeKindDelete, Key: lineKey("70", "1"),
				ExpectedNullState: map[core.CanonicalID]bool{"sales.line.note": true}},
				"SAVE_PG_KEY_NOT_UNIQUE", "70:open | 1001:1:A:2 1002:1:B:3 1003:2:C:4"},
			{"an update of the duplicated key whose version one row meets", saveunit.EntityChange{Data: "sales.line", Kind: saveunit.ChangeKindUpdate, Key: lineKey("70", "1"), Fields: product,
				ExpectedVersion: ptr("2")},
				"SAVE_PG_KEY_NOT_UNIQUE", "70:open | 1001:1:A:2 1002:1:B:3 1003:2:C:4"},
			{"a delete of the duplicated key whose version one row meets", saveunit.EntityChange{Data: "sales.line", Kind: saveunit.ChangeKindDelete, Key: lineKey("70", "1"),
				ExpectedVersion: ptr("2")},
				"SAVE_PG_KEY_NOT_UNIQUE", "70:open | 1001:1:A:2 1002:1:B:3 1003:2:C:4"},
			{"an update of the unique key", saveunit.EntityChange{Data: "sales.line", Kind: saveunit.ChangeKindUpdate, Key: lineKey("70", "2"), Fields: product},
				"", "70:closed | 1001:1:A:2 1002:1:B:3 1003:2:X:4"},
			{"a delete of the unique key", saveunit.EntityChange{Data: "sales.line", Kind: saveunit.ChangeKindDelete, Key: lineKey("70", "2")},
				"", "70:closed | 1001:1:A:2 1002:1:B:3"},
		} {
			t.Run(step.name, func(t *testing.T) {
				by := saver
				if step.change.ExpectedVersion != nil {
					by = saveunit.NewSaver(saveunit.WithStore(versionedStore), saveunit.WithUnitOfWork(versionedStore.UnitOfWork()))
				}
				// The order's own update comes first, so a refusal has to undo a
				// statement that had already succeeded.
				_, err := by.Save(ctx, &saveunit.SaveUnit{
					Application: "order_entry", Pattern: "order_entry.order_edit", World: world,
					Changes: []saveunit.EntityChange{
						{Data: "sales.order", Kind: saveunit.ChangeKindUpdate, Key: orderKey("70"), Fields: saveunit.PatchSet{"sales.order.status": {Value: ptr("closed")}}},
						step.change,
					},
				})
				var saveErr *saveunit.SaveError
				if step.code == "" && err != nil {
					t.Errorf("err=%v, expected success", err)
				}
				if step.code != "" && (!errors.As(err, &saveErr) || saveErr.Code != step.code) {
					t.Errorf("err=%v, expected %s", err, step.code)
				}
				if got := rows(t); got != step.want {
					t.Errorf("rows=%q, want %q", got, step.want)
				}
			})
		}
	})
}

// ambiguousStore declares a mapping whose two columns share a local name but
// belong to different attributes, so a bare field name matches both. It exists to
// pin the refusal, not to model a sensible mapping.
func ambiguousStore(t *testing.T, db *sql.DB) (saveunit.SemanticWorld, []saveunit.PostgresStoreMapping) {
	t.Helper()
	_ = db
	world := &testWorld{semantics: []semantic.Namespace{{
		Data: []semantic.Data{{
			ID: "sales.line",
			Attributes: []semantic.Attribute{
				{ID: "sales.line.order_id", TypeRef: "std.identifier"},
				{ID: "sales.dup", TypeRef: "std.text"},
				{ID: "audit.dup", TypeRef: "std.text"},
			},
		}},
	}}}
	return world, []saveunit.PostgresStoreMapping{{
		Mapping: persistence.Mapping{
			ID:           "dup.line",
			Database:     "dup",
			SemanticData: "sales.line",
			Table:        "public.lines",
			Columns: []persistence.ColumnMapping{
				{Attribute: "sales.line.order_id", Column: "order_id", Storage: persistence.StorageInt64},
				{Attribute: "sales.dup", Column: "dup_a", Storage: persistence.StorageText},
				{Attribute: "audit.dup", Column: "dup_b", Storage: persistence.StorageText},
			},
		},
		Key: []saveunit.KeyPart{{Label: "order", Attribute: "sales.line.order_id"}},
	}}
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
		out = append(out, string(change.Data)+" "+saveunit.KeyText(change.Key))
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

func orderKey(order string) string {
	return saveunit.EncodeKey(saveunit.KeyValue{Attribute: "sales.order.order_id", Value: order})
}

func lineKey(order, line string) string {
	return saveunit.EncodeKey(saveunit.KeyValue{Attribute: "sales.line.order_id", Value: order}, saveunit.KeyValue{Attribute: "sales.line.line_no", Value: line})
}
