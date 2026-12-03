package saveunit

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"tei/internal/core"
	"tei/internal/database/persistence"
)

// A diagnostic code is a contract: a caller branches on it and a reader treats it
// as something that can be returned. The repository's coverage ratchet
// (tools/repository-plan-check) reported 28 saveunit codes with no test naming
// them (#6758). These cases pin the part of that family reachable without a
// database, because those are the codes a configuration mistake produces.

func configErrorCode(t *testing.T, err error) string {
	t.Helper()
	if err == nil {
		t.Fatal("the mapping was accepted")
	}
	var configErr *ConfigError
	if !errors.As(err, &configErr) {
		t.Fatalf("the refusal is not a ConfigError: %v", err)
	}
	return configErr.Code
}

func saveErrorCode(t *testing.T, err error) string {
	t.Helper()
	if err == nil {
		t.Fatal("the key was accepted")
	}
	var saveErr *SaveError
	if !errors.As(err, &saveErr) {
		t.Fatalf("the refusal is not a SaveError: %v", err)
	}
	return saveErr.Code
}

// validMapping is the smallest mapping validatePostgresMapping accepts, so each
// case below changes exactly one thing and the refusal cannot come from another
// check.
func validMapping() PostgresStoreMapping {
	return PostgresStoreMapping{
		Mapping: persistence.Mapping{
			ID:           "sales_core.order",
			Database:     "sales_core",
			SemanticData: "sales.order",
			Table:        "orders",
			Columns: []persistence.ColumnMapping{
				{Attribute: "sales.order.order_id", Column: "order_id", Storage: persistence.StorageText},
			},
		},
		Key: []KeyPart{{Label: "order", Attribute: "sales.order.order_id"}},
	}
}

func TestValidatePostgresMappingNamesEveryRefusal(t *testing.T) {
	invalid := func(mutate func(*PostgresStoreMapping)) PostgresStoreMapping {
		m := validMapping()
		mutate(&m)
		return m
	}
	precision := 3
	cases := []struct {
		name  string
		value PostgresStoreMapping
		want  string
	}{
		{
			name:  "no semantic data",
			value: invalid(func(m *PostgresStoreMapping) { m.Mapping.SemanticData = "" }),
			want:  "SAVE_PG_NO_DATA",
		},
		{
			name:  "unsafe table identifier",
			value: invalid(func(m *PostgresStoreMapping) { m.Mapping.Table = `bad"table` }),
			want:  "SAVE_PG_UNSAFE_IDENTIFIER",
		},
		{
			name:  "no columns",
			value: invalid(func(m *PostgresStoreMapping) { m.Mapping.Columns = nil }),
			want:  "SAVE_PG_NO_COLUMNS",
		},
		{
			name: "unsafe column identifier",
			value: invalid(func(m *PostgresStoreMapping) {
				m.Mapping.Columns = []persistence.ColumnMapping{
					{Attribute: "sales.order.order_id", Column: `bad"col`, Storage: persistence.StorageText},
				}
			}),
			want: "SAVE_PG_UNSAFE_IDENTIFIER",
		},
		{
			name: "decimal precision on a non-decimal column",
			value: invalid(func(m *PostgresStoreMapping) {
				m.Mapping.Columns = []persistence.ColumnMapping{{
					Attribute: "sales.order.total",
					Column:    "total",
					Storage:   persistence.StorageText,
					Precision: &precision,
				}}
			}),
			want: "SAVE_PG_DECIMAL_WIDTH",
		},
		{
			name: "key part without a label",
			value: invalid(func(m *PostgresStoreMapping) {
				m.Key = []KeyPart{{Attribute: "sales.order.order_id"}}
			}),
			want: "SAVE_PG_KEY_LABEL_EMPTY",
		},
		{
			name: "duplicate key label",
			value: invalid(func(m *PostgresStoreMapping) {
				m.Key = []KeyPart{
					{Label: "order", Attribute: "sales.order.order_id"},
					{Label: "order", Attribute: "sales.order.order_id"},
				}
			}),
			want: "SAVE_PG_KEY_LABEL_DUPLICATE",
		},
		{
			name: "key binds an attribute the mapping does not store",
			value: invalid(func(m *PostgresStoreMapping) {
				m.Key = []KeyPart{{Label: "order", Attribute: "sales.order.customer_id"}}
			}),
			want: "SAVE_PG_KEY_ATTRIBUTE_UNMAPPED",
		},
	}
	if err := validatePostgresMapping(validMapping()); err != nil {
		t.Fatalf("the valid mapping was refused: %v", err)
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := configErrorCode(t, validatePostgresMapping(tc.value)); got != tc.want {
				t.Fatalf("code=%s want=%s", got, tc.want)
			}
		})
	}
}

// The store constructor refuses an unusable configuration before a query is ever
// sent, so its codes are reachable with a nil *sql.DB.
func TestNewPostgresStoreNamesItsConfigurationRefusals(t *testing.T) {
	if _, err := NewPostgresStore(nil, nil, nil); err == nil {
		t.Fatal("a store with no database was built")
	} else if got := configErrorCode(t, err); got != "SAVE_PG_NO_DATABASE" {
		t.Fatalf("code=%s", got)
	}
	if _, err := NewPostgresStore(&sql.DB{}, nil, nil); err == nil {
		t.Fatal("a store with no world was built")
	} else if got := configErrorCode(t, err); got != "SAVE_PG_NO_WORLD" {
		t.Fatalf("code=%s", got)
	}
	// A world with no mappings is the next refusal, and a duplicate mapping after
	// that. Both run before any query, so neither needs a database.
	if _, err := NewPostgresStore(&sql.DB{}, orderLineWorld(), nil); err == nil {
		t.Fatal("a store with no mapping was built")
	} else if got := configErrorCode(t, err); got != "SAVE_PG_NO_MAPPING" {
		t.Fatalf("code=%s", got)
	}
	duplicate := []PostgresStoreMapping{validMapping(), validMapping()}
	if _, err := NewPostgresStore(&sql.DB{}, orderLineWorld(), duplicate); err == nil {
		t.Fatal("a store with a duplicate mapping was built")
	} else if got := configErrorCode(t, err); got != "SAVE_PG_DUPLICATE_MAPPING" {
		t.Fatalf("code=%s", got)
	}
}

// parseKeyString and quotePostgresIdentifier are pure, so their codes are
// reachable without a database too.
func TestParseKeyStringNamesItsRefusals(t *testing.T) {
	columns := []keyColumn{
		{label: "order", mapped: persistence.ColumnMapping{Attribute: "sales.order.order_id", Column: "order_id"}},
	}
	cases := []struct {
		name string
		key  string
		want string
	}{
		{name: "empty key", key: "", want: "SAVE_PG_KEY_EMPTY"},
		{name: "too many parts", key: "ORD-1|extra", want: "SAVE_PG_KEY_MALFORMED"},
		{name: "missing part", key: "", want: "SAVE_PG_KEY_EMPTY"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := parseKeyString(core.CanonicalID("sales.order"), tc.key, columns)
			if got := saveErrorCode(t, err); got != tc.want {
				t.Fatalf("code=%s want=%s", got, tc.want)
			}
		})
	}
}

func TestQuotePostgresIdentifierRefusesUnsafeNames(t *testing.T) {
	for _, name := range []string{`bad"name`, "", "has space", "1leading"} {
		_, err := quotePostgresIdentifier(name)
		if err == nil {
			t.Fatalf("name=%q was accepted", name)
		}
		if got := configErrorCode(t, err); got != "SAVE_PG_UNSAFE_IDENTIFIER" {
			t.Fatalf("name=%q code=%s", name, got)
		}
	}
	// The accepting side must hold too, or the refusal above proves nothing.
	for _, name := range []string{"orders", "_private", "t2"} {
		if _, err := quotePostgresIdentifier(name); err != nil {
			t.Fatalf("name=%q was refused: %v", name, err)
		}
	}
}

// ApplyChanges refuses before it reaches SQL when the transaction did not come
// from this store, so that code is reachable without a database.
func TestApplyChangesRefusesAForeignTransaction(t *testing.T) {
	store, err := NewPostgresStore(&sql.DB{}, orderLineWorld(), []PostgresStoreMapping{validMapping()})
	if err != nil {
		t.Fatalf("the store was not built: %v", err)
	}
	_, _, applyErr := store.ApplyChanges(context.Background(), &SaveUnit{
		World:   orderLineWorld(),
		Changes: []EntityChange{{Data: "sales.order", Kind: ChangeKindCreate, Key: "ORD-1"}},
	}, nil)
	if applyErr == nil {
		t.Fatal("a nil transaction was accepted")
	}
	var saveErr *SaveError
	if !errors.As(applyErr, &saveErr) {
		t.Fatalf("the refusal is not a SaveError: %v", applyErr)
	}
	if saveErr.Code != "SAVE_PG_TRANSACTION" {
		t.Fatalf("code=%s", saveErr.Code)
	}
}

// mappingFor is pure: a Data the store has no mapping for is refused by its own
// code, without touching a database.
func TestMappingForRefusesAnUnknownData(t *testing.T) {
	store, err := NewPostgresStore(&sql.DB{}, orderLineWorld(), []PostgresStoreMapping{validMapping()})
	if err != nil {
		t.Fatalf("the store was not built: %v", err)
	}
	_, mapErr := store.mappingFor(core.CanonicalID("sales.unmapped"))
	if mapErr == nil {
		t.Fatal("an unmapped Data was accepted")
	}
	var configErr *ConfigError
	if !errors.As(mapErr, &configErr) {
		t.Fatalf("the refusal is not a ConfigError: %v", mapErr)
	}
	if configErr.Code != "SAVE_PG_NO_MAPPING_FOR_DATA" {
		t.Fatalf("code=%s", configErr.Code)
	}
}

func TestPostgresValueRefusesInvalidStorageValue(t *testing.T) {
	column := persistence.ColumnMapping{Attribute: "sales.order.quantity", Column: "quantity", Storage: persistence.StorageInt64}
	for _, value := range []string{"not-an-integer", "9223372036854775808"} {
		_, err := postgresValue(column, value)
		if code := saveErrorCode(t, err); code != "SAVE_PG_VALUE_TYPE" {
			t.Fatalf("value=%q: code=%s", value, code)
		}
	}
	value, err := postgresValue(column, "42")
	if err != nil || value != int64(42) {
		t.Fatalf("valid int64: value=%v, err=%v", value, err)
	}
}
