//go:build !tei_order_only && !tei_repair_only

package main

import (
	"net/http"
	"strings"
	"testing"

	"tei/internal/database/persistence"
	"tei/internal/ir"
)

func TestDeclaredWriterIsAnExactSingleExpectation(t *testing.T) {
	const a = "development/sales/sales_core.order_line"
	const b = "development/other/other_core.order_line"
	for _, tc := range []struct {
		want     string
		values   []string
		accepted bool
	}{
		{"", nil, true}, {"", []string{a}, false}, {a, nil, false}, {a, []string{a}, true},
		{a, []string{b}, false}, {a, []string{a, b}, false}, {a, []string{a, a}, false},
		{a, []string{a + "," + b}, false},
	} {
		h := make(http.Header)
		for _, v := range tc.values {
			h.Add("X-Tei-Writer", v)
		}
		if matchesDeclaredWriter(h, tc.want) != tc.accepted {
			t.Errorf("Host %q, request %q: want match=%t", tc.want, tc.values, tc.accepted)
		}
	}
}

func TestDeclaredWriterScopeUsesMappedNames(t *testing.T) {
	w := ir.World{Persistence: []persistence.Mapping{{
		SemanticData: "sales.order_line", Table: "legacy.items",
		Columns: []persistence.ColumnMapping{{Attribute: "sales.order_line.order_line_id", Column: "item_key"}},
		RelationStorage: []persistence.RelationStorageMapping{{
			Relation:   declaredOrderScopeRelation,
			Components: []persistence.RelationStorageComponentMapping{{SourceAttribute: declaredOrderScopeAttribute, Column: "parent_key"}},
		}},
	}}}
	got, err := orderLineScopeQuery(w)
	if err != nil || got != `select "parent_key"::text from "legacy"."items" where "item_key"::text = $1` {
		t.Fatalf("scope query = %q (%v)", got, err)
	}
	w.Persistence[0].RelationStorage = nil
	if _, err := orderLineScopeQuery(w); err == nil {
		t.Fatal("unmapped scope must never fall back to the reference table")
	}
}

func TestDeclaredWriterRejectsIncompletePhysicalIdentity(t *testing.T) {
	for _, in := range [][3]string{{"", "a", "1"}, {"password=private", "", "1"}, {"password=private", "a", ""}, {"postgres://%zz:private", "a", "1"}} {
		db, err := openDeclaredWriter(in[0], in[1], in[2])
		if db != nil || err == nil || !strings.Contains(err.Error(), "WRITER_TARGET_MISMATCH") || strings.Contains(err.Error(), "private") {
			t.Fatal("expected a refusal without connection fragments")
		}
	}
}
