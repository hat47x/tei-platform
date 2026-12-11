package adoption_test

import (
	"strings"
	"testing"

	"tei/internal/adoption"
	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/database/physical"
	"tei/internal/ir"
	"tei/internal/semantic"
)

// The fixture is a legacy order schema with four foreign keys, one per state.
// Expectations are written from that description, not from the report.
//
//	order_lines.order_id   -> orders.id          neither side adopted
//	orders.customer_id     -> customers.id       stored but not declared
//	shipments.order_id     -> orders.id          declared and stored and complete
//	payments.order_id      -> orders.id          declared but not stored
func relationSchema() physical.SchemaSnapshot {
	table := func(name string, columns []physical.Column, fks []physical.ForeignKey) physical.Table {
		return physical.Table{
			Schema: "public", Name: name, Kind: physical.TableKindTable,
			Columns: columns, ForeignKeys: fks,
		}
	}
	return physical.SchemaSnapshot{
		Database: "sales_core",
		Tables: []physical.Table{
			table("customers", []physical.Column{
				column("id", "int8", 1, false),
			}, nil),
			table("orders", []physical.Column{
				column("id", "int8", 1, false),
				column("customer_id", "int8", 2, false),
			}, []physical.ForeignKey{{
				Name: "orders_customer_fk", Columns: []string{"customer_id"},
				ReferencedSchema: "public", ReferencedTable: "customers",
				ReferencedColumns: []string{"id"},
			}}),
			table("order_lines", []physical.Column{
				column("order_id", "int8", 1, false),
				column("line_no", "int4", 2, false),
			}, []physical.ForeignKey{{
				Name: "order_lines_order_fk", Columns: []string{"order_id"},
				ReferencedSchema: "public", ReferencedTable: "orders",
				ReferencedColumns: []string{"id"},
			}}),
			table("shipments", []physical.Column{
				column("order_id", "int8", 1, false),
			}, []physical.ForeignKey{{
				Name: "shipments_order_fk", Columns: []string{"order_id"},
				ReferencedSchema: "public", ReferencedTable: "orders",
				ReferencedColumns: []string{"id"},
			}}),
			table("payments", []physical.Column{
				column("order_id", "int8", 1, false),
			}, []physical.ForeignKey{{
				Name: "payments_order_fk", Columns: []string{"order_id"},
				ReferencedSchema: "public", ReferencedTable: "orders",
				ReferencedColumns: []string{"id"},
			}}),
		},
	}
}

// relationStorage builds a RelationStorage entry naming the given columns.
func relationStorage(relation core.CanonicalID, columns ...string) persistence.RelationStorageMapping {
	storage := persistence.RelationStorageMapping{Relation: relation}
	for _, name := range columns {
		storage.Components = append(storage.Components, persistence.RelationStorageComponentMapping{
			SourceAttribute: core.CanonicalID("attr." + name),
			Column:          name,
			Storage:         persistence.StorageInt64,
			Nullability:     persistence.Required,
		})
	}
	return storage
}

// attributeColumn maps one attribute to one physical column.
func attributeColumn(attribute, columnName string) persistence.ColumnMapping {
	return persistence.ColumnMapping{
		Attribute:   core.CanonicalID(attribute),
		Column:      columnName,
		Storage:     persistence.StorageInt64,
		Nullability: persistence.Required,
	}
}

// relationWorld is a World where shipments' relation is fully adopted, payments'
// relation is declared but not stored, and orders' relation is stored but not
// declared.
func relationWorld() ir.World {
	return ir.World{
		Semantics: []semantic.Namespace{{
			ID: "sales",
			Data: []semantic.Data{
				{
					ID: "public_orders", Symbol: "Orders",
					Attributes: []semantic.Attribute{
						{ID: "orders.id", Symbol: "id", TypeRef: "std.integer"},
						{ID: "orders.customer_id", Symbol: "customer_id", TypeRef: "std.integer"},
					},
				},
				{
					ID: "public_customers", Symbol: "Customers",
					Attributes: []semantic.Attribute{
						{ID: "customers.id", Symbol: "id", TypeRef: "std.integer"},
					},
				},
				{
					ID: "public_shipments", Symbol: "Shipments",
					Attributes: []semantic.Attribute{
						{ID: "shipments.order_id", Symbol: "order_id", TypeRef: "std.integer"},
					},
					// Declared and stored: shipments.order_id -> orders.
					Relations: []semantic.Relation{{
						ID: "sales.shipments_order", Symbol: "order",
						Target: "public_orders", Cardinality: semantic.CardinalityOne,
						Keys: []semantic.RelationKey{{
							SourceAttribute: "shipments.order_id",
							TargetAttribute: "orders.id",
						}},
					}},
				},
				{
					ID: "public_payments", Symbol: "Payments",
					Attributes: []semantic.Attribute{
						{ID: "payments.order_id", Symbol: "order_id", TypeRef: "std.integer"},
					},
					// Declared but the mapping below stores no relation column.
					Relations: []semantic.Relation{{
						ID: "sales.payments_order", Symbol: "order",
						Target: "public_orders", Cardinality: semantic.CardinalityOne,
						Keys: []semantic.RelationKey{{
							SourceAttribute: "payments.order_id",
							TargetAttribute: "orders.id",
						}},
					}},
				},
			},
		}},
		Persistence: []persistence.Mapping{
			{
				ID: "sales_core.orders", Database: "sales_core", SemanticData: "public_orders",
				Table: "public.orders",
				Columns: []persistence.ColumnMapping{
					attributeColumn("orders.id", "id"),
					attributeColumn("orders.customer_id", "customer_id"),
				},
				// Stored but no accepted Data declares orders.customer_id -> customers.
				RelationStorage: []persistence.RelationStorageMapping{
					relationStorage("sales.orders_customer_undeclared", "customer_id"),
				},
			},
			{
				ID: "sales_core.customers", Database: "sales_core", SemanticData: "public_customers",
				Table:   "public.customers",
				Columns: []persistence.ColumnMapping{attributeColumn("customers.id", "id")},
			},
			{
				ID: "sales_core.shipments", Database: "sales_core", SemanticData: "public_shipments",
				Table:   "public.shipments",
				Columns: []persistence.ColumnMapping{attributeColumn("shipments.order_id", "order_id")},
				RelationStorage: []persistence.RelationStorageMapping{
					relationStorage("sales.shipments_order", "order_id"),
				},
			},
			{
				// payments has a mapping and a column, but no RelationStorage for
				// its declared relation.
				ID: "sales_core.payments", Database: "sales_core", SemanticData: "public_payments",
				Table:   "public.payments",
				Columns: []persistence.ColumnMapping{attributeColumn("payments.order_id", "order_id")},
			},
			// order_lines has no mapping at all.
		},
	}
}

func relationsByName(plan adoption.RelationPlan) map[string]adoption.RelationAdoption {
	rows := map[string]adoption.RelationAdoption{}
	for _, row := range plan.Relations {
		rows[row.Name] = row
	}
	return rows
}

// TestRelationPlanSeparatesEveryRelationState pins one row per state.
func TestRelationPlanSeparatesEveryRelationState(t *testing.T) {
	plan := adoption.BuildRelations(relationWorld(), relationSchema())
	if plan.SchemaVersion != "tei.adoption.relations/v0" {
		t.Fatalf("schemaVersion=%q", plan.SchemaVersion)
	}
	if plan.Effect != "read-only" {
		t.Fatalf("effect=%q", plan.Effect)
	}
	rows := relationsByName(plan)

	// Modelled: declared, stored, and every observed key column is stored.
	shipments := rows["shipments_order_fk"]
	if shipments.State != adoption.RelationModelled {
		t.Fatalf("shipments_order_fk state=%q, want modelled (reasons=%v)", shipments.State, shipments.Reasons)
	}
	if shipments.NextStep != adoption.RelationStepNone {
		t.Fatalf("shipments_order_fk nextStep=%q, want none", shipments.NextStep)
	}
	if shipments.Relation != "sales.shipments_order" {
		t.Fatalf("shipments_order_fk relation=%q", shipments.Relation)
	}
	if shipments.TargetData != "public_orders" {
		t.Fatalf("shipments_order_fk targetData=%q", shipments.TargetData)
	}

	// AcceptedNotStored: declared but the mapping stores nothing for it.
	payments := rows["payments_order_fk"]
	if payments.State != adoption.RelationAcceptedNotStored {
		t.Fatalf("payments_order_fk state=%q, want accepted-not-stored (reasons=%v)", payments.State, payments.Reasons)
	}
	if payments.NextStep != adoption.RelationStepStoreRelation {
		t.Fatalf("payments_order_fk nextStep=%q, want store-relation", payments.NextStep)
	}
	if payments.DeclaringData != "public_payments" {
		t.Fatalf("payments_order_fk declaringData=%q", payments.DeclaringData)
	}

	// StoredNotAccepted: the mapping stores a relation column but no accepted
	// Data declares the relation.
	orders := rows["orders_customer_fk"]
	if orders.State != adoption.RelationStoredNotAccepted {
		t.Fatalf("orders_customer_fk state=%q, want stored-not-accepted (reasons=%v)", orders.State, orders.Reasons)
	}
	if orders.NextStep != adoption.RelationStepDeclareRelation {
		t.Fatalf("orders_customer_fk nextStep=%q, want declare-relation", orders.NextStep)
	}
	if orders.Relation != "" {
		t.Fatalf("orders_customer_fk relation=%q, want none declared", orders.Relation)
	}

	// CandidateOnly: neither side adopted.
	lines := rows["order_lines_order_fk"]
	if lines.State != adoption.RelationCandidateOnly {
		t.Fatalf("order_lines_order_fk state=%q, want candidate-only (reasons=%v)", lines.State, lines.Reasons)
	}
	if lines.NextStep != adoption.RelationStepDeclareAndStore {
		t.Fatalf("order_lines_order_fk nextStep=%q, want declare-and-store", lines.NextStep)
	}
}

// TestRelationTotalsSumToRelations keeps the counts honest.
func TestRelationTotalsSumToRelations(t *testing.T) {
	plan := adoption.BuildRelations(relationWorld(), relationSchema())
	totals := plan.Totals
	sum := totals.Modelled + totals.AcceptedNotStored + totals.StoredNotAccepted +
		totals.CandidateOnly + totals.Unexplained
	if totals.Relations != len(plan.Relations) {
		t.Fatalf("totals.relations=%d but %d rows", totals.Relations, len(plan.Relations))
	}
	if sum != totals.Relations {
		t.Fatalf("state counts sum to %d, want %d (%+v)", sum, totals.Relations, totals)
	}
	// Hand-counted: one of each state.
	if totals.Modelled != 1 || totals.AcceptedNotStored != 1 ||
		totals.StoredNotAccepted != 1 || totals.CandidateOnly != 1 {
		t.Fatalf("totals=%+v, want 1 of each of the four states", totals)
	}
}

// TestRelationWithDifferentJoinColumnsIsNotAMatch is the overclaim guard: a
// declared Relation to the right Data that joins on different columns is a
// different relationship. Matching only the target would let any relation to
// orders satisfy any foreign key into orders.
func TestRelationWithDifferentJoinColumnsIsNotAMatch(t *testing.T) {
	world := relationWorld()
	// Point the shipments relation at a column the observed foreign key does
	// not use.
	for i := range world.Semantics[0].Data {
		if world.Semantics[0].Data[i].ID != "public_shipments" {
			continue
		}
		world.Semantics[0].Data[i].Relations[0].Keys[0].SourceAttribute = "shipments.other_column"
	}
	plan := adoption.BuildRelations(world, relationSchema())
	rows := relationsByName(plan)
	shipments := rows["shipments_order_fk"]
	if shipments.State == adoption.RelationModelled {
		t.Fatalf("shipments_order_fk reported modelled for a relation joining on different columns")
	}
}

// TestForeignKeyToAnUnobservedTableIsUnexplained separates "no relation adopted"
// from "the target is not in the read". A dangling foreign key cannot be judged.
func TestForeignKeyToAnUnobservedTableIsUnexplained(t *testing.T) {
	schema := physical.SchemaSnapshot{
		Database: "sales_core",
		Tables: []physical.Table{{
			Schema: "public", Name: "orders", Kind: physical.TableKindTable,
			Columns: []physical.Column{column("id", "int8", 1, false)},
			ForeignKeys: []physical.ForeignKey{{
				Name: "orders_ghost_fk", Columns: []string{"id"},
				ReferencedSchema: "public", ReferencedTable: "ghost",
				ReferencedColumns: []string{"id"},
			}},
		}},
	}
	plan := adoption.BuildRelations(ir.World{}, schema)
	if len(plan.Relations) != 1 {
		t.Fatalf("relations=%d, want 1", len(plan.Relations))
	}
	row := plan.Relations[0]
	if row.State != adoption.RelationUnexplained {
		t.Fatalf("state=%q, want unexplained (reasons=%v)", row.State, row.Reasons)
	}
	if row.NextStep != adoption.RelationStepNone {
		t.Fatalf("nextStep=%q, want none", row.NextStep)
	}
}

// TestRelationKeyWidthMismatchIsUnexplained pins that a malformed constraint is
// reported, not silently paired positionally.
func TestRelationKeyWidthMismatchIsUnexplained(t *testing.T) {
	schema := physical.SchemaSnapshot{
		Database: "sales_core",
		Tables: []physical.Table{
			{
				Schema: "public", Name: "orders", Kind: physical.TableKindTable,
				Columns: []physical.Column{column("id", "int8", 1, false)},
			},
			{
				Schema: "public", Name: "lines", Kind: physical.TableKindTable,
				Columns: []physical.Column{
					column("order_id", "int8", 1, false),
					column("line_no", "int4", 2, false),
				},
				ForeignKeys: []physical.ForeignKey{{
					Name: "lines_bad_fk",
					// two local columns but one referenced column
					Columns:           []string{"order_id", "line_no"},
					ReferencedSchema:  "public",
					ReferencedTable:   "orders",
					ReferencedColumns: []string{"id"},
				}},
			},
		},
	}
	plan := adoption.BuildRelations(ir.World{}, schema)
	row := plan.Relations[0]
	if row.State != adoption.RelationUnexplained {
		t.Fatalf("state=%q, want unexplained (reasons=%v)", row.State, row.Reasons)
	}
}

// TestRelationReportOnASchemaWithNoForeignKeys is the zero case.
func TestRelationReportOnASchemaWithNoForeignKeys(t *testing.T) {
	plan := adoption.BuildRelations(ir.World{}, physical.SchemaSnapshot{Database: "empty_db"})
	if plan.Relations == nil {
		t.Fatal("relations is nil; an empty report must still be a list")
	}
	if len(plan.Relations) != 0 {
		t.Fatalf("relations=%d", len(plan.Relations))
	}
	if plan.Totals != (adoption.RelationTotals{}) {
		t.Fatalf("totals=%+v, want zero", plan.Totals)
	}
	if len(plan.AuthorityLimits) == 0 {
		t.Fatal("authorityLimits is empty")
	}
}

// TestPartialRelationStorageIsNotModelled pins that a mapping storing only some
// of a composite key is not reported as storing the relation.
func TestPartialRelationStorageIsNotModelled(t *testing.T) {
	schema := physical.SchemaSnapshot{
		Database: "sales_core",
		Tables: []physical.Table{
			{
				Schema: "public", Name: "orders", Kind: physical.TableKindTable,
				Columns: []physical.Column{column("id", "int8", 1, false)},
			},
			{
				Schema: "public", Name: "lines", Kind: physical.TableKindTable,
				Columns: []physical.Column{
					column("order_id", "int8", 1, false),
					column("line_no", "int4", 2, false),
				},
				ForeignKeys: []physical.ForeignKey{{
					Name:              "lines_compound_fk",
					Columns:           []string{"order_id", "line_no"},
					ReferencedSchema:  "public",
					ReferencedTable:   "orders",
					ReferencedColumns: []string{"id", "id"},
				}},
			},
		},
	}
	world := ir.World{
		Semantics: []semantic.Namespace{{
			ID: "sales",
			Data: []semantic.Data{
				{ID: "public_orders", Symbol: "Orders"},
				{
					ID: "public_lines", Symbol: "Lines",
					Relations: []semantic.Relation{{
						ID: "sales.lines_order", Target: "public_orders",
						Keys: []semantic.RelationKey{
							{SourceAttribute: "lines.order_id", TargetAttribute: "orders.id"},
							{SourceAttribute: "lines.line_no", TargetAttribute: "orders.id"},
						},
					}},
				},
			},
		}},
		Persistence: []persistence.Mapping{{
			ID: "sales_core.lines", Database: "sales_core", SemanticData: "public_lines",
			Table: "public.lines",
			Columns: []persistence.ColumnMapping{
				attributeColumn("lines.order_id", "order_id"),
				attributeColumn("lines.line_no", "line_no"),
			},
			// Stores only one of the two key columns.
			RelationStorage: []persistence.RelationStorageMapping{
				relationStorage("sales.lines_order", "order_id"),
			},
		}},
	}
	plan := adoption.BuildRelations(world, schema)
	row := plan.Relations[0]
	if row.State == adoption.RelationModelled {
		t.Fatalf("state=modelled for a compound key stored only in part")
	}
	if row.State != adoption.RelationAcceptedNotStored {
		t.Fatalf("state=%q, want accepted-not-stored (reasons=%v)", row.State, row.Reasons)
	}
}

// The declared delete policy and the enforced action are reported per relation:
// a match is visible, a mismatch is visible without changing the coverage state,
// and the undeclared update action is carried alongside.
func TestRelationAdoptionReportsTheDeleteActionCorrespondence(t *testing.T) {
	world := relationWorld()
	observed := relationSchema()
	rows := relationsByName(adoption.BuildRelations(world, observed))

	// shipments is declared (OnDelete unset: the database enforces NO ACTION) and
	// stores the relation. Its observed key carries the same enforcement, so the
	// correspondence matches and no update action is undeclared.
	shipments := rows["shipments_order_fk"]
	if shipments.State != adoption.RelationModelled {
		t.Fatalf("shipments state=%q, want modelled", shipments.State)
	}
	if shipments.DeleteActionMatched == nil || !*shipments.DeleteActionMatched {
		t.Fatalf("shipments deleteActionMatched=%v, want true (both sides are NO ACTION)",
			shipments.DeleteActionMatched)
	}
	if shipments.UndeclaredOnUpdate != "" {
		t.Fatalf("shipments undeclaredOnUpdate=%q, want empty", shipments.UndeclaredOnUpdate)
	}
}

// A declaration of cascade against a database enforcing NO ACTION keeps the
// coverage state (the columns are stored) but the mismatch is named, and the
// undeclared update action is carried alongside.
func TestRelationAdoptionReportsADeclaredCascadeAgainstNoAction(t *testing.T) {
	world := relationWorld()
	// Declare the policy on the shipments relation.
	world.Semantics[0].Data[2].Relations[0].OnDelete = "cascade"
	observed := relationSchema()

	plan := adoption.BuildRelations(world, observed)
	rows := relationsByName(plan)
	shipments := rows["shipments_order_fk"]
	if shipments.State != adoption.RelationModelled {
		t.Fatalf("shipments state=%q, want modelled (coverage is unaffected by the policy)",
			shipments.State)
	}
	if shipments.DeclaredOnDelete != "cascade" {
		t.Fatalf("declaredOnDelete=%q", shipments.DeclaredOnDelete)
	}
	if physical.EffectiveForeignKeyAction(shipments.ObservedOnDelete) != physical.OnDeleteNoAction {
		t.Fatalf("observedOnDelete=%q, want no-action", shipments.ObservedOnDelete)
	}
	if shipments.DeleteActionMatched == nil || *shipments.DeleteActionMatched {
		t.Fatalf("deleteActionMatched=%v, want false", shipments.DeleteActionMatched)
	}
	named := false
	for _, reason := range shipments.Reasons {
		if strings.Contains(reason, "declared-on-delete-differs-from-the-enforced-action") {
			named = true
		}
	}
	if !named {
		t.Fatalf("reasons=%v, want the mismatch named", shipments.Reasons)
	}
}

// An observed update action other than NO ACTION has no declaration to compare
// with, so it is carried as undeclared alongside the row.
func TestRelationAdoptionCarriesAnUndeclaredUpdateAction(t *testing.T) {
	world := relationWorld()
	observed := relationSchema()
	for i := range observed.Tables {
		if observed.Tables[i].Name != "shipments" {
			continue
		}
		for j := range observed.Tables[i].ForeignKeys {
			observed.Tables[i].ForeignKeys[j].OnUpdate = physical.OnDeleteCascade
		}
	}
	plan := adoption.BuildRelations(world, observed)
	shipments := relationsByName(plan)["shipments_order_fk"]
	if shipments.UndeclaredOnUpdate != physical.OnDeleteCascade {
		t.Fatalf("undeclaredOnUpdate=%q, want cascade", shipments.UndeclaredOnUpdate)
	}
	named := false
	for _, reason := range shipments.Reasons {
		if strings.Contains(reason, "the-update-action-is-undeclared") {
			named = true
		}
	}
	if !named {
		t.Fatalf("reasons=%v, want the undeclared action named", shipments.Reasons)
	}
	// The coverage state is unchanged: the undeclared action is not a coverage gap.
	if shipments.State != adoption.RelationModelled {
		t.Fatalf("state=%q, want modelled", shipments.State)
	}
}
