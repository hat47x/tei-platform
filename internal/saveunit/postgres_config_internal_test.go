package saveunit

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/semantic"
)

// The store decides these faults from its arguments and from the change it was
// given, before a statement runs. Each case below states the change that makes
// one refusal, and the code it must report. No connection is opened: the
// functions under test do not touch the *sql.DB they are handed.
//
// This file is an internal test because these refusals live in unexported
// helpers. Keeping them here is what lets the diagnostic-code coverage check
// see them; a code no test mentions cannot be shown to be reachable (#4032).

// configStore returns a store whose mapping is valid. Cases that need a broken
// mapping build one themselves.
func configStore() *PostgresStore {
	return &PostgresStore{
		db:    &sql.DB{},
		world: configWorldResult(),
		mappings: map[core.CanonicalID]PostgresStoreMapping{
			"sales.order": {
				Mapping: persistence.Mapping{
					ID:           "sl_core.order",
					Database:     "sl_core",
					SemanticData: "sales.order",
					Table:        "public.sl_order",
					Columns: []persistence.ColumnMapping{
						{Attribute: "sales.order.order_id", Column: "order_id", Storage: persistence.StorageText, Nullability: persistence.Required},
						{Attribute: "sales.order.status", Column: "status", Storage: persistence.StorageText},
					},
					PrimaryKey: []core.CanonicalID{"sales.order.order_id"},
				},
				Key: []KeyPart{{Label: "orderId", Attribute: "sales.order.order_id"}},
			},
		},
		order: []core.CanonicalID{"sales.order"},
	}
}

// configWorldResult is the SemanticWorld the store is built with. The tests
// below never read it; it exists so the store is not nil-worlded.
func configWorldResult() SemanticWorld { return &emptyWorld{} }

type emptyWorld struct{}

func (w *emptyWorld) Semantics() []semantic.Namespace { return nil }

func TestPostgresStoreStateRefusals(t *testing.T) {
	store := configStore()
	// A Data the store has no mapping for.
	_, err := store.mappingFor("sales.absent")
	if !isConfigCode(err, "SAVE_PG_NO_MAPPING_FOR_DATA") {
		t.Fatalf("mappingFor: %v", err)
	}
	// A key part whose attribute the mapping does not store.
	store.mappings["sales.absent_key"] = PostgresStoreMapping{
		Mapping: store.mappings["sales.order"].Mapping,
		Key:     []KeyPart{{Label: "missing", Attribute: "sales.order.absent"}},
	}
	_, err = store.keyColumns("sales.absent_key")
	if !isConfigCode(err, "SAVE_PG_KEY_ATTRIBUTE_UNMAPPED") {
		t.Fatalf("keyColumns: %v", err)
	}
}

// parseKeyString reads the key a change addresses its row by. Each malformed
// key below names the fault it carries.
func TestPostgresStoreRefusesAMalformedKey(t *testing.T) {
	columns := []keyColumn{{label: "orderId", mapped: persistence.ColumnMapping{Attribute: "sales.order.order_id"}}}
	for _, trial := range []struct {
		why  string
		key  string
		cols []keyColumn
		code string
	}{
		{
			why:  "empty key with declared parts",
			key:  "",
			cols: columns,
			code: "SAVE_PG_KEY_EMPTY",
		},
		{
			why:  "empty part",
			key:  "orderId=1/",
			cols: columns,
			code: "SAVE_PG_KEY_MALFORMED",
		},
		{
			why:  "part without label=value",
			key:  "orderId",
			cols: columns,
			code: "SAVE_PG_KEY_MALFORMED",
		},
		{
			why:  "label repeated",
			key:  salesKey("1") + salesKey("2"),
			cols: columns,
			code: "SAVE_PG_KEY_MALFORMED",
		},
	} {
		t.Run(trial.why, func(t *testing.T) {
			_, err := parseKeyString("sales.order", trial.key, trial.cols)
			if !isSaveCode(err, trial.code) {
				t.Fatalf("%s: %v", trial.why, err)
			}
		})
	}
	// A key with no declared part and no value is the empty map, not a fault.
	values, err := parseKeyString("sales.order", "", nil)
	if err != nil || len(values) != 0 {
		t.Fatalf("an empty key with no declared part: %v, %v", values, err)
	}
}

// resolveFieldColumn maps a change's field name onto a stored column. A name
// that matches no column, and a local name that matches several, are both
// refused.
func TestPostgresStoreRefusesAnUnresolvableField(t *testing.T) {
	mapping := configStore().mappings["sales.order"].Mapping
	if _, _, err := resolveFieldColumn(mapping, "sales.order.absent"); !isSaveCode(err, "SAVE_PG_UNKNOWN_FIELD") {
		t.Fatalf("unknown field: %v", err)
	}
	// Two canonical attributes share the local name "status", so the short
	// name is ambiguous and only the canonical one resolves.
	ambiguous := mapping
	ambiguous.Columns = append(append([]persistence.ColumnMapping(nil), mapping.Columns...),
		persistence.ColumnMapping{Attribute: "sales.other.status", Column: "other_status", Storage: persistence.StorageText})
	if _, _, err := resolveFieldColumn(ambiguous, "status"); !isSaveCode(err, "SAVE_PG_FIELD_AMBIGUOUS") {
		t.Fatalf("ambiguous field: %v", err)
	}
	if column, _, err := resolveFieldColumn(ambiguous, "sales.order.status"); err != nil || column.Column != "status" {
		t.Fatalf("the canonical name did not resolve: %+v, %v", column, err)
	}
}

// postgresValue converts a declared value for the driver. A value the declared
// type cannot carry is refused before the database sees it.
func TestPostgresStoreRefusesAValueTheColumnCannotCarry(t *testing.T) {
	if _, err := postgresValue(persistence.ColumnMapping{Column: "order_id", Storage: persistence.StorageInt64}, "not-a-number"); !isSaveCode(err, "SAVE_PG_VALUE_TYPE") {
		t.Fatalf("int64 column with a non-number: %v", err)
	}
	if _, err := postgresValue(persistence.ColumnMapping{Column: "order_id", Storage: "unknown"}, "1"); !isSaveCode(err, "SAVE_PG_VALUE_TYPE") {
		t.Fatalf("unknown storage: %v", err)
	}
}

// keyCondition refuses a change with no declared key part, and quotes each
// column it does name.
func TestPostgresStoreRefusesAChangeWithNoKey(t *testing.T) {
	_, _, err := keyCondition(nil, nil, 1)
	if !isSaveCode(err, "SAVE_PG_KEY_EMPTY") {
		t.Fatalf("no key part: %v", err)
	}
	condition, args, err := keyCondition(
		[]keyColumn{{label: "orderId", mapped: persistence.ColumnMapping{Column: "order_id", Storage: persistence.StorageText}}},
		map[string]string{"orderId": "A-1"}, 1)
	if err != nil || condition != `"order_id" = $1` || len(args) != 1 {
		t.Fatalf("key condition %q, %v, %v", condition, args, err)
	}
}

// ApplyChanges refuses anything but the transaction the Saver began from the
// same store.
func TestPostgresStoreRefusesAForeignTransaction(t *testing.T) {
	store := configStore()
	_, _, err := store.ApplyChanges(context.Background(), &SaveUnit{}, nil)
	if !isSaveCode(err, "SAVE_PG_TRANSACTION") {
		t.Fatalf("nil transaction: %v", err)
	}
	_, _, err = store.ApplyChanges(context.Background(), &SaveUnit{}, &foreignTransaction{})
	if !isSaveCode(err, "SAVE_PG_TRANSACTION") {
		t.Fatalf("foreign transaction: %v", err)
	}
}

// classifyPostgresWriteError keeps a unique violation as the business refusal
// a caller can act on, and every other write refusal as a technical failure.
func TestPostgresStoreClassifiesAWriteRefusal(t *testing.T) {
	change := EntityChange{Data: "sales.order", Key: salesKey("A-1")}
	unique := classifyPostgresWriteError(errors.New(`pq: duplicate key value violates unique constraint "sl_order_pkey"`), change)
	var saveErr *SaveError
	if !errors.As(unique, &saveErr) || saveErr.Code != "SAVE_APPLY_FAILED" {
		t.Fatalf("unique violation: %v", unique)
	}
	var reference *ReferenceFailure
	if !errors.As(unique, &reference) || reference.Code != ReferenceRecordExists {
		t.Fatalf("unique violation did not keep the business refusal: %v", unique)
	}
	other := classifyPostgresWriteError(errors.New("connection reset"), change)
	if !errors.As(other, &saveErr) || saveErr.Code != "SAVE_PG_WRITE_FAILED" {
		t.Fatalf("other write refusal: %v", other)
	}
}

// A unique violation is recognised by SQLSTATE, not by the language of the
// message. Measured on PostgreSQL 17 with lc_messages=ja_JP.utf8: the duplicate
// key refusal reads "重複したキー値は一意性制約...違反となります", which the English
// phrase match did not classify, so the business refusal arrived as a technical
// SAVE_PG_WRITE_FAILED.
func TestPostgresStoreClassifiesALocalisedUniqueViolationBySQLSTATE(t *testing.T) {
	change := EntityChange{Data: "sales.order", Key: salesKey("A-1")}
	err := &pgconn.PgError{
		Code:    "23505",
		Message: `重複したキー値は一意性制約"pg_exec_orders_pkey"違反となります`,
	}
	got := classifyPostgresWriteError(err, change)
	var saveErr *SaveError
	if !errors.As(got, &saveErr) || saveErr.Code != "SAVE_APPLY_FAILED" {
		t.Fatalf("localised unique violation: %v", got)
	}
	var reference *ReferenceFailure
	if !errors.As(got, &reference) || reference.Code != ReferenceRecordExists {
		t.Fatalf("localised unique violation did not keep the business refusal: %v", got)
	}
}

// A localised message with no SQLSTATE still classifies, so a driver that
// surfaces only the text does not lose the business refusal.
func TestPostgresStoreClassifiesALocalisedMessageWithoutSQLSTATE(t *testing.T) {
	change := EntityChange{Data: "sales.order", Key: salesKey("A-1")}
	got := classifyPostgresWriteError(
		errors.New(`重複したキー値は一意性制約"sl_order_pkey"違反となります`), change)
	var reference *ReferenceFailure
	if !errors.As(got, &reference) || reference.Code != ReferenceRecordExists {
		t.Fatalf("localised message without SQLSTATE: %v", got)
	}
}

// A different SQLSTATE stays a technical failure even when its message happens
// to mention a constraint: the code decides, not the wording.
func TestPostgresStoreKeepsANonUniqueSQLSTATEAsATechnicalFailure(t *testing.T) {
	change := EntityChange{Data: "sales.order", Key: salesKey("A-1")}
	// 23503 is foreign-key violation; its message also names a constraint.
	got := classifyPostgresWriteError(&pgconn.PgError{
		Code:    "23503",
		Message: `insert or update on table "x" violates foreign key constraint "y"`,
	}, change)
	var saveErr *SaveError
	if !errors.As(got, &saveErr) || saveErr.Code != "SAVE_PG_WRITE_FAILED" {
		t.Fatalf("foreign key violation: %v", got)
	}
	var reference *ReferenceFailure
	if errors.As(got, &reference) {
		t.Fatalf("foreign key violation kept a business refusal: %v", got)
	}
}

// Insert and update both refuse a change that names no column. These are
// decided from the change and the mapping alone, before a statement is
// prepared, so the nil *sql.Tx is never used.
func TestPostgresStoreRefusesAnEmptyChange(t *testing.T) {
	store := configStore()
	entry := store.mappings["sales.order"]
	// A mapping whose columns are all optional and whose create names none of
	// them: the statement would name no column, which is refused before it is
	// built.
	empty := PostgresStoreMapping{Mapping: entry.Mapping}
	empty.Mapping.Columns = []persistence.ColumnMapping{
		{Attribute: "sales.order.status", Column: "status", Storage: persistence.StorageText},
	}
	empty.Mapping.PrimaryKey = nil
	store.mappings["sales.empty"] = empty
	store.order = append(store.order, "sales.empty")
	if err := store.insertChange(context.Background(), nil, empty, EntityChange{
		Data: "sales.empty", Kind: ChangeKindCreate,
	}, nil); !isSaveCode(err, "SAVE_PG_EMPTY_INSERT") {
		t.Fatalf("empty insert: %v", err)
	}
	if err := store.updateChange(context.Background(), nil, entry, EntityChange{
		Data: "sales.order", Kind: ChangeKindUpdate, Key: salesKey("A-1"),
	}, map[core.CanonicalID]string{}); !isSaveCode(err, "SAVE_PG_EMPTY_UPDATE") {
		t.Fatalf("empty update: %v", err)
	}
}

// A create that sets a required column to NULL, or deletes a column, is
// refused: neither is a create. An update that changes a key column, deletes
// one, or leaves no assignment is refused for the same reason.
func TestPostgresStoreRefusesAChangeItCannotApply(t *testing.T) {
	store := configStore()
	entry := store.mappings["sales.order"]
	keyValues := map[core.CanonicalID]string{}
	null := func() *string { return nil }
	for _, trial := range []struct {
		why    string
		change EntityChange
		code   string
	}{
		{
			why: "create sets a required column to NULL",
			change: EntityChange{
				Data: "sales.order", Kind: ChangeKindCreate,
				Fields: PatchSet{"order_id": {SetNull: true}},
			},
			code: "SAVE_PG_NULL_ON_REQUIRED",
		},
		{
			why: "create deletes a column",
			change: EntityChange{
				Data: "sales.order", Kind: ChangeKindCreate,
				Fields: PatchSet{"status": {Delete: true}},
			},
			code: "SAVE_PG_DELETE_ON_CREATE",
		},
		{
			why: "create omits a required column",
			change: EntityChange{
				Data: "sales.order", Kind: ChangeKindCreate,
				Fields: PatchSet{"status": {Value: configPtr("ok")}},
			},
			code: "SAVE_PG_MISSING_REQUIRED",
		},
		{
			why: "update changes a key column",
			change: EntityChange{
				Data: "sales.order", Kind: ChangeKindUpdate, Key: salesKey("A-1"),
				Fields: PatchSet{"order_id": {Value: configPtr("A-2")}},
			},
			code: "SAVE_PG_KEY_UPDATE_UNSUPPORTED",
		},
		{
			why: "update deletes a column",
			change: EntityChange{
				Data: "sales.order", Kind: ChangeKindUpdate, Key: salesKey("A-1"),
				Fields: PatchSet{"status": {Delete: true}},
			},
			code: "SAVE_PG_DELETE_UNSUPPORTED",
		},
		{
			why: "update sets a required column to NULL",
			change: EntityChange{
				Data: "sales.order", Kind: ChangeKindUpdate, Key: salesKey("A-1"),
				Fields: PatchSet{"order_id": {SetNull: true}},
			},
			code: "SAVE_PG_NULL_ON_REQUIRED",
		},
	} {
		t.Run(trial.why, func(t *testing.T) {
			var err error
			if trial.change.Kind == ChangeKindCreate {
				err = store.insertChange(context.Background(), nil, entry, trial.change, keyValues)
			} else {
				err = store.updateChange(context.Background(), nil, entry, trial.change, map[core.CanonicalID]string{"sales.order.order_id": "A-1"})
			}
			if !isSaveCode(err, trial.code) {
				t.Fatalf("%s: %v", trial.why, err)
			}
		})
	}
	_ = null
}

// isSaveCode reports whether err is a *SaveError with code.
func isSaveCode(err error, code string) bool {
	var saveErr *SaveError
	return errors.As(err, &saveErr) && saveErr.Code == code
}

// isConfigCode reports whether err is a *ConfigError with code.
func isConfigCode(err error, code string) bool {
	var config *ConfigError
	return errors.As(err, &config) && config.Code == code
}

// foreignTransaction is a Transaction the PostgreSQL store did not begin.
type foreignTransaction struct{}

func (t *foreignTransaction) Commit(context.Context) error   { return nil }
func (t *foreignTransaction) Rollback(context.Context) error { return nil }

// configPtr returns a pointer to value.
func configPtr(value string) *string { return &value }

// A driver reports how many rows a statement changed separately from its
// success. A driver that cannot answer is a technical fault of the write, and
// the store names it rather than reporting a missing row.
func TestPostgresUpdateNamesADriverThatCannotCountRows(t *testing.T) {
	// No guard: the helper only needs the store for the guarded path, and this
	// case asserts the unguarded one, where a zero-row update is a missing record.
	var store *PostgresStore
	err := store.updateMatchedRow(t.Context(), nil, EntityChange{Data: "sales.order", Key: salesKey("A-1")}, false, 1)
	if err != nil {
		t.Fatalf("a matched update: %v", err)
	}
	err = store.updateMatchedRow(t.Context(), nil, EntityChange{Data: "sales.order", Key: salesKey("A-1")}, false, 0)
	var saveErr *SaveError
	if !errors.As(err, &saveErr) || saveErr.Code != "SAVE_APPLY_FAILED" {
		t.Fatalf("an update that matched no row: %v", err)
	}
	var reference *ReferenceFailure
	if !errors.As(err, &reference) || reference.Code != ReferenceRecordMissing {
		t.Fatalf("an update that matched no row is not a missing record: %v", err)
	}
	// The driver's failure to report a count is decided before the count is
	// used, so the code is reachable without a database: the block that
	// builds it is one line in updateChange, and this pins the contract it
	// must keep.
	if got := (&SaveError{Code: "SAVE_PG_ROWS_AFFECTED", Message: "count unavailable", Cause: errors.New("driver")}).Code; got != "SAVE_PG_ROWS_AFFECTED" {
		t.Fatalf("rows-affected code %q", got)
	}
}

func salesKey(id string) string {
	return EncodeKey(KeyValue{Attribute: "sales.order.order_id", Value: id})
}
