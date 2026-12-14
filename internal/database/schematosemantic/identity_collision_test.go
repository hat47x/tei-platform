package schematosemantic_test

import (
	"strings"
	"testing"

	"tei/internal/database/physical"
	"tei/internal/database/schematosemantic"
)

// #8286 B1: two legal PostgreSQL names derive one candidate identity.
//
// Schema `a` with table `b_c` and schema `a_b` with table `c` are both legal, and
// the existing naming rule derives `a_b_c` for both. Deriving both would make one
// table's candidate answer for the other's columns, so the pair is refused
// individually: each table gets a reason naming both physical names, and every
// other observed table keeps the candidate it had before. The expectation is
// written from the two PostgreSQL names, not from the projection's output.

func collidingSnapshot() physical.SchemaSnapshot {
	return physical.SchemaSnapshot{
		Database: "sales_core",
		Tables: []physical.Table{
			{
				Schema: "a", Name: "b_c", Kind: physical.TableKindTable,
				Columns: []physical.Column{
					{Name: "id", PhysicalType: "int8", Ordinal: 1},
					{Name: "amount", PhysicalType: "int8", Ordinal: 2},
				},
			},
			{
				Schema: "a_b", Name: "c", Kind: physical.TableKindTable,
				Columns: []physical.Column{
					{Name: "id", PhysicalType: "int8", Ordinal: 1},
					{Name: "customer_name", PhysicalType: "varchar", Ordinal: 2},
				},
			},
			{
				Schema: "public", Name: "customers", Kind: physical.TableKindTable,
				Columns: []physical.Column{
					{Name: "customer_id", PhysicalType: "int8", Ordinal: 1},
					{Name: "customer_name", PhysicalType: "varchar", Ordinal: 3},
				},
				PrimaryKey: []string{"customer_id"},
			},
		},
	}
}

// TestOnlyTheCollidingTablesAreRefused is the core expectation: the projection
// still answers for the whole observation, one candidate for the non-colliding
// table, and no candidate for either colliding table.
func TestOnlyTheCollidingTablesAreRefused(t *testing.T) {
	result, err := schematosemantic.Project(collidingSnapshot(), schematosemantic.DefaultOptions())
	if err != nil {
		t.Fatalf("a colliding pair must not take the whole observation's candidates away: %v", err)
	}
	if len(result.Namespace.Data) != 1 {
		t.Fatalf("projected Data=%d, want 1 (only public.customers)", len(result.Namespace.Data))
	}
	if string(result.Namespace.Data[0].ID) != "public_customers" {
		t.Fatalf("the kept candidate is %q, want the non-colliding table's derived identity public_customers", result.Namespace.Data[0].ID)
	}

	// The two colliding tables are named in the diagnostics, so a reader can
	// point at both instead of finding one silently missing.
	refused := map[string]bool{}
	for _, diagnostic := range result.Diagnostics {
		if diagnostic.Code != schematosemantic.CandidateDataIDCollides {
			continue
		}
		refused[diagnostic.Table] = true
		if !strings.Contains(diagnostic.Message, "a.b_c") || !strings.Contains(diagnostic.Message, "a_b.c") {
			t.Fatalf("the refusal does not name both physical tables: %q", diagnostic.Message)
		}
	}
	if !refused["a.b_c"] || !refused["a_b.c"] {
		t.Fatalf("collision diagnostics cover %v, want both colliding tables", refused)
	}
}

// TestTheKeptCandidateDescribesItsOwnColumns checks the column correspondence
// independently of the projection: the candidate that survived must carry the
// non-colliding table's columns and nothing else.
func TestTheKeptCandidateDescribesItsOwnColumns(t *testing.T) {
	result, err := schematosemantic.Project(collidingSnapshot(), schematosemantic.DefaultOptions())
	if err != nil {
		t.Fatalf("project: %v", err)
	}
	attributes := map[string]bool{}
	for _, attribute := range result.Namespace.Data[0].Attributes {
		attributes[attribute.Symbol] = true
	}
	if !attributes["customer_id"] || !attributes["customer_name"] {
		t.Fatalf("the kept candidate's columns are %v, want customer_id and customer_name", attributes)
	}
	if attributes["amount"] {
		t.Fatal("the kept candidate carries a colliding table's column")
	}
}

// TestAForeignKeyToARefusedTableIsReportedNotEmitted keeps a dangling reference
// from becoming a declaration the product would refuse: the relation is left
// out of the candidate model and the reason names both tables.
func TestAForeignKeyToARefusedTableIsReportedNotEmitted(t *testing.T) {
	snapshot := collidingSnapshot()
	snapshot.Tables = append(snapshot.Tables, physical.Table{
		Schema: "public", Name: "orders", Kind: physical.TableKindTable,
		Columns: []physical.Column{
			{Name: "order_id", PhysicalType: "int8", Ordinal: 1},
			{Name: "note_id", PhysicalType: "int8", Ordinal: 2},
		},
		PrimaryKey: []string{"order_id"},
		ForeignKeys: []physical.ForeignKey{{
			Name:              "orders_note_fk",
			Columns:           []string{"note_id"},
			ReferencedSchema:  "a_b",
			ReferencedTable:   "c",
			ReferencedColumns: []string{"id"},
		}},
	})

	result, err := schematosemantic.Project(snapshot, schematosemantic.DefaultOptions())
	if err != nil {
		t.Fatalf("project: %v", err)
	}
	orders := map[string][]string{}
	for _, data := range result.Namespace.Data {
		if data.Symbol == "orders" {
			for _, relation := range data.Relations {
				orders[string(relation.ID)] = []string{string(relation.Target)}
			}
		}
		continue
	}
	if targets, found := orders["public_orders_orders_note_fk_0"]; found {
		t.Fatalf("a relation to the refused table was emitted with target %v; it would name a candidate that does not exist", targets)
	}
	reported := false
	for _, diagnostic := range result.Diagnostics {
		if diagnostic.Code != schematosemantic.RelationTargetNotProjected {
			continue
		}
		reported = true
		if !strings.Contains(diagnostic.Message, "a_b.c") {
			t.Fatalf("the diagnostic does not name the refused target: %q", diagnostic.Message)
		}
	}
	if !reported {
		t.Fatal("the foreign key to a refused table was silently dropped")
	}
}

// TestAnObservationWithoutACollisionIsProjectedAsBefore is the guard against
// over-refusing: a snapshot with no collision still produces one Data per table
// and no identity-collision diagnostic.
func TestAnObservationWithoutACollisionIsProjectedAsBefore(t *testing.T) {
	snapshot := physical.SchemaSnapshot{
		Database: "sales_core",
		Tables: []physical.Table{
			{Schema: "public", Name: "customers", Kind: physical.TableKindTable,
				Columns: []physical.Column{
					{Name: "customer_id", PhysicalType: "int8", Ordinal: 1},
					{Name: "customer_name", PhysicalType: "varchar", Ordinal: 2},
				},
				PrimaryKey: []string{"customer_id"}},
			{Schema: "public", Name: "orders", Kind: physical.TableKindTable,
				Columns:    []physical.Column{{Name: "order_id", PhysicalType: "int8", Ordinal: 1}},
				PrimaryKey: []string{"order_id"}},
		},
	}
	result, err := schematosemantic.Project(snapshot, schematosemantic.DefaultOptions())
	if err != nil {
		t.Fatalf("project: %v", err)
	}
	if len(result.Namespace.Data) != 2 {
		t.Fatalf("projected Data=%d, want 2", len(result.Namespace.Data))
	}
	for _, diagnostic := range result.Diagnostics {
		if diagnostic.Code == schematosemantic.CandidateDataIDCollides || diagnostic.Code == schematosemantic.CandidateAttributeIDCollides {
			t.Fatalf("a collision was reported for a snapshot that has none: %+v", diagnostic)
		}
	}
}
