package main

import (
	"reflect"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/ir"
)

// A physically date-typed query input is still a calendar day. The environment
// entry must accept the spelling section 7 fixes and refuse a day that does not
// exist, instead of failing later in the provider or rejecting the storage type
// as unsupported. The value handed to the query stays the written text, because
// the SQL provider binds it to the date column.
func TestEnvironmentHeaderInputReadsADateColumn(t *testing.T) {
	world := environmentInputWorld(persistence.StorageDate)
	got, err := environmentHeaderInputValue(world, "sales_core", "sales.order_line", "sales.order_line.shipped_on", "2026-04-01")
	if err != nil {
		t.Fatalf("a calendar day was refused: %v", err)
	}
	if got != "2026-04-01" {
		t.Fatalf("got %#v, want the written calendar day", got)
	}
}

// A date column does not make every string a day. The refusal names the input
// and the kind of value it needs, so the author can repair the command line.
func TestEnvironmentHeaderInputRefusesAnImpossibleDate(t *testing.T) {
	world := environmentInputWorld(persistence.StorageDate)
	_, err := environmentHeaderInputValue(world, "sales_core", "sales.order_line", "sales.order_line.shipped_on", "2026-02-30")
	if err == nil {
		t.Fatal("an impossible calendar day was accepted")
	}
	for _, want := range []string{"sales.order_line.shipped_on", "calendar date"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("the refusal does not name %q: %v", want, err)
		}
	}
}

// The other physical kinds keep their existing conversion rules: int64 is a
// number, text-like storage stays text, and an external source with no mapping
// keeps the input as written.
func TestEnvironmentHeaderInputKeepsTheOtherStorageRules(t *testing.T) {
	for _, tc := range []struct {
		name    string
		storage persistence.StorageType
		raw     string
		want    any
	}{
		{name: "int64", storage: persistence.StorageInt64, raw: "42", want: int64(42)},
		{name: "varchar", storage: persistence.StorageVarchar, raw: "A-100", want: "A-100"},
		{name: "text", storage: persistence.StorageText, raw: "A-100", want: "A-100"},
		{name: "datetime", storage: persistence.StorageDateTimeTZ, raw: "2026-04-01T00:00:00Z", want: "2026-04-01T00:00:00Z"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			world := environmentInputWorld(tc.storage)
			got, err := environmentHeaderInputValue(world, "sales_core", "sales.order_line", "sales.order_line.shipped_on", tc.raw)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %#v, want %#v", got, tc.want)
			}
		})
	}
}

func TestEnvironmentHeaderInputWithoutAMappingStaysAsWritten(t *testing.T) {
	got, err := environmentHeaderInputValue(ir.World{}, "external", "external.row", "external.row.day", "2026-04-01")
	if err != nil {
		t.Fatal(err)
	}
	if got != "2026-04-01" {
		t.Fatalf("got %#v, want the input as written", got)
	}
}

// environmentInputWorld is the one mapping the parser reads. The test chooses
// the physical storage; the semantic attribute is a calendar day in every case.
func environmentInputWorld(storage persistence.StorageType) ir.World {
	return ir.World{Persistence: []persistence.Mapping{{
		ID:           "sales_core.order_line",
		Database:     "sales_core",
		SemanticData: "sales.order_line",
		Table:        "order_lines",
		Columns: []persistence.ColumnMapping{{
			Attribute: core.CanonicalID("sales.order_line.shipped_on"),
			Column:    "shipped_on",
			Storage:   storage,
		}},
	}}}
}
