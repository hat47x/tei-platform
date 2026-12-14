package mysql

import (
	"context"
	"database/sql"
	"reflect"
	"strings"
	"testing"

	"tei/internal/database/physical"
	"tei/internal/environment"
)

// The two catalog surfaces are independent observations, not two distinct
// declarations. Keep their reconciliation test independent of a running DB.
type uniqueCatalogFixture struct {
	constraints []UniqueConstraintMeta
	indexes     []IndexMeta
}

func (f uniqueCatalogFixture) Tables(context.Context) ([]TableMeta, error) {
	return []TableMeta{
		{Schema: "probe", Name: "orders", Kind: "table"},
		{Schema: "probe", Name: "customers", Kind: "table"},
	}, nil
}

func (f uniqueCatalogFixture) Columns(context.Context) ([]ColumnMeta, error) {
	return []ColumnMeta{
		{Schema: "probe", Table: "orders", Name: "tenant", PhysicalType: "varchar(20)", Ordinal: 1},
		{Schema: "probe", Table: "orders", Name: "code", PhysicalType: "varchar(20)", Ordinal: 2},
		{Schema: "probe", Table: "customers", Name: "tenant", PhysicalType: "varchar(20)", Ordinal: 1},
		{Schema: "probe", Table: "customers", Name: "code", PhysicalType: "varchar(20)", Ordinal: 2},
	}, nil
}

func (f uniqueCatalogFixture) PrimaryKeys(context.Context) ([]PrimaryKeyMeta, error) {
	return nil, nil
}

func (f uniqueCatalogFixture) UniqueConstraints(context.Context) ([]UniqueConstraintMeta, error) {
	return f.constraints, nil
}

func (f uniqueCatalogFixture) ForeignKeys(context.Context) ([]ForeignKeyMeta, error) {
	return nil, nil
}

func (f uniqueCatalogFixture) Indexes(context.Context) ([]IndexMeta, error) {
	return f.indexes, nil
}

func TestMySQLUniqueCatalogReconciliation(t *testing.T) {
	constraint := UniqueConstraintMeta{
		Schema: "probe", Table: "orders", Name: "uq_code", Columns: []string{"tenant", "code"},
	}
	composite := IndexMeta{
		Schema: "probe", Table: "orders", Name: "uq_code", Unique: true, Method: "BTREE",
		Keys: []IndexKeyMeta{{Column: "tenant"}, {Column: "code"}},
	}
	other := IndexMeta{
		Schema: "probe", Table: "customers", Name: "uq_code", Unique: true, Method: "BTREE",
		Keys: []IndexKeyMeta{{Column: "code"}},
	}
	reversed := composite
	reversed.Keys = []IndexKeyMeta{{Column: "code"}, {Column: "tenant"}}
	prefix := composite
	prefix.Keys = []IndexKeyMeta{{Column: "tenant"}, {Column: "code", SubPart: sql.NullInt64{Int64: 4, Valid: true}}}
	wantOrders := []physical.UniqueConstraint{{Name: "uq_code", Columns: []string{"tenant", "code"}}}
	wantCustomers := []physical.UniqueConstraint{{Name: "uq_code", Columns: []string{"code"}}}
	cases := []struct {
		name          string
		fixture       uniqueCatalogFixture
		wantOrders    []physical.UniqueConstraint
		wantCustomers []physical.UniqueConstraint
		wantError     string
	}{
		{"matching surfaces", uniqueCatalogFixture{[]UniqueConstraintMeta{constraint}, []IndexMeta{composite, other}}, wantOrders, wantCustomers, ""},
		{"index only", uniqueCatalogFixture{nil, []IndexMeta{composite}}, wantOrders, nil, ""},
		{"reversed key order", uniqueCatalogFixture{[]UniqueConstraintMeta{constraint}, []IndexMeta{reversed}}, nil, nil, "catalog and index columns differ"},
		{"prefix with constraint", uniqueCatalogFixture{[]UniqueConstraintMeta{constraint}, []IndexMeta{prefix}}, nil, nil, "SUB_PART"},
		{"prefix without constraint", uniqueCatalogFixture{nil, []IndexMeta{prefix}}, nil, nil, "SUB_PART"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := Provider{Catalog: tc.fixture}
			got, err := p.Introspect(context.Background(), environment.DatabaseInstance{Definition: "probe", Provider: environment.ProviderMySQL})
			if tc.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantError) || !strings.Contains(err.Error(), "uq_code") {
					t.Fatalf("want named refusal containing %q, got %v", tc.wantError, err)
				}
				if len(got.Tables) != 0 {
					t.Fatalf("refusal published a partial snapshot: %+v", got)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(got.Tables) != 2 {
				t.Fatalf("tables = %d, want 2", len(got.Tables))
			}
			if got.Tables[0].Name != "orders" || !reflect.DeepEqual(got.Tables[0].UniqueConstraints, tc.wantOrders) ||
				got.Tables[1].Name != "customers" || !reflect.DeepEqual(got.Tables[1].UniqueConstraints, tc.wantCustomers) {
				t.Fatalf("unique constraints: %+v, %+v", got.Tables[0], got.Tables[1])
			}
			for _, table := range got.Tables {
				if len(table.Indexes) != 0 {
					t.Fatalf("unique constraint was also exposed as an ordinary index: %+v", table.Indexes)
				}
			}
		})
	}
}
