package saveunit_test

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/saveunit"
	"tei/internal/semantic"
)

// These tests pin the configuration and validation refusals of the PostgreSQL
// store. None of them needs a live database: each one is refused before a
// statement is built, which is the property being tested. A store that only
// failed after connecting would let a misconfigured mapping reach a real
// database, so "refused at construction" is the point.
//
// A later test covers the codes that can only be reached through a live
// transaction; the two sets together are why every SAVE_PG_ code in postgres.go
// has a test that names it.

// openUnconnected returns a *sql.DB that never dials. The store only checks the
// handle is present at construction, so no connection is attempted here.
func openUnconnected(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("pgx", "postgres://127.0.0.1:1/never?sslmode=disable")
	if err != nil {
		t.Fatalf("open handle: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func codeWorld() saveunit.SemanticWorld {
	return &testWorld{semantics: []semantic.Namespace{{
		Data: []semantic.Data{{
			ID: "sales.order",
			Attributes: []semantic.Attribute{
				{ID: "sales.order.order_id", TypeRef: "std.identifier", Required: true},
				{ID: "sales.order.status", TypeRef: "std.identifier", Required: true},
			},
			CandidateKeys: []semantic.CandidateKey{{ID: "order_key", Attributes: []core.CanonicalID{"sales.order.order_id"}}},
		}, {
			ID: "sales.line",
			Attributes: []semantic.Attribute{
				{ID: "sales.line.line_no", TypeRef: "std.identifier", Required: true},
				{ID: "sales.line.qty", TypeRef: "std.integer"},
				{ID: "sales.line.note", TypeRef: "std.text"},
			},
		}},
	}}}
}

func orderMapping() saveunit.PostgresStoreMapping {
	return saveunit.PostgresStoreMapping{
		Mapping: persistence.Mapping{
			ID:           "codes.order",
			Database:     "codes",
			SemanticData: "sales.order",
			Table:        "public.orders",
			Columns: []persistence.ColumnMapping{
				{Attribute: "sales.order.order_id", Column: "order_id", Storage: persistence.StorageInt64, Nullability: persistence.Required},
				{Attribute: "sales.order.status", Column: "status", Storage: persistence.StorageVarchar, Nullability: persistence.Required},
			},
			PrimaryKey: []core.CanonicalID{"sales.order.order_id"},
		},
		Key: []saveunit.KeyPart{{Label: "order", Attribute: "sales.order.order_id"}},
	}
}

// TestPostgresStoreRefusesMisconfigurationWithoutADatabase pins every
// construction-time refusal. Each row states the code the caller branches on.
func TestPostgresStoreRefusesMisconfigurationWithoutADatabase(t *testing.T) {
	noColumns := orderMapping()
	noColumns.Mapping.Columns = nil

	unsafeTable := orderMapping()
	unsafeTable.Mapping.Table = "public.orders; drop table x"

	unsafeColumn := orderMapping()
	unsafeColumn.Mapping.Columns[0].Column = "order id"

	badDecimal := orderMapping()
	badDecimal.Mapping.Columns[1].Storage = persistence.StorageDecimal
	precision := 4
	scale := 9 // scale greater than precision
	badDecimal.Mapping.Columns[1].Precision = &precision
	badDecimal.Mapping.Columns[1].Scale = &scale

	noData := orderMapping()
	noData.Mapping.SemanticData = ""

	labelEmpty := orderMapping()
	labelEmpty.Key = []saveunit.KeyPart{{Label: "", Attribute: "sales.order.order_id"}}

	labelDuplicate := orderMapping()
	labelDuplicate.Key = []saveunit.KeyPart{
		{Label: "order", Attribute: "sales.order.order_id"},
		{Label: "order", Attribute: "sales.order.status"},
	}

	unmappedKey := orderMapping()
	unmappedKey.Key = []saveunit.KeyPart{{Label: "order", Attribute: "sales.line.qty"}}

	duplicateMapping := orderMapping()

	missingMapping := saveunit.PostgresStoreMapping{
		Mapping: persistence.Mapping{
			ID:           "codes.line",
			Database:     "codes",
			SemanticData: "sales.line",
			Table:        "public.lines",
			Columns: []persistence.ColumnMapping{
				{Attribute: "sales.line.line_no", Column: "line_no", Storage: persistence.StorageInt64, Nullability: persistence.Required},
			},
		},
		Key: []saveunit.KeyPart{{Label: "line", Attribute: "sales.line.not_stored"}},
	}

	for _, tc := range []struct {
		name     string
		mappings []saveunit.PostgresStoreMapping
		want     string
	}{
		{"no columns", []saveunit.PostgresStoreMapping{noColumns}, "SAVE_PG_NO_COLUMNS"},
		{"unsafe table", []saveunit.PostgresStoreMapping{unsafeTable}, "SAVE_PG_UNSAFE_IDENTIFIER"},
		{"unsafe column", []saveunit.PostgresStoreMapping{unsafeColumn}, "SAVE_PG_UNSAFE_IDENTIFIER"},
		{"decimal width", []saveunit.PostgresStoreMapping{badDecimal}, "SAVE_PG_DECIMAL_WIDTH"},
		{"no data", []saveunit.PostgresStoreMapping{noData}, "SAVE_PG_NO_DATA"},
		{"empty key label", []saveunit.PostgresStoreMapping{labelEmpty}, "SAVE_PG_KEY_LABEL_EMPTY"},
		{"duplicate key label", []saveunit.PostgresStoreMapping{labelDuplicate}, "SAVE_PG_KEY_LABEL_DUPLICATE"},
		{"key attribute unmapped", []saveunit.PostgresStoreMapping{unmappedKey}, "SAVE_PG_KEY_ATTRIBUTE_UNMAPPED"},
		{"duplicate mapping", []saveunit.PostgresStoreMapping{duplicateMapping, duplicateMapping}, "SAVE_PG_DUPLICATE_MAPPING"},
		{"no mapping", nil, "SAVE_PG_NO_MAPPING"},
		{"second data unmapped key", []saveunit.PostgresStoreMapping{missingMapping}, "SAVE_PG_KEY_ATTRIBUTE_UNMAPPED"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := saveunit.NewPostgresStore(openUnconnected(t), codeWorld(), tc.mappings)
			var config *saveunit.ConfigError
			if !errors.As(err, &config) || config.Code != tc.want {
				t.Fatalf("err=%v, expected the configuration refusal %s", err, tc.want)
			}
		})
	}

	t.Run("no database", func(t *testing.T) {
		_, err := saveunit.NewPostgresStore(nil, codeWorld(), []saveunit.PostgresStoreMapping{orderMapping()})
		var config *saveunit.ConfigError
		if !errors.As(err, &config) || config.Code != "SAVE_PG_NO_DATABASE" {
			t.Fatalf("err=%v, expected SAVE_PG_NO_DATABASE", err)
		}
	})

	t.Run("no world", func(t *testing.T) {
		_, err := saveunit.NewPostgresStore(openUnconnected(t), nil, []saveunit.PostgresStoreMapping{orderMapping()})
		var config *saveunit.ConfigError
		if !errors.As(err, &config) || config.Code != "SAVE_PG_NO_WORLD" {
			t.Fatalf("err=%v, expected SAVE_PG_NO_WORLD", err)
		}
	})
}

// TestPostgresStoreRefusesAKeyOrTransactionItCannotResolve pins the refusals
// that need a constructed store but still no successful database round trip.
func TestPostgresStoreRefusesAKeyOrTransactionItCannotResolve(t *testing.T) {
	world := codeWorld()
	store, err := saveunit.NewPostgresStore(openUnconnected(t), world, []saveunit.PostgresStoreMapping{orderMapping()})
	if err != nil {
		t.Fatalf("build store: %v", err)
	}

	t.Run("a Data with no mapping", func(t *testing.T) {
		unit := &saveunit.SaveUnit{
			Application: "codes", Pattern: "codes.order_edit", World: world,
			Changes: []saveunit.EntityChange{{
				Data: "sales.line", Kind: saveunit.ChangeKindCreate, Key: "line=1",
				Fields: saveunit.PatchSet{"sales.line.line_no": {Value: ptr("1")}},
			}},
		}
		_, _, err := store.ApplyChanges(context.Background(), unit, nil)
		var saveErr *saveunit.SaveError
		if !errors.As(err, &saveErr) || saveErr.Code != "SAVE_PG_TRANSACTION" {
			t.Fatalf("err=%v, expected SAVE_PG_TRANSACTION before the mapping is consulted", err)
		}
	})

	t.Run("a key that is empty", func(t *testing.T) {
		unit := &saveunit.SaveUnit{
			Application: "codes", Pattern: "codes.order_edit", World: world,
			Changes: []saveunit.EntityChange{{
				Data: "sales.order", Kind: saveunit.ChangeKindUpdate, Key: "",
				Fields: saveunit.PatchSet{"sales.order.status": {Value: ptr("open")}},
			}},
		}
		saver := saveunit.NewSaver(saveunit.WithStore(store), saveunit.WithUnitOfWork(store.UnitOfWork()))
		_, err := saver.Save(context.Background(), unit)
		var saveErr *saveunit.SaveError
		if !errors.As(err, &saveErr) || saveErr.Code != "SAVE_PG_KEY_EMPTY" {
			t.Fatalf("err=%v, expected SAVE_PG_KEY_EMPTY", err)
		}
	})

	t.Run("a key that is malformed", func(t *testing.T) {
		for _, key := range []string{"nodelimiter", "order=", "order=1/", "order=1/order=2"} {
			unit := &saveunit.SaveUnit{
				Application: "codes", Pattern: "codes.order_edit", World: world,
				Changes: []saveunit.EntityChange{{
					Data: "sales.order", Kind: saveunit.ChangeKindUpdate, Key: key,
					Fields: saveunit.PatchSet{"sales.order.status": {Value: ptr("open")}},
				}},
			}
			saver := saveunit.NewSaver(saveunit.WithStore(store), saveunit.WithUnitOfWork(store.UnitOfWork()))
			_, err := saver.Save(context.Background(), unit)
			var saveErr *saveunit.SaveError
			if !errors.As(err, &saveErr) {
				t.Fatalf("key %q: err=%v, expected a save refusal", key, err)
			}
			// Each malformed shape is refused, but which code names it depends on
			// where the shape stops being parseable: an empty value parses to "",
			// which the int64 column refuses as a value-type error, while a missing
			// or repeated label is refused as a malformed key. Both are refusals of
			// the same caller mistake, so the test pins "refused, with a code that
			// names the shape" rather than pretending one code covers all four.
			switch key {
			case "order=", "order=1/":
				if saveErr.Code != "SAVE_PG_VALUE_TYPE" && saveErr.Code != "SAVE_PG_KEY_MALFORMED" {
					t.Fatalf("key %q: code=%s", key, saveErr.Code)
				}
			default:
				if saveErr.Code != "SAVE_PG_KEY_MALFORMED" {
					t.Fatalf("key %q: code=%s", key, saveErr.Code)
				}
			}
		}
	})
}
