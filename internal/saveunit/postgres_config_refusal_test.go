package saveunit

import (
	"database/sql"
	"errors"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/database/persistence"
)

// The configuration refusals below were declared in postgres.go but no test
// mentioned them, so tools/repository-plan-check's coverage ratchet failed on
// the whole repository. They are reachable without a database connection: each
// one is a check on the mapping the caller supplied, and the store refuses to
// exist rather than run on a mapping it cannot trust.
//
// A test that only greps for the code string would silence the ratchet without
// showing the code is reachable. These tests build the real input, call the
// constructor, and assert the code and that the error carries a message.

// pgMappingFixture is the smallest mapping the constructor accepts, so each case
// can break exactly one part of it.
func pgMappingFixture() PostgresStoreMapping {
	return PostgresStoreMapping{
		Mapping: persistence.Mapping{
			ID:           "pg_core.order",
			Database:     "pg_core",
			SemanticData: core.CanonicalID("sales.order"),
			Table:        "public.pg_order",
			Columns: []persistence.ColumnMapping{
				{
					Attribute: "sales.order.order_id", Column: "order_id",
					Storage: persistence.StorageInt64, Nullability: persistence.Required,
				},
			},
			PrimaryKey: []core.CanonicalID{"sales.order.order_id"},
		},
		Key: []KeyPart{{Label: "order", Attribute: "sales.order.order_id"}},
	}
}

// pgWorld is a non-nil SemanticWorld. The constructor only checks that one was
// given; the mapping under test is what the cases vary.
func pgWorld() SemanticWorld { return orderLineWorld() }

func assertConfigError(t *testing.T, err error, wantCode string) {
	t.Helper()
	if err == nil {
		t.Fatalf("want a %s refusal, got nil", wantCode)
	}
	var cfgErr *ConfigError
	if !errors.As(err, &cfgErr) {
		t.Fatalf("want a ConfigError, got %T: %v", err, err)
	}
	if cfgErr.Code != wantCode {
		t.Fatalf("code = %s, want %s (%s)", cfgErr.Code, wantCode, cfgErr.Message)
	}
	if strings.TrimSpace(cfgErr.Message) == "" {
		t.Fatalf("%s carries no message; a caller cannot say what to fix", wantCode)
	}
}

func TestPostgresStoreRefusesMissingDatabase(t *testing.T) {
	// A nil *sql.DB cannot be typed into the interface by accident: this is the
	// exact argument a caller passes when configuration did not provide a pool.
	_, err := NewPostgresStore(nil, pgWorld(), []PostgresStoreMapping{pgMappingFixture()})
	assertConfigError(t, err, "SAVE_PG_NO_DATABASE")
}

func TestPostgresStoreRefusesMissingWorld(t *testing.T) {
	_, err := NewPostgresStore(&sql.DB{}, nil, []PostgresStoreMapping{pgMappingFixture()})
	assertConfigError(t, err, "SAVE_PG_NO_WORLD")
}

func TestPostgresStoreRefusesNoMapping(t *testing.T) {
	_, err := NewPostgresStore(&sql.DB{}, pgWorld(), nil)
	assertConfigError(t, err, "SAVE_PG_NO_MAPPING")
}

func TestPostgresStoreRefusesADuplicateMapping(t *testing.T) {
	first := pgMappingFixture()
	second := pgMappingFixture()
	second.Mapping.ID = "pg_core.order_again"
	second.Mapping.Table = "public.pg_order_again"
	_, err := NewPostgresStore(&sql.DB{}, pgWorld(), []PostgresStoreMapping{first, second})
	assertConfigError(t, err, "SAVE_PG_DUPLICATE_MAPPING")
}

func TestPostgresStoreRefusesAMappingWithNoData(t *testing.T) {
	m := pgMappingFixture()
	m.Mapping.SemanticData = ""
	_, err := NewPostgresStore(&sql.DB{}, pgWorld(), []PostgresStoreMapping{m})
	assertConfigError(t, err, "SAVE_PG_NO_DATA")
}

func TestPostgresStoreRefusesAMappingWithNoColumns(t *testing.T) {
	m := pgMappingFixture()
	m.Mapping.Columns = nil
	_, err := NewPostgresStore(&sql.DB{}, pgWorld(), []PostgresStoreMapping{m})
	assertConfigError(t, err, "SAVE_PG_NO_COLUMNS")
}

func TestPostgresStoreRefusesAnUnsafeTableName(t *testing.T) {
	// The table name is model-owned text, not a Go identifier. A name that needs
	// quoting beyond schema.table is refused instead of quoted by guesswork.
	m := pgMappingFixture()
	m.Mapping.Table = "public.pg_order; DROP TABLE users"
	_, err := NewPostgresStore(&sql.DB{}, pgWorld(), []PostgresStoreMapping{m})
	assertConfigError(t, err, "SAVE_PG_UNSAFE_IDENTIFIER")
}

func TestPostgresStoreRefusesAnUnsafeColumnName(t *testing.T) {
	m := pgMappingFixture()
	m.Mapping.Columns[0].Column = "order id"
	_, err := NewPostgresStore(&sql.DB{}, pgWorld(), []PostgresStoreMapping{m})
	assertConfigError(t, err, "SAVE_PG_UNSAFE_IDENTIFIER")
}

func TestPostgresStoreAcceptsTheFixtureMapping(t *testing.T) {
	// The positive control: without it, a constructor that refused everything
	// would satisfy every test above.
	store, err := NewPostgresStore(&sql.DB{}, pgWorld(), []PostgresStoreMapping{pgMappingFixture()})
	if err != nil {
		t.Fatalf("the accepted mapping was refused: %v", err)
	}
	if store == nil {
		t.Fatal("no store was returned for an accepted mapping")
	}
}

func TestPostgresStoreRefusesAnEmptyKeyLabel(t *testing.T) {
	m := pgMappingFixture()
	m.Key[0].Label = ""
	_, err := NewPostgresStore(&sql.DB{}, pgWorld(), []PostgresStoreMapping{m})
	assertConfigError(t, err, "SAVE_PG_KEY_LABEL_EMPTY")
}

func TestPostgresStoreRefusesADuplicateKeyLabel(t *testing.T) {
	m := pgMappingFixture()
	m.Key = append(m.Key, KeyPart{Label: "order", Attribute: "sales.order.order_id"})
	_, err := NewPostgresStore(&sql.DB{}, pgWorld(), []PostgresStoreMapping{m})
	assertConfigError(t, err, "SAVE_PG_KEY_LABEL_DUPLICATE")
}

func TestPostgresStoreRefusesAKeyPartThatIsNotAStoredColumn(t *testing.T) {
	m := pgMappingFixture()
	m.Key[0].Attribute = "sales.order.not_stored"
	_, err := NewPostgresStore(&sql.DB{}, pgWorld(), []PostgresStoreMapping{m})
	assertConfigError(t, err, "SAVE_PG_KEY_ATTRIBUTE_UNMAPPED")
}

// --- key-string parsing -----------------------------------------------------
// parseKeyString is pure: it reads the caller's "label=value/label=value" key
// against the declared columns. Every branch below is reachable without a
// database, and each code says what the caller must change.

func pgKeyColumns() []keyColumn {
	return []keyColumn{
		{label: "order", mapped: persistence.ColumnMapping{Attribute: "sales.order.order_id", Column: "order_id"}},
		{label: "line", mapped: persistence.ColumnMapping{Attribute: "sales.order.line_no", Column: "line_no"}},
	}
}

func TestParseKeyStringAcceptsTheDeclaredShape(t *testing.T) {
	got, err := parseKeyString("sales.order", twoPartKey("ORD-1", "2"), pgKeyColumns())
	if err != nil {
		t.Fatalf("the declared key shape was refused: %v", err)
	}
	if got["order"] != "ORD-1" || got["line"] != "2" {
		t.Fatalf("parsed values = %#v", got)
	}
}

func TestParseKeyStringRefusesAnEmptyKeyWhenPartsAreDeclared(t *testing.T) {
	_, err := parseKeyString("sales.order", "", pgKeyColumns())
	assertSaveError(t, err, "SAVE_PG_KEY_EMPTY")
}

func TestParseKeyStringAcceptsAnEmptyKeyWhenNoPartsAreDeclared(t *testing.T) {
	// The positive counterpart: a Data with no declared key part is saved with an
	// empty key, and refusing that would break those mappings.
	got, err := parseKeyString("sales.order", "", nil)
	if err != nil {
		t.Fatalf("an empty key with no declared parts was refused: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("got %#v, want no values", got)
	}
}

func TestParseKeyStringRefusesAnEmptyPart(t *testing.T) {
	_, err := parseKeyString("sales.order", "order=ORD-1//line=2", pgKeyColumns())
	assertSaveError(t, err, "SAVE_PG_KEY_MALFORMED")
}

func TestParseKeyStringRefusesAPartWithoutLabelValue(t *testing.T) {
	for name, key := range map[string]string{
		"no equals":    "order=ORD-1/line2",
		"equals first": "order=ORD-1/=2",
		"label only":   "order=ORD-1/line",
	} {
		t.Run(name, func(t *testing.T) {
			_, err := parseKeyString("sales.order", key, pgKeyColumns())
			assertSaveError(t, err, "SAVE_PG_KEY_MALFORMED")
		})
	}
}

func TestParseKeyStringRefusesARepeatedLabel(t *testing.T) {
	_, err := parseKeyString("sales.order", salesKey("ORD-1")+salesKey("ORD-2"), pgKeyColumns())
	assertSaveError(t, err, "SAVE_PG_KEY_MALFORMED")
}

func TestParseKeyStringRefusesAMissingDeclaredPart(t *testing.T) {
	_, err := parseKeyString("sales.order", salesKey("ORD-1"), pgKeyColumns())
	assertSaveError(t, err, "SAVE_PG_KEY_MISMATCH")
}

func TestParseKeyStringRefusesAnUndeclaredLabel(t *testing.T) {
	_, err := parseKeyString("sales.order", twoPartKey("ORD-1", "2")+EncodeKey(KeyValue{Attribute: "sales.order.extra", Value: "9"}), pgKeyColumns())
	assertSaveError(t, err, "SAVE_PG_KEY_MISMATCH")
}

func assertSaveError(t *testing.T, err error, wantCode string) {
	t.Helper()
	if err == nil {
		t.Fatalf("want a %s refusal, got nil", wantCode)
	}
	var saveErr *SaveError
	if !errors.As(err, &saveErr) {
		t.Fatalf("want a SaveError, got %T: %v", err, err)
	}
	if saveErr.Code != wantCode {
		t.Fatalf("code = %s, want %s (%s)", saveErr.Code, wantCode, saveErr.Message)
	}
	if strings.TrimSpace(saveErr.Message) == "" {
		t.Fatalf("%s carries no message; a caller cannot say what to fix", wantCode)
	}
}

func twoPartKey(order, line string) string {
	return EncodeKey(KeyValue{Attribute: "sales.order.order_id", Value: order}, KeyValue{Attribute: "sales.order.line_no", Value: line})
}
