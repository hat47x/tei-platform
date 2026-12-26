package saveunit_test

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/saveunit"
)

// These tests reach the PostgreSQL saver's remaining diagnostic codes through its
// public entry points (NewPostgresStore, UnitOfWork, ApplyChanges, ReadSnapshot)
// without a database. A fake database/sql driver stands in for the connection:
// it records every statement it is sent and answers with the failure a test asks
// for. That lets each test say two independent things:
//
//   - which code the caller receives, written from the rule the change breaks;
//   - whether anything was sent to the database. A refusal of the change itself
//     must come before any statement; a database failure must come from one.
//
// Real PostgreSQL behaviour (constraints, a real unique violation) stays with
// postgres_pg_test.go. Nothing here claims it.

// refusalDB is the fake driver's shared state for one test.
type refusalDB struct {
	statements []string
	// execErr is returned by every Exec.
	execErr error
	// rowsAffectedErr makes every successful Exec return a result whose
	// RowsAffected fails.
	rowsAffectedErr error
	// rowsAffected is the count every successful Exec reports; zero means one.
	rowsAffected int64
	// queryErr is returned by every Query.
	queryErr error
}

func (d *refusalDB) Connect(context.Context) (driver.Conn, error) { return &refusalConn{db: d}, nil }
func (d *refusalDB) Driver() driver.Driver                        { return refusalDriver{} }

type refusalDriver struct{}

func (refusalDriver) Open(string) (driver.Conn, error) {
	return nil, errors.New("refusal driver: open through the connector")
}

type refusalConn struct{ db *refusalDB }

func (c *refusalConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("refusal driver: prepared statements are not used")
}
func (c *refusalConn) Close() error              { return nil }
func (c *refusalConn) Begin() (driver.Tx, error) { return refusalTx{}, nil }
func (c *refusalConn) BeginTx(context.Context, driver.TxOptions) (driver.Tx, error) {
	return refusalTx{}, nil
}

func (c *refusalConn) ExecContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Result, error) {
	c.db.statements = append(c.db.statements, query)
	if c.db.execErr != nil {
		return nil, c.db.execErr
	}
	return refusalResult{err: c.db.rowsAffectedErr, rows: c.db.rowsAffected}, nil
}

func (c *refusalConn) QueryContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Rows, error) {
	c.db.statements = append(c.db.statements, query)
	if c.db.queryErr != nil {
		return nil, c.db.queryErr
	}
	return emptyRows{}, nil
}

type refusalTx struct{}

func (refusalTx) Commit() error   { return nil }
func (refusalTx) Rollback() error { return nil }

type refusalResult struct {
	err  error
	rows int64
}

func (r refusalResult) LastInsertId() (int64, error) { return 0, errors.New("not supported") }
func (r refusalResult) RowsAffected() (int64, error) {
	if r.err != nil {
		return 0, r.err
	}
	if r.rows != 0 {
		return r.rows, nil
	}
	return 1, nil
}

type emptyRows struct{}

func (emptyRows) Columns() []string         { return nil }
func (emptyRows) Close() error              { return nil }
func (emptyRows) Next([]driver.Value) error { return io.EOF }

// orderMapping is the header mapping of postgres_pg_test.go: order_id is the
// key, status is required, customer is optional.
func orderMapping() saveunit.PostgresStoreMapping {
	return saveunit.PostgresStoreMapping{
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
	}
}

// applyOne applies one change through the public store and its own transaction
// and returns the saver's code ("" on success) and the statements sent.
func applyOne(t *testing.T, fake *refusalDB, mapping saveunit.PostgresStoreMapping, change saveunit.EntityChange) (string, []string) {
	t.Helper()
	db := sql.OpenDB(fake)
	t.Cleanup(func() { _ = db.Close() })
	store, err := saveunit.NewPostgresStore(db, saveUnitWorld(), []saveunit.PostgresStoreMapping{mapping})
	if err != nil {
		t.Fatalf("build store: %v", err)
	}
	ctx := context.Background()
	tx, err := store.UnitOfWork().Start(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	unit := &saveunit.SaveUnit{Application: "order_entry", Pattern: "order_entry.order_edit", Changes: []saveunit.EntityChange{change}}
	_, _, err = store.ApplyChanges(ctx, unit, tx)
	return codeOf(t, err), fake.statements
}

func codeOf(t *testing.T, err error) string {
	t.Helper()
	if err == nil {
		return ""
	}
	var saveErr *saveunit.SaveError
	if !errors.As(err, &saveErr) {
		t.Fatalf("want a *saveunit.SaveError, got %T: %v", err, err)
	}
	return saveErr.Code
}

// A change the saver refuses by its own rule must be refused before any
// statement reaches the database.
func TestTheSaverRefusesAnImpossibleChangeBeforeWriting(t *testing.T) {
	optionalOnly := orderMapping()
	optionalOnly.Key = nil
	optionalOnly.Mapping.Columns = []persistence.ColumnMapping{
		{Attribute: "sales.order.customer", Column: "customer", Storage: persistence.StorageVarchar, Nullability: persistence.Optional},
	}

	cases := []struct {
		name    string
		mapping saveunit.PostgresStoreMapping
		change  saveunit.EntityChange
		code    string
	}{
		{
			// The key says order 1 and the patch says order 2 for the same column.
			name:    "a create names its key column with another value",
			mapping: orderMapping(),
			change: saveunit.EntityChange{Data: "sales.order", Kind: saveunit.ChangeKindCreate, Key: orderKey("1"), Fields: saveunit.PatchSet{
				"sales.order.order_id": {Value: ptr("2")},
				"sales.order.status":   {Value: ptr("open")},
			}},
			code: "SAVE_PG_KEY_CONFLICT",
		},
		{
			// A row that does not exist yet has no column to remove.
			name:    "a create deletes a column",
			mapping: orderMapping(),
			change: saveunit.EntityChange{Data: "sales.order", Kind: saveunit.ChangeKindCreate, Key: orderKey("1"), Fields: saveunit.PatchSet{
				"sales.order.status":   {Value: ptr("open")},
				"sales.order.customer": {Delete: true},
			}},
			code: "SAVE_PG_DELETE_ON_CREATE",
		},
		{
			// status is declared required and the create does not name it.
			name:    "a create leaves a required column out",
			mapping: orderMapping(),
			change: saveunit.EntityChange{Data: "sales.order", Kind: saveunit.ChangeKindCreate, Key: orderKey("1"), Fields: saveunit.PatchSet{
				"sales.order.customer": {Value: ptr("acme")},
			}},
			code: "SAVE_PG_MISSING_REQUIRED",
		},
		{
			// No key part and no field: there is nothing to insert.
			name:    "a create names no column at all",
			mapping: optionalOnly,
			change:  saveunit.EntityChange{Data: "sales.order", Kind: saveunit.ChangeKindCreate},
			code:    "SAVE_PG_EMPTY_INSERT",
		},
		{
			// A relational column cannot disappear from one row.
			name:    "an update deletes a column",
			mapping: orderMapping(),
			change: saveunit.EntityChange{Data: "sales.order", Kind: saveunit.ChangeKindUpdate, Key: orderKey("1"), Fields: saveunit.PatchSet{
				"sales.order.customer": {Delete: true},
			}},
			code: "SAVE_PG_DELETE_UNSUPPORTED",
		},
		{
			// Changing a business key is a delete plus a create, not an update.
			name:    "an update changes the key column",
			mapping: orderMapping(),
			change: saveunit.EntityChange{Data: "sales.order", Kind: saveunit.ChangeKindUpdate, Key: orderKey("1"), Fields: saveunit.PatchSet{
				"sales.order.order_id": {Value: ptr("2")},
			}},
			code: "SAVE_PG_KEY_UPDATE_UNSUPPORTED",
		},
		{
			// Every named field is marked unchanged: the update changes nothing.
			name:    "an update names no column to change",
			mapping: orderMapping(),
			change: saveunit.EntityChange{Data: "sales.order", Kind: saveunit.ChangeKindUpdate, Key: orderKey("1"), Fields: saveunit.PatchSet{
				"sales.order.status": {Unchanged: true},
			}},
			code: "SAVE_PG_EMPTY_UPDATE",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, statements := applyOne(t, &refusalDB{}, tc.mapping, tc.change)
			if code != tc.code {
				t.Fatalf("code = %q, want %q", code, tc.code)
			}
			if len(statements) != 0 {
				t.Fatalf("the refusal sent %d statement(s) to the database: %q", len(statements), statements)
			}
		})
	}
}

// A failure the database reports is a technical failure of the write, under its
// own code, and it comes from a statement that was sent.
func TestADatabaseFailureKeepsItsOwnCode(t *testing.T) {
	create := saveunit.EntityChange{Data: "sales.order", Kind: saveunit.ChangeKindCreate, Key: orderKey("1"), Fields: saveunit.PatchSet{
		"sales.order.status": {Value: ptr("open")},
	}}
	update := saveunit.EntityChange{Data: "sales.order", Kind: saveunit.ChangeKindUpdate, Key: orderKey("1"), Fields: saveunit.PatchSet{
		"sales.order.status": {Value: ptr("closed")},
	}}
	remove := saveunit.EntityChange{Data: "sales.order", Kind: saveunit.ChangeKindDelete, Key: orderKey("1")}

	cases := []struct {
		name   string
		fake   *refusalDB
		change saveunit.EntityChange
		code   string
	}{
		// A refusal that is not a unique violation (here a lost connection) is not
		// "the record exists"; it stays a write failure.
		{"an insert the database refuses", &refusalDB{execErr: errors.New("connection reset by peer")}, create, "SAVE_PG_WRITE_FAILED"},
		// The update ran, but the count of rows it touched cannot be read, so the
		// saver cannot tell whether the row existed. It is reported as a write
		// failure, not as a missing row (3ba5804c folded SAVE_PG_ROWS_AFFECTED
		// into SAVE_PG_WRITE_FAILED).
		{"an update whose row count is lost", &refusalDB{rowsAffectedErr: errors.New("row count unavailable")}, update, "SAVE_PG_ROWS_AFFECTED"},
		{"a delete whose row count is lost", &refusalDB{rowsAffectedErr: errors.New("row count unavailable")}, remove, "SAVE_PG_ROWS_AFFECTED"},
		// The caller named one record; two changed rows are not that record (#8563).
		{"an update that reaches two rows", &refusalDB{rowsAffected: 2}, update, "SAVE_PG_KEY_NOT_UNIQUE"},
		{"a delete that reaches two rows", &refusalDB{rowsAffected: 2}, remove, "SAVE_PG_KEY_NOT_UNIQUE"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, statements := applyOne(t, tc.fake, orderMapping(), tc.change)
			if code != tc.code {
				t.Fatalf("code = %q, want %q", code, tc.code)
			}
			if len(statements) != 1 {
				t.Fatalf("want the one statement that failed, got %q", statements)
			}
		})
	}
}

// A read the database fails is a read failure, not "the row is absent": an
// absent row and an unreadable one must not look the same to a before-hook.
func TestAFailedSnapshotReadIsNotAnAbsentRow(t *testing.T) {
	read := func(t *testing.T, fake *refusalDB) (saveunit.StoreSnapshot, error) {
		t.Helper()
		db := sql.OpenDB(fake)
		t.Cleanup(func() { _ = db.Close() })
		store, err := saveunit.NewPostgresStore(db, saveUnitWorld(), []saveunit.PostgresStoreMapping{orderMapping()})
		if err != nil {
			t.Fatal(err)
		}
		return store.ReadSnapshot([]saveunit.EntityKey{{Data: "sales.order", Key: orderKey("1")}})
	}

	snapshot, err := read(t, &refusalDB{queryErr: errors.New("connection reset by peer")})
	if code := codeOf(t, err); code != "SAVE_PG_READ_FAILED" {
		t.Fatalf("code = %q, want SAVE_PG_READ_FAILED", code)
	}
	if len(snapshot) != 0 {
		t.Fatalf("a failed read returned a snapshot: %v", snapshot)
	}

	// The same read against a database with no such row is not an error: the
	// row is simply absent from the snapshot.
	snapshot, err = read(t, &refusalDB{})
	if err != nil || len(snapshot) != 0 {
		t.Fatalf("an absent row: snapshot %v, err %v", snapshot, err)
	}
}

// A resumable save needs a place for its request. When the journal cannot be
// asked, the attempt is refused with no store, and only the question was sent.
func TestResumableAttemptIsRefusedWhenTheJournalCannotBeAsked(t *testing.T) {
	fake := &refusalDB{queryErr: errors.New("connection lost beside a private value")}
	db := sql.OpenDB(fake)
	defer db.Close()
	store, err := saveunit.NewPostgresStore(db, receiptTestWorld{}, []saveunit.PostgresStoreMapping{orderMapping()})
	if err != nil {
		t.Fatal(err)
	}
	journal, err := store.WithReceipts("public.sl_receipts")
	if err != nil {
		t.Fatal(err)
	}
	bound, err := journal.ForResumableAttempt(context.Background(), "attempt", "owner", 1, []byte(`{"id":"1"}`))
	var refused *saveunit.SaveError
	if bound != nil || !errors.As(err, &refused) || refused.Code != "SAVE_RECEIPT_UNAVAILABLE" {
		t.Fatalf("store=%v error=%v, want SAVE_RECEIPT_UNAVAILABLE and no store", bound, err)
	}
	// The Host logs the cause through LogReason, which leaves out its text.
	if !errors.Is(err, fake.queryErr) {
		t.Errorf("the refusal lost its cause: %v", err)
	}
	if len(fake.statements) != 1 || !strings.HasPrefix(fake.statements[0], "SELECT EXISTS") {
		t.Errorf("statements sent: %q, want the one question about the column", fake.statements)
	}
}
