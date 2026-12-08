package operations

import (
	"strings"
	"testing"

	"tei/internal/semantic"
)

// The generic save path takes detail rows keyed by attribute local names. The
// operation contract is where those names come from: a consumer that asked the
// contract for the shape and then invented its own names would be guessing.
func TestCollectionSaveInputReadsTheNamesFromTheContract(t *testing.T) {
	world := collectionTestWorld(true)
	world.Semantics[0].Capabilities[0].DetailGuard = semantic.DetailGuardDigest
	contract, err := BuildOperationContract(world, "order_entry", "order_entry.save_collection.sales.order")
	if err != nil {
		t.Fatalf("build the collection contract: %v", err)
	}
	if contract.DetailSet == nil {
		t.Fatal("the collection contract has no detail set")
	}

	// Header names: the contract's inputs decide which canonical attributes are
	// meaningful, and the local name is what the save path receives.
	headerName := string(contract.Inputs[0].Attribute)
	in, err := CollectionSaveInputFor(world, contract, map[string]string{
		headerName: "ORD-1",
	}, []map[string]string{
		{CollectionRowKindKey: "create", "line_number": "1"},
	}, "sha256:current")
	if err != nil {
		t.Fatalf("derive the save input: %v", err)
	}
	if in.Inputs["order_id"] != "ORD-1" {
		t.Fatalf("header inputs=%+v; the canonical name did not become the local name", in.Inputs)
	}
	if len(in.Rows) != 1 || in.Rows[0]["line_number"] != "1" || in.Rows[0][CollectionRowKindKey] != "create" {
		t.Fatalf("rows=%+v", in.Rows)
	}
	if in.DetailDigest != "sha256:current" {
		t.Fatalf("digest=%q", in.DetailDigest)
	}

	// A canonical name in a row is converted too: the contract names attributes
	// canonically, and a caller may well hand them back in that form.
	detailTarget := contract.DetailSet.Target
	canonicalRow, err := CollectionSaveInputFor(world, contract, map[string]string{
		headerName: "ORD-1",
	}, []map[string]string{
		{CollectionRowKindKey: "update", string(detailTarget) + ".line_number": "2"},
	}, "sha256:current")
	if err != nil {
		t.Fatalf("derive the save input from canonical row names: %v", err)
	}
	if canonicalRow.Rows[0]["line_number"] != "2" {
		t.Fatalf("rows=%+v; a canonical detail name was not converted to its local name", canonicalRow.Rows)
	}
}

// The digest is the contract's requirement, not the caller's option, and a name
// the operation does not list is refused rather than dropped.
func TestCollectionSaveInputRefusals(t *testing.T) {
	world := collectionTestWorld(true)
	world.Semantics[0].Capabilities[0].DetailGuard = semantic.DetailGuardDigest
	contract, err := BuildOperationContract(world, "order_entry", "order_entry.save_collection.sales.order")
	if err != nil {
		t.Fatalf("build the collection contract: %v", err)
	}
	headerName := string(contract.Inputs[0].Attribute)

	cases := []struct {
		name   string
		header map[string]string
		rows   []map[string]string
		digest string
		want   string
	}{
		{
			name:   "a declared guard without a stated digest",
			header: map[string]string{headerName: "ORD-1"},
			rows:   []map[string]string{{CollectionRowKindKey: "create", "line_number": "1"}},
			want:   "stated none",
		},
		{
			name:   "a header name the contract does not list",
			header: map[string]string{"sales.order.unlisted": "x", headerName: "ORD-1"},
			rows:   []map[string]string{{CollectionRowKindKey: "create", "line_number": "1"}},
			digest: "sha256:current",
			want:   "not an input",
		},
		{
			name:   "a detail name outside the detail Data",
			header: map[string]string{headerName: "ORD-1"},
			rows:   []map[string]string{{CollectionRowKindKey: "create", "not_an_attribute": "x"}},
			digest: "sha256:current",
			want:   "not an attribute",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := CollectionSaveInputFor(world, contract, tc.header, tc.rows, tc.digest)
			if err == nil {
				t.Fatalf("the refusable input was accepted")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error=%q; want it to mention %q", err.Error(), tc.want)
			}
		})
	}

	// A digest the contract never asked for is refused: an expectation the
	// operation did not declare would make the guard mean two different things.
	unguardedWorld := collectionTestWorld(true)
	unguarded, err := BuildOperationContract(unguardedWorld, "order_entry", "order_entry.save_collection.sales.order")
	if err != nil {
		t.Fatalf("build the unguarded contract: %v", err)
	}
	if unguarded.DetailSet.Guard == "digest" {
		t.Fatalf("the unguarded world derived a digest guard: %+v", unguarded.DetailSet)
	}
	unguardedHeader := string(unguarded.Inputs[0].Attribute)
	if _, err := CollectionSaveInputFor(unguardedWorld, unguarded, map[string]string{
		unguardedHeader: "ORD-1",
	}, nil, "sha256:stated"); err == nil {
		t.Fatal("a digest was accepted for an operation that declares no guard")
	}
}
