package targetgen

import (
	"reflect"
	"testing"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/ir"
	"tei/internal/query"
	"tei/internal/workspace"
)

// The key the screen shows must identify the entity. A composite key whose
// Attributes are only partly read is not an identifier: two different rows can
// share the part that was read. The function under test is the one the coverage
// resolver uses for both a complete and a filtered read, so these cases pin the
// all-or-nothing rule where it is decided, not only in a generated file.
func TestReaderKeyAttributesIsAllOrNothingForCompositeKeys(t *testing.T) {
	const (
		database = core.CanonicalID("sales_core")
		data     = core.CanonicalID("sales.order_line")
		first    = core.CanonicalID("sales.order_line.line_number")
		second   = core.CanonicalID("sales.order_line.item_code")
	)
	loaded := func(mappings ...persistence.Mapping) workspace.Result {
		return workspace.Result{World: ir.World{Persistence: mappings}}
	}
	columns := func(attributes ...core.CanonicalID) []query.ResultColumnMapping {
		out := make([]query.ResultColumnMapping, 0, len(attributes))
		for _, attribute := range attributes {
			out = append(out, query.ResultColumnMapping{Column: string(attribute), Attribute: attribute})
		}
		return out
	}
	composite := persistence.Mapping{
		Database: database, SemanticData: data, Table: "sales_core.order_lines",
		PrimaryKey: []core.CanonicalID{first, second},
	}
	single := persistence.Mapping{
		Database: database, SemanticData: data, Table: "sales_core.order_lines",
		PrimaryKey: []core.CanonicalID{first},
	}
	cases := []struct {
		name      string
		mappings  []persistence.Mapping
		collected []query.ResultColumnMapping
		want      []core.CanonicalID
	}{
		{
			name:      "single key read plainly",
			mappings:  []persistence.Mapping{single},
			collected: columns(first, core.CanonicalID("sales.order_line.quantity")),
			want:      []core.CanonicalID{first},
		},
		{
			name:      "single key not read",
			mappings:  []persistence.Mapping{single},
			collected: columns(core.CanonicalID("sales.order_line.quantity")),
			want:      nil,
		},
		{
			name:      "composite key read in full",
			mappings:  []persistence.Mapping{composite},
			collected: columns(first, second, core.CanonicalID("sales.order_line.quantity")),
			want:      []core.CanonicalID{first, second},
		},
		{
			name:      "composite key with only the first attribute read",
			mappings:  []persistence.Mapping{composite},
			collected: columns(first),
			want:      nil,
		},
		{
			name:      "composite key with only the second attribute read",
			mappings:  []persistence.Mapping{composite},
			collected: columns(second),
			want:      nil,
		},
		{
			name:      "composite key with neither attribute read",
			mappings:  []persistence.Mapping{composite},
			collected: columns(core.CanonicalID("sales.order_line.quantity")),
			want:      nil,
		},
		{
			name: "two mappings for the same data are ambiguous",
			mappings: []persistence.Mapping{composite,
				{Database: database, SemanticData: data, Table: "sales_core.order_lines_archive", PrimaryKey: []core.CanonicalID{first}}},
			collected: columns(first, second),
			want:      nil,
		},
		{
			name:      "no mapping",
			mappings:  nil,
			collected: columns(first, second),
			want:      nil,
		},
		{
			name:      "mapping without a physical table",
			mappings:  []persistence.Mapping{{Database: database, SemanticData: data, PrimaryKey: []core.CanonicalID{first}}},
			collected: columns(first),
			want:      nil,
		},
		{
			name:      "mapping without a declared key",
			mappings:  []persistence.Mapping{{Database: database, SemanticData: data, Table: "sales_core.order_lines"}},
			collected: columns(first),
			want:      nil,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := readerKeyAttributes(loaded(tc.mappings...), database, data, tc.collected)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("key attributes=%v, want %v", got, tc.want)
			}
			if tc.want != nil && len(got) > 0 {
				got[0] = "changed"
				again := readerKeyAttributes(loaded(tc.mappings...), database, data, tc.collected)
				if again[0] != tc.want[0] {
					t.Fatalf("the returned key shares storage with the mapping: %v", again)
				}
			}
		})
	}
}

// A key for another database or another Data is not this read's key.
func TestReaderKeyAttributesIsScopedToTheReadData(t *testing.T) {
	const (
		database = core.CanonicalID("sales_core")
		data     = core.CanonicalID("sales.order_line")
		key      = core.CanonicalID("sales.order_line.order_line_id")
	)
	loaded := workspace.Result{World: ir.World{Persistence: []persistence.Mapping{{
		Database: database, SemanticData: data, Table: "sales_core.order_lines",
		PrimaryKey: []core.CanonicalID{key},
	}}}}
	read := []query.ResultColumnMapping{{Column: string(key), Attribute: key}}
	if got := readerKeyAttributes(loaded, database, data, read); len(got) != 1 || got[0] != key {
		t.Fatalf("the read's own key is missing: %v", got)
	}
	if got := readerKeyAttributes(loaded, "other_core", data, read); got != nil {
		t.Fatalf("a key was reported for another database: %v", got)
	}
	if got := readerKeyAttributes(loaded, database, "sales.order", read); got != nil {
		t.Fatalf("a key was reported for another Data: %v", got)
	}
}
