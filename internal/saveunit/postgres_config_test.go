package saveunit_test

import (
	"database/sql"
	"errors"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/saveunit"
	"tei/internal/semantic"
)

// A *sql.DB that reaches no server. The store decides every case below from its
// arguments, before it prepares a statement, so no connection is opened.
func noDatabase() *sql.DB { return &sql.DB{} }

// configWorld declares the one Data the mappings below name.
func configWorld() saveunit.SemanticWorld {
	return &configTestWorld{semantics: []semantic.Namespace{{
		Data: []semantic.Data{{
			ID: "sales.order",
			Attributes: []semantic.Attribute{
				{ID: "sales.order.order_id", TypeRef: "std.identifier", Required: true},
			},
		}},
	}}}
}

type configTestWorld struct{ semantics []semantic.Namespace }

func (w *configTestWorld) Semantics() []semantic.Namespace { return w.semantics }

// configColumns is one mapped column the mappings start from.
func configColumns() []persistence.ColumnMapping {
	return []persistence.ColumnMapping{{
		Attribute: "sales.order.order_id",
		Column:    "order_id",
		Storage:   persistence.StorageText,
	}}
}

// configMapping is a mapping the store accepts; each case breaks one field.
func configMapping(mutate func(*persistence.Mapping)) persistence.Mapping {
	m := persistence.Mapping{
		ID:           "sl_core.order",
		Database:     "sl_core",
		SemanticData: "sales.order",
		Table:        "public.sl_order",
		Columns:      configColumns(),
		PrimaryKey:   []core.CanonicalID{"sales.order.order_id"},
	}
	if mutate != nil {
		mutate(&m)
	}
	return m
}

// A store refuses a mapping it cannot apply before it reaches PostgreSQL. Each
// case breaks exactly one declaration, so the code that comes back is the one
// that declaration produces.
func TestPostgresStoreRefusesAnUnusableMapping(t *testing.T) {
	for _, trial := range []struct {
		why    string
		mutate func(*persistence.Mapping)
		code   string
	}{
		{
			why:    "no semantic data",
			mutate: func(m *persistence.Mapping) { m.SemanticData = "" },
			code:   "SAVE_PG_NO_DATA",
		},
		{
			why:    "no columns",
			mutate: func(m *persistence.Mapping) { m.Columns = nil; m.PrimaryKey = nil },
			code:   "SAVE_PG_NO_COLUMNS",
		},
		{
			why: "decimal declares precision without scale",
			mutate: func(m *persistence.Mapping) {
				precision := 12
				m.Columns = []persistence.ColumnMapping{{
					Attribute: "sales.order.order_id",
					Column:    "order_id",
					Storage:   persistence.StorageDecimal,
					Precision: &precision,
				}}
			},
			code: "SAVE_PG_DECIMAL_WIDTH",
		},
		{
			why:    "table name is not an identifier",
			mutate: func(m *persistence.Mapping) { m.Table = "public.sl_order; DROP TABLE users" },
			code:   "SAVE_PG_UNSAFE_IDENTIFIER",
		},
	} {
		t.Run(trial.why, func(t *testing.T) {
			entry := saveunit.PostgresStoreMapping{
				Mapping: configMapping(trial.mutate),
				Key:     []saveunit.KeyPart{{Label: "orderId", Attribute: "sales.order.order_id"}},
			}
			_, err := saveunit.NewPostgresStore(noDatabase(), configWorld(), []saveunit.PostgresStoreMapping{entry})
			if err == nil {
				t.Fatalf("%s was accepted", trial.why)
			}
			var config *saveunit.ConfigError
			if !errors.As(err, &config) {
				t.Fatalf("%s did not report a ConfigError: %v", trial.why, err)
			}
			if config.Code != trial.code {
				t.Fatalf("%s: code %q, want %q (%v)", trial.why, config.Code, trial.code, err)
			}
		})
	}
}

// The key binding is checked against the mapped columns. Each case below names
// a key the mapping cannot provide.
func TestPostgresStoreRefusesAnUnusableKeyBinding(t *testing.T) {
	for _, trial := range []struct {
		why  string
		key  []saveunit.KeyPart
		code string
	}{
		{
			why:  "key attribute has no column",
			key:  []saveunit.KeyPart{{Label: "absent", Attribute: "sales.order.absent"}},
			code: "SAVE_PG_KEY_ATTRIBUTE_UNMAPPED",
		},
		{
			why:  "key label is empty",
			key:  []saveunit.KeyPart{{Label: "", Attribute: "sales.order.order_id"}},
			code: "SAVE_PG_KEY_LABEL_EMPTY",
		},
		{
			why: "key label repeats",
			key: []saveunit.KeyPart{
				{Label: "id", Attribute: "sales.order.order_id"},
				{Label: "id", Attribute: "sales.order.order_id"},
			},
			code: "SAVE_PG_KEY_LABEL_DUPLICATE",
		},
	} {
		t.Run(trial.why, func(t *testing.T) {
			entry := saveunit.PostgresStoreMapping{Mapping: configMapping(nil), Key: trial.key}
			_, err := saveunit.NewPostgresStore(noDatabase(), configWorld(), []saveunit.PostgresStoreMapping{entry})
			if err == nil {
				t.Fatalf("%s was accepted", trial.why)
			}
			var config *saveunit.ConfigError
			if !errors.As(err, &config) {
				t.Fatalf("%s did not report a ConfigError: %v", trial.why, err)
			}
			if config.Code != trial.code {
				t.Fatalf("code %q, want %q (%v)", config.Code, trial.code, err)
			}
		})
	}
}

// A missing constructor argument names itself, so a caller reads the fault from
// the code rather than from a sentence.
func TestPostgresStoreNamesTheMissingConstructorArgument(t *testing.T) {
	for _, trial := range []struct {
		why  string
		code string
		call func() error
	}{
		{
			why:  "no database",
			code: "SAVE_PG_NO_DATABASE",
			call: func() error {
				_, err := saveunit.NewPostgresStore(nil, configWorld(), nil)
				return err
			},
		},
		{
			why:  "no world",
			code: "SAVE_PG_NO_WORLD",
			call: func() error {
				_, err := saveunit.NewPostgresStore(noDatabase(), nil, nil)
				return err
			},
		},
		{
			why:  "no mapping",
			code: "SAVE_PG_NO_MAPPING",
			call: func() error {
				_, err := saveunit.NewPostgresStore(noDatabase(), configWorld(), nil)
				return err
			},
		},
	} {
		t.Run(trial.why, func(t *testing.T) {
			err := trial.call()
			var config *saveunit.ConfigError
			if !errors.As(err, &config) {
				t.Fatalf("%s did not report a ConfigError: %v", trial.why, err)
			}
			if config.Code != trial.code {
				t.Fatalf("code %q, want %q", config.Code, trial.code)
			}
			if !strings.HasPrefix(config.Error(), trial.code) {
				t.Fatalf("the message does not start with its code: %q", config.Error())
			}
		})
	}
}
