package adoption_test

import (
	"testing"

	"tei/internal/adoption"
	"tei/internal/core"
	"tei/internal/database"
	"tei/internal/database/persistence"
	"tei/internal/database/physical"
	"tei/internal/ir"
	"tei/internal/semantic"
)

// The fixtures below describe a small legacy sales schema and a World that has
// adopted part of it. Every expectation in this file is written from that
// description, not from the plan the code produces: customers is fully adopted,
// order_lines has drifted, orders is unadopted with a primary key, audit_log is
// unadopted with no key, customer_archive is claimed by two mappings, and one
// mapping points at a table the catalog never saw.

func column(name, physicalType string, ordinal int, nullable bool) physical.Column {
	return physical.Column{Name: name, PhysicalType: physicalType, Ordinal: ordinal, Nullable: nullable}
}

func mapping(id string, data core.CanonicalID, table string, columns ...[2]string) persistence.Mapping {
	out := persistence.Mapping{ID: core.CanonicalID(id), Database: "sales_core", SemanticData: data, Table: table}
	for _, pair := range columns {
		out.Columns = append(out.Columns, persistence.ColumnMapping{
			Attribute:   core.CanonicalID(pair[0]),
			Column:      pair[1],
			Storage:     persistence.StorageInt64,
			Nullability: persistence.Required,
		})
	}
	return out
}

// legacySchema is the observed physical catalog: four tables and one view.
func legacySchema() physical.SchemaSnapshot {
	return physical.SchemaSnapshot{
		Database: "sales_core",
		Tables: []physical.Table{
			{
				Schema: "public", Name: "customers", Kind: physical.TableKindTable,
				Columns: []physical.Column{
					column("id", "int8", 1, false),
					column("name", "varchar", 2, false),
				},
				PrimaryKey: []string{"id"},
			},
			{
				Schema: "public", Name: "order_lines", Kind: physical.TableKindTable,
				Columns: []physical.Column{
					column("order_id", "int8", 1, false),
					column("line_no", "int4", 2, false),
					// added later by the existing system, after TEI mapped it
					column("discount_pct", "numeric", 3, true),
				},
				PrimaryKey: []string{"order_id", "line_no"},
			},
			{
				Schema: "public", Name: "orders", Kind: physical.TableKindTable,
				Columns: []physical.Column{
					column("id", "int8", 1, false),
					column("customer_id", "int8", 2, false),
				},
				PrimaryKey: []string{"id"},
			},
			{
				Schema: "public", Name: "audit_log", Kind: physical.TableKindTable,
				Columns: []physical.Column{
					column("at", "timestamptz", 1, false),
					column("payload", "jsonb", 2, false),
				},
			},
			{
				Schema: "public", Name: "customer_archive", Kind: physical.TableKindView,
				Columns: []physical.Column{
					column("id", "int8", 1, false),
					column("name", "varchar", 2, true),
				},
			},
			{
				// A table whose Mapping declares a column the catalog does not
				// have: the declaration says tracking_no exists, and it does not.
				Schema: "public", Name: "shipments", Kind: physical.TableKindTable,
				Columns: []physical.Column{
					column("id", "int8", 1, false),
					column("carrier", "varchar", 2, false),
				},
				PrimaryKey: []string{"id"},
			},
			{
				// A table whose Mapping points at Data the World never declared.
				// The declaration is wrong, not the coverage: nothing accepted
				// claims this table.
				Schema: "public", Name: "old_orders", Kind: physical.TableKindTable,
				Columns: []physical.Column{
					column("id", "int8", 1, false),
				},
			},
		},
	}
}

// adoptedWorld has accepted Data for customers and order_lines. Only customers
// got a business key from the Owner; order_lines still has none.
func adoptedWorld() ir.World {
	return ir.World{
		Databases: []database.Database{{
			ID: "sales_core", Kind: "relational", Ownership: database.OwnershipManagedHere,
		}},
		Semantics: []semantic.Namespace{{
			ID: "sales",
			Data: []semantic.Data{
				{
					ID: "public_customers", Symbol: "Customers",
					Attributes: []semantic.Attribute{
						{ID: "public_customers_id", Symbol: "id", TypeRef: "std.integer", Required: true},
						{ID: "public_customers_name", Symbol: "name", TypeRef: "std.text", Required: true},
					},
					CandidateKeys: []semantic.CandidateKey{{
						ID: "public_customers_customer_key", Symbol: "customer_key",
						Attributes: []core.CanonicalID{"public_customers_id"},
					}},
				},
				{
					// order_lines is accepted as Data, but the Owner never named
					// its business key, so the plan must still ask for one.
					ID: "public_order_lines", Symbol: "OrderLines",
					Attributes: []semantic.Attribute{
						{ID: "public_order_lines_order_id", Symbol: "order_id", TypeRef: "std.integer", Required: true},
						{ID: "public_order_lines_line_no", Symbol: "line_no", TypeRef: "std.integer", Required: true},
					},
				},
				{
					ID: "public_shipments", Symbol: "Shipments",
					Attributes: []semantic.Attribute{
						{ID: "public_shipments_id", Symbol: "id", TypeRef: "std.integer", Required: true},
						{ID: "public_shipments_tracking", Symbol: "tracking_no", TypeRef: "std.text", Required: false},
					},
					CandidateKeys: []semantic.CandidateKey{{
						ID: "public_shipments_key", Symbol: "shipment_key",
						Attributes: []core.CanonicalID{"public_shipments_id"},
					}},
				},
			},
		}},
		Persistence: []persistence.Mapping{
			mapping("sales_core.customers", "public_customers", "public.customers",
				[2]string{"public_customers_id", "id"},
				[2]string{"public_customers_name", "name"},
			),
			// Declares only the two original columns. discount_pct was added
			// later; under C2 (#6964) an observed column the Mapping does not
			// declare is a fact, not drift, so this row stays modelled with
			// discount_pct named in unmappedInMapping.
			mapping("sales_core.order_lines", "public_order_lines", "public.order_lines",
				[2]string{"public_order_lines_order_id", "order_id"},
				[2]string{"public_order_lines_line_no", "line_no"},
			),
			// Declares tracking_no, which the catalog does not have: drift.
			mapping("sales_core.shipments", "public_shipments", "public.shipments",
				[2]string{"public_shipments_id", "id"},
				[2]string{"public_shipments_tracking", "tracking_no"},
			),
			// Points at Data the World never declared: unexplained.
			mapping("sales_core.old_orders", "public_old_orders", "public.old_orders",
				[2]string{"public_shipments_id", "id"},
			),
			mapping("sales_core.customer_archive_a", "public_customers", "public.customer_archive",
				[2]string{"public_customers_id", "id"},
			),
			mapping("sales_core.customer_archive_b", "public_customers", "public.customer_archive",
				[2]string{"public_customers_name", "name"},
			),
			// A declaration with no physical home: the catalog has no
			// public.legacy_notes table.
			mapping("sales_core.legacy_notes", "public_customers", "public.legacy_notes",
				[2]string{"public_customers_id", "id"},
			),
		},
	}
}

func rowsByTable(plan adoption.Plan) map[string]adoption.TableAdoption {
	rows := map[string]adoption.TableAdoption{}
	for _, row := range plan.Tables {
		rows[row.Table] = row
	}
	return rows
}

// TestPlanSeparatesEveryAdoptionState pins one row per state. A failure here
// means the plan merged two different facts into one word.
func TestPlanSeparatesEveryAdoptionState(t *testing.T) {
	plan := adoption.Build(adoptedWorld(), legacySchema())
	rows := rowsByTable(plan)

	// Modeled: mapping declares exactly the observed columns and the Owner named
	// a business key, so there is nothing left to do.
	customers := rows["public.customers"]
	if customers.State != adoption.CoverageModelled {
		t.Fatalf("public.customers state=%q, want %q (reasons=%v)", customers.State, adoption.CoverageModelled, customers.Reasons)
	}
	if customers.NextStep != adoption.StepNone {
		t.Fatalf("public.customers nextStep=%q, want %q", customers.NextStep, adoption.StepNone)
	}
	if customers.SemanticData != "public_customers" {
		t.Fatalf("public.customers semanticData=%q", customers.SemanticData)
	}
	if len(customers.AcceptedCandidateKeys) != 1 || customers.AcceptedCandidateKeys[0] != "public_customers_customer_key" {
		t.Fatalf("public.customers acceptedKeys=%v", customers.AcceptedCandidateKeys)
	}

	// Modeled, with a fact beside it: the catalog gained discount_pct after the
	// mapping was written, and the Mapping does not declare it. Under #6964 C2
	// an observed column the Mapping leaves out is not drift: the declaration
	// says what this meaning uses, and the extra column is named in
	// unmappedInMapping. Drift is the other direction (shipments, below).
	orderLines := rows["public.order_lines"]
	if orderLines.State != adoption.CoverageModelled {
		t.Fatalf("public.order_lines state=%q, want %q (reasons=%v)", orderLines.State, adoption.CoverageModelled, orderLines.Reasons)
	}
	if len(orderLines.UnmappedInMapping) != 1 || orderLines.UnmappedInMapping[0] != "discount_pct" {
		t.Fatalf("public.order_lines unmappedInMapping=%v, want [discount_pct]", orderLines.UnmappedInMapping)
	}
	if len(orderLines.MissingInCatalog) != 0 {
		t.Fatalf("public.order_lines missingInCatalog=%v, want empty", orderLines.MissingInCatalog)
	}
	// order_lines has no business key from the Owner, so the smallest next step
	// is to author one even though the columns agree.
	if orderLines.NextStep != adoption.StepAuthorCandidateKey {
		t.Fatalf("public.order_lines nextStep=%q, want %q", orderLines.NextStep, adoption.StepAuthorCandidateKey)
	}

	// Drifted: the Mapping declares tracking_no, and the catalog has no such
	// column. This is the only direction that is drift.
	shipments := rows["public.shipments"]
	if shipments.State != adoption.CoverageMappedWithDrift {
		t.Fatalf("public.shipments state=%q, want %q (reasons=%v)", shipments.State, adoption.CoverageMappedWithDrift, shipments.Reasons)
	}
	if shipments.NextStep != adoption.StepReconcileMapping {
		t.Fatalf("public.shipments nextStep=%q, want %q", shipments.NextStep, adoption.StepReconcileMapping)
	}
	if len(shipments.MissingInCatalog) != 1 || shipments.MissingInCatalog[0] != "tracking_no" {
		t.Fatalf("public.shipments missingInCatalog=%v, want [tracking_no]", shipments.MissingInCatalog)
	}

	// Unexplained: the Mapping points at Data the World never declared. The
	// declaration is wrong, so coverage cannot be decided from it.
	oldOrders := rows["public.old_orders"]
	if oldOrders.State != adoption.CoverageUnexplained {
		t.Fatalf("public.old_orders state=%q, want %q (reasons=%v)", oldOrders.State, adoption.CoverageUnexplained, oldOrders.Reasons)
	}
	if oldOrders.NextStep != adoption.StepNone {
		t.Fatalf("public.old_orders nextStep=%q, want %q", oldOrders.NextStep, adoption.StepNone)
	}

	// CandidateOnly: nothing accepted claims orders, but the projection can.
	orders := rows["public.orders"]
	if orders.State != adoption.CoverageCandidateOnly {
		t.Fatalf("public.orders state=%q, want %q (reasons=%v)", orders.State, adoption.CoverageCandidateOnly, orders.Reasons)
	}
	if orders.NextStep != adoption.StepModelTable {
		t.Fatalf("public.orders nextStep=%q, want %q", orders.NextStep, adoption.StepModelTable)
	}
	if orders.CandidateData != "public_orders" {
		t.Fatalf("public.orders candidateData=%q, want public_orders", orders.CandidateData)
	}
	// orders has a physical primary key, so the projection offers a candidate key.
	if orders.CandidateKeyCount != 1 {
		t.Fatalf("public.orders candidateKeyCount=%d, want 1", orders.CandidateKeyCount)
	}

	// audit_log is an ordinary table with no primary key: still a candidate, but
	// the projection derives no key from it. The zero must be visible in the row.
	audit := rows["public.audit_log"]
	if audit.State != adoption.CoverageCandidateOnly {
		t.Fatalf("public.audit_log state=%q, want %q (reasons=%v)", audit.State, adoption.CoverageCandidateOnly, audit.Reasons)
	}
	if audit.CandidateKeyCount != 0 {
		t.Fatalf("public.audit_log candidateKeyCount=%d, want 0", audit.CandidateKeyCount)
	}
	if audit.Kind != string(physical.TableKindTable) {
		t.Fatalf("public.audit_log kind=%q", audit.Kind)
	}

	// Partitioned: two accepted Mappings claim the same view, and their columns do
	// not overlap. Each covers the part of the view its own meaning describes, so
	// the union decides the coverage: the view is modelled, not ambiguous (#6964
	// C1). The row names both Mappings rather than picking one.
	archive := rows["public.customer_archive"]
	if archive.State != adoption.CoverageModelled {
		t.Fatalf("public.customer_archive state=%q, want %q (reasons=%v)", archive.State, adoption.CoverageModelled, archive.Reasons)
	}
	if archive.MappingCount != 2 {
		t.Fatalf("public.customer_archive mappingCount=%d, want 2", archive.MappingCount)
	}
	if archive.Mapping != "" {
		t.Fatalf("public.customer_archive named a single mapping %q; a partition has two", archive.Mapping)
	}
	if len(archive.Mappings) != 2 || archive.Mappings[0] != "sales_core.customer_archive_a" || archive.Mappings[1] != "sales_core.customer_archive_b" {
		t.Fatalf("public.customer_archive mappings=%v, want both, sorted", archive.Mappings)
	}
	if len(archive.MappedColumns) != 2 || archive.MappedColumns[0] != "id" || archive.MappedColumns[1] != "name" {
		t.Fatalf("public.customer_archive mappedColumns=%v, want [id name]", archive.MappedColumns)
	}
	if len(archive.UnmappedInMapping) != 0 {
		t.Fatalf("public.customer_archive unmappedInMapping=%v, want empty (the two cover the view)", archive.UnmappedInMapping)
	}
	if archive.Kind != string(physical.TableKindView) {
		t.Fatalf("public.customer_archive kind=%q, want view", archive.Kind)
	}
}

// TestTotalsAlwaysSumToTables keeps the counts honest: a state that is counted
// in two places, or not at all, is a reporting defect a consumer reads as
// progress.
func TestTotalsAlwaysSumToTables(t *testing.T) {
	plan := adoption.Build(adoptedWorld(), legacySchema())
	totals := plan.Totals
	sum := totals.Modelled + totals.MappedWithDrift + totals.CandidateOnly + totals.Unexplained
	if totals.Tables != len(plan.Tables) {
		t.Fatalf("totals.tables=%d but %d rows", totals.Tables, len(plan.Tables))
	}
	if sum != totals.Tables {
		t.Fatalf("state counts sum to %d, want %d (%+v)", sum, totals.Tables, totals)
	}
	// Hand-counted from the fixture: customers, order_lines and customer_archive
	// are modelled (order_lines has an undelcared-but-observed column, which is
	// a fact, not drift; customer_archive is a two-Mapping partition), shipments
	// drifts (it declares tracking_no the catalog lacks), orders and audit_log
	// are candidate-only, and old_orders is unexplained (its Mapping points at
	// undeclared Data).
	if totals.Modelled != 3 || totals.MappedWithDrift != 1 ||
		totals.CandidateOnly != 2 || totals.Unexplained != 1 {
		t.Fatalf("totals=%+v, want modelled=3 mappedWithDrift=1 candidateOnly=2 unexplained=1", totals)
	}
}

// TestDeclarationsWithoutPhysicalHomeAreReported keeps the inverse gap visible:
// a mapping whose table the catalog never saw is a declaration the existing
// system does not back, and dropping it would hide a real disagreement.
func TestDeclarationsWithoutPhysicalHomeAreReported(t *testing.T) {
	plan := adoption.Build(adoptedWorld(), legacySchema())
	if len(plan.MappingsWithoutTable) != 1 {
		t.Fatalf("mappingsWithoutTable=%+v, want exactly one", plan.MappingsWithoutTable)
	}
	entry := plan.MappingsWithoutTable[0]
	if entry.Mapping != "sales_core.legacy_notes" {
		t.Fatalf("mapping=%q", entry.Mapping)
	}
	if entry.Table != "public.legacy_notes" {
		t.Fatalf("table=%q", entry.Table)
	}
	if !entry.DataAccepted {
		t.Fatalf("dataAccepted=false; public_customers is accepted in this fixture")
	}
}

// TestPlanSchemaVersionIsTheWireValue pins the literal, not the Go constant.
// The constant could be changed together with every reader and the JSON on the
// wire would silently move; consumers outside this repository store that string.
func TestPlanSchemaVersionIsTheWireValue(t *testing.T) {
	if adoption.PlanSchemaVersion != "tei.adoption.plan/v0" {
		t.Fatalf("PlanSchemaVersion=%q, want the published wire value", adoption.PlanSchemaVersion)
	}
}

// TestEmptyObservationYieldsAnEmptyPlan pins the zero case: an empty catalog
// yields zero tables and zero counts, not a nil slice a consumer has to
// special-case, and not an error.
func TestEmptyObservationYieldsAnEmptyPlan(t *testing.T) {
	plan := adoption.Build(ir.World{}, physical.SchemaSnapshot{Database: "empty_db"})
	if plan.SchemaVersion != adoption.PlanSchemaVersion {
		t.Fatalf("schemaVersion=%q", plan.SchemaVersion)
	}
	if plan.Effect != "read-only" {
		t.Fatalf("effect=%q", plan.Effect)
	}
	if plan.Tables == nil {
		t.Fatal("tables is nil; an empty plan must still be a list")
	}
	if len(plan.Tables) != 0 {
		t.Fatalf("tables=%d", len(plan.Tables))
	}
	if plan.Totals != (adoption.PlanTotals{}) {
		t.Fatalf("totals=%+v, want zero", plan.Totals)
	}
	if len(plan.AuthorityLimits) == 0 {
		t.Fatal("authorityLimits is empty; the plan's limits must always be stated")
	}
}

// TestCandidateOnlyNeverClaimsAcceptedMeaning is the overclaim guard. A table
// the projection can describe must not be reported as modelled, and the row must
// not name accepted Data that does not exist.
func TestCandidateOnlyNeverClaimsAcceptedMeaning(t *testing.T) {
	plan := adoption.Build(ir.World{}, legacySchema())
	for _, row := range plan.Tables {
		if row.State == adoption.CoverageModelled {
			t.Fatalf("%s reported modelled with an empty World", row.Table)
		}
		if row.SemanticData != "" {
			t.Fatalf("%s reported semanticData=%q with an empty World", row.Table, row.SemanticData)
		}
	}
	if plan.Totals.Modelled != 0 {
		t.Fatalf("modelled=%d with an empty World", plan.Totals.Modelled)
	}
}

// TestMappingToUnacceptedDataIsItsOwnGap separates "the Data was never modelled"
// from "the mapping points at something that does not exist": a mapping whose
// target Data is absent must not be reported as drift or as modelled. When the
// plan is built through the CLI, validation refuses the World first with
// UNKNOWN_PERSISTENCE_SEMANTIC_DATA (#6964 C3); this package-level test keeps
// the plan honest when it is built from an unvalidated World.
func TestMappingToUnacceptedDataIsItsOwnGap(t *testing.T) {
	world := ir.World{
		Persistence: []persistence.Mapping{
			mapping("sales_core.ghost", "public_ghost", "public.customers",
				[2]string{"public_ghost_id", "id"}),
		},
	}
	plan := adoption.Build(world, legacySchema())
	rows := rowsByTable(plan)
	found, ok := rows["public.customers"]
	if !ok {
		t.Fatal("public.customers missing from the plan")
	}
	if found.State != adoption.CoverageUnexplained {
		t.Fatalf("state=%q, want %q (reasons=%v)", found.State, adoption.CoverageUnexplained, found.Reasons)
	}
	if found.NextStep != adoption.StepNone {
		t.Fatalf("nextStep=%q; a mapping to an unaccepted Data is a modelling gap, not a reconcile step", found.NextStep)
	}
}

// TestColumnOrderDoesNotCreateFalseDrift pins that comparing columns as sets, not
// sequences, is deliberate: a mapping may declare columns in a different order
// from the catalog and it is still the same mapping.
func TestColumnOrderDoesNotCreateFalseDrift(t *testing.T) {
	schema := physical.SchemaSnapshot{
		Database: "sales_core",
		Tables: []physical.Table{{
			Schema: "public", Name: "customers", Kind: physical.TableKindTable,
			Columns: []physical.Column{
				column("id", "int8", 1, false),
				column("name", "varchar", 2, false),
			},
			PrimaryKey: []string{"id"},
		}},
	}
	world := ir.World{
		Semantics: []semantic.Namespace{{
			ID: "sales",
			Data: []semantic.Data{{
				ID: "public_customers", Symbol: "Customers",
				CandidateKeys: []semantic.CandidateKey{{ID: "public_customers_key"}},
			}},
		}},
		Persistence: []persistence.Mapping{
			// Declared in reverse catalog order.
			mapping("sales_core.customers", "public_customers", "public.customers",
				[2]string{"public_customers_name", "name"},
				[2]string{"public_customers_id", "id"},
			),
		},
	}
	plan := adoption.Build(world, schema)
	if len(plan.Tables) != 1 {
		t.Fatalf("tables=%d", len(plan.Tables))
	}
	if plan.Tables[0].State != adoption.CoverageModelled {
		t.Fatalf("state=%q, want modelled; column order must not read as drift (reasons=%v)",
			plan.Tables[0].State, plan.Tables[0].Reasons)
	}
}

// TestUnqualifiedMappingTableResolvesUniquely pins that a mapping declaring
// "customers" (no schema) resolves to the one public.customers table, using the
// snapshot's own resolution rule, instead of being reported as a missing table.
func TestUnqualifiedMappingTableResolvesUniquely(t *testing.T) {
	schema := physical.SchemaSnapshot{
		Database: "sales_core",
		Tables: []physical.Table{{
			Schema: "public", Name: "customers", Kind: physical.TableKindTable,
			Columns:    []physical.Column{column("id", "int8", 1, false)},
			PrimaryKey: []string{"id"},
		}},
	}
	world := ir.World{
		Semantics: []semantic.Namespace{{
			ID: "sales",
			Data: []semantic.Data{{
				ID: "public_customers", Symbol: "Customers",
				CandidateKeys: []semantic.CandidateKey{{ID: "public_customers_key"}},
			}},
		}},
		Persistence: []persistence.Mapping{
			mapping("sales_core.customers", "public_customers", "customers",
				[2]string{"public_customers_id", "id"}),
		},
	}
	plan := adoption.Build(world, schema)
	if len(plan.MappingsWithoutTable) != 0 {
		t.Fatalf("mappingsWithoutTable=%+v; a unique unqualified name is not a missing table", plan.MappingsWithoutTable)
	}
	if len(plan.Tables) != 1 || plan.Tables[0].State != adoption.CoverageModelled {
		t.Fatalf("tables=%+v, want one modelled row", plan.Tables)
	}
}

// TestAcceptedDataWithoutMappingIsNotMapped keeps the vocabulary closed: an
// accepted Data with no mapping is not a mapping. The next step is the smaller
// of the two possible ones — write the Persistence Mapping rather than author
// the Data again — but that rests only on identity equality, which is a hint and
// not proof that the two mean the same thing.
func TestAcceptedDataWithoutMappingIsNotMapped(t *testing.T) {
	schema := physical.SchemaSnapshot{
		Database: "sales_core",
		Tables: []physical.Table{{
			Schema: "public", Name: "orders", Kind: physical.TableKindTable,
			Columns:    []physical.Column{column("id", "int8", 1, false)},
			PrimaryKey: []string{"id"},
		}},
	}
	world := ir.World{
		Semantics: []semantic.Namespace{{
			ID: "sales",
			// The Data ID happens to match what the projection produces, but
			// there is no mapping, so the table is not mapped.
			Data: []semantic.Data{{ID: "public_orders", Symbol: "Orders"}},
		}},
	}
	plan := adoption.Build(world, schema)
	if plan.Tables[0].State != adoption.CoverageCandidateOnly {
		t.Fatalf("state=%q, want candidate-only: accepted Data without a mapping is not a mapping", plan.Tables[0].State)
	}
	if plan.Tables[0].NextStep != adoption.StepMapData {
		t.Fatalf("nextStep=%q, want map-data: the Data exists, so mapping it is smaller than authoring it",
			plan.Tables[0].NextStep)
	}
	if len(plan.Tables[0].AcceptedCandidateKeys) != 0 {
		t.Fatalf("acceptedKeys=%v, want empty: this table is not mapped", plan.Tables[0].AcceptedCandidateKeys)
	}
	// The reason must say the claim rests on identity equality, not that the two
	// meanings were proven to be the same.
	found := false
	for _, reason := range plan.Tables[0].Reasons {
		if reason == "world-declares-data-with-the-projected-identity" {
			found = true
		}
	}
	if !found {
		t.Fatalf("reasons=%v, want the identity-equality reason stated", plan.Tables[0].Reasons)
	}
}

// TestMappedDataWithoutBusinessKeyAsksForOne pins the first increment the
// adoption effort actually needs: a table can be fully mapped and still have no
// Owner-accepted business identity.
func TestMappedDataWithoutBusinessKeyAsksForOne(t *testing.T) {
	schema := physical.SchemaSnapshot{
		Database: "sales_core",
		Tables: []physical.Table{{
			Schema: "public", Name: "audit_log", Kind: physical.TableKindTable,
			Columns: []physical.Column{
				column("at", "timestamptz", 1, false),
				column("payload", "jsonb", 2, false),
			},
		}},
	}
	world := ir.World{
		Semantics: []semantic.Namespace{{
			ID: "sales",
			// Accepted Data, deliberately without any candidate key.
			Data: []semantic.Data{{ID: "public_audit_log", Symbol: "AuditLog"}},
		}},
		Persistence: []persistence.Mapping{
			mapping("sales_core.audit_log", "public_audit_log", "public.audit_log",
				[2]string{"public_audit_log_at", "at"},
				[2]string{"public_audit_log_payload", "payload"},
			),
		},
	}
	plan := adoption.Build(world, schema)
	if plan.Tables[0].State != adoption.CoverageModelled {
		t.Fatalf("state=%q, want modelled (reasons=%v)", plan.Tables[0].State, plan.Tables[0].Reasons)
	}
	if plan.Tables[0].NextStep != adoption.StepAuthorCandidateKey {
		t.Fatalf("nextStep=%q, want %q", plan.Tables[0].NextStep, adoption.StepAuthorCandidateKey)
	}
	if len(plan.Tables[0].AcceptedCandidateKeys) != 0 {
		t.Fatalf("acceptedKeys=%v, want empty", plan.Tables[0].AcceptedCandidateKeys)
	}
}
