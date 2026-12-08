package operations

import (
	"testing"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/ir"
	"tei/internal/semantic"
)

// collectionTestWorld is a header Data, a detail Data with a many relation, and a
// declared capability that updates the header and accepts the detail.
func collectionTestWorld(declareCapability bool) ir.World {
	header := semantic.Data{
		ID:     "sales.order",
		Symbol: "Order",
		Attributes: []semantic.Attribute{
			{ID: "sales.order.order_id", Symbol: "orderId", TypeRef: "std.identifier", Required: true},
			{ID: "sales.order.status", Symbol: "status", TypeRef: "std.code"},
		},
		CandidateKeys: []semantic.CandidateKey{{
			ID:         "sales.order.business_key",
			Symbol:     "businessKey",
			Attributes: []core.CanonicalID{"sales.order.order_id"},
		}},
		Relations: []semantic.Relation{{
			ID:          "sales.order.lines",
			Target:      "sales.order_line",
			Cardinality: semantic.CardinalityMany,
		}},
	}
	detail := semantic.Data{
		ID:     "sales.order_line",
		Symbol: "OrderLine",
		Attributes: []semantic.Attribute{
			{ID: "sales.order_line.order_line_id", Symbol: "orderLineId", TypeRef: "std.identifier", Required: true},
			{ID: "sales.order_line.line_number", Symbol: "lineNumber", TypeRef: "std.integer", Required: true},
		},
		CandidateKeys: []semantic.CandidateKey{{
			ID:         "sales.order_line.business_key",
			Symbol:     "businessKey",
			Attributes: []core.CanonicalID{"sales.order_line.order_line_id"},
		}},
	}
	namespace := semantic.Namespace{
		ID:   "sales",
		Data: []semantic.Data{header, detail},
	}
	if declareCapability {
		namespace.Capabilities = []semantic.Capability{{
			ID: "sales.order.save_all",
			Inputs: []semantic.Parameter{
				{Name: "header", Type: "sales.order"},
				{Name: "lines", Type: "sales.order_line"},
			},
			Outcomes: []semantic.Outcome{
				{Name: "saved"},
			},
			Effect: &semantic.DataEffect{Kind: semantic.DataEffectUpdate, Data: "sales.order"},
		}}
	}
	return ir.World{
		Semantics: []semantic.Namespace{namespace},
		Applications: []application.Application{{
			ID: "order_entry",
			Databases: []application.DatabaseRequirement{{
				Alias:          "sales",
				TargetDatabase: "sales_core",
				Access:         "read-write",
			}},
		}},
		Persistence: []persistence.Mapping{
			{
				ID:           "sales_core.order",
				Database:     "sales_core",
				SemanticData: "sales.order",
				Table:        "orders",
				PrimaryKey:   []core.CanonicalID{"sales.order.order_id"},
				Columns: []persistence.ColumnMapping{
					{Attribute: "sales.order.order_id", Column: "order_id", Storage: persistence.StorageInt64, Nullability: persistence.Required},
					{Attribute: "sales.order.status", Column: "status", Storage: persistence.StorageVarchar, Nullability: persistence.Required},
				},
			},
			{
				ID:           "sales_core.order_line",
				Database:     "sales_core",
				SemanticData: "sales.order_line",
				Table:        "order_lines",
				PrimaryKey:   []core.CanonicalID{"sales.order_line.order_line_id"},
				Columns: []persistence.ColumnMapping{
					{Attribute: "sales.order_line.order_line_id", Column: "order_line_id", Storage: persistence.StorageInt64, Nullability: persistence.Required},
					{Attribute: "sales.order_line.line_number", Column: "line_number", Storage: persistence.StorageInt64, Nullability: persistence.Required},
				},
			},
		},
	}
}

// TestCollectionOperationIsDerivedFromOneDeclaredCapability fixes U9: the surface
// derives a save-collection operation when a declared capability can save a header
// and its detail set. The operation names the header key, the detail Data, the
// expected-state comparison and the capability, and it carries the stated limit
// that the detail-set guard, the digest and the receipt are not derived.
func TestCollectionOperationIsDerivedFromOneDeclaredCapability(t *testing.T) {
	surface := DeriveOperationSurface(collectionTestWorld(true), "")

	var collection Operation
	found := false
	for _, operation := range surface.Operations {
		if operation.Kind == "save_collection" {
			collection = operation
			found = true
		}
	}
	if !found {
		t.Fatalf("no save-collection operation was derived: %+v", surface.Operations)
	}
	if collection.ID != "order_entry.save_collection.sales.order" {
		t.Fatalf("id=%q", collection.ID)
	}
	if collection.Origin != "derived" {
		t.Fatalf("origin=%q", collection.Origin)
	}
	if collection.Binding != "sales.order.save_all" {
		t.Fatalf("binding=%q", collection.Binding)
	}
	if collection.Concurrency != "expected-state" {
		t.Fatalf("concurrency=%q", collection.Concurrency)
	}
	if collection.Autonomy != "attended" {
		t.Fatalf("autonomy=%q; a multi-level save is attended", collection.Autonomy)
	}
	// The header key and the detail Data are the inputs.
	if len(collection.Inputs) != 2 ||
		collection.Inputs[0] != "sales.order.order_id" ||
		collection.Inputs[1] != "sales.order.lines" {
		t.Fatalf("inputs=%+v", collection.Inputs)
	}
	// The effects name what is written: the header is updated, the detail set is
	// replaced. This is the distinction a per-Data update cannot express.
	if len(collection.Effects) != 2 ||
		collection.Effects[0] != "update:sales.order" ||
		collection.Effects[1] != "replace:sales.order.lines" {
		t.Fatalf("effects=%+v", collection.Effects)
	}
	// The per-Data operations are still derived: the collection operation adds to
	// the surface, it does not replace the header's own create/update.
	if _, ok := findOperation(surface, "order_entry.create.sales.order"); !ok {
		t.Fatalf("the header's own create operation is missing")
	}
	if _, ok := findOperation(surface, "order_entry.update.sales.order"); !ok {
		t.Fatalf("the header's own update operation is missing")
	}
}

// TestNoCollectionOperationWithoutADeclaredCapability fixes the fail-closed side:
// a many relation alone does not produce a save-collection operation, because the
// derivation does not invent a way to replace the detail set.
func TestNoCollectionOperationWithoutADeclaredCapability(t *testing.T) {
	surface := DeriveOperationSurface(collectionTestWorld(false), "")
	for _, operation := range surface.Operations {
		if operation.Kind == "save_collection" {
			t.Fatalf("a save-collection operation was derived without a declared capability: %+v", operation)
		}
	}
}

// TestCollectionOperationNeedsAHeaderKey fixes the missing-semantics gap.
func TestCollectionOperationNeedsAHeaderKey(t *testing.T) {
	world := collectionTestWorld(true)
	// Remove the header's candidate key and primary key: no identity to save under.
	world.Semantics[0].Data[0].CandidateKeys = nil
	for i := range world.Persistence {
		if world.Persistence[i].SemanticData == "sales.order" {
			world.Persistence[i].PrimaryKey = nil
		}
	}
	surface := DeriveOperationSurface(world, "")
	for _, operation := range surface.Operations {
		if operation.Kind == "save_collection" {
			t.Fatalf("a save-collection operation was derived without a header key: %+v", operation)
		}
	}
	gap, ok := findGap(surface, "sales.order", "save_collection")
	if !ok {
		t.Fatalf("no gap was reported for a header without a key: %+v", surface.Gaps)
	}
	if gap.Reason != "missing-semantics" {
		t.Fatalf("gap reason=%q", gap.Reason)
	}
}

// TestCollectionContractCarriesTheDetailSetAndItsStatedGaps fixes the contract
// side of U9: the derived save_collection contract names the detail relation, the
// rules that govern its rows, and states plainly that neither a detail-set guard
// nor a confirmed-result record is derived. An empty guard must not read like
// "last write wins is acceptable".
func TestCollectionContractCarriesTheDetailSetAndItsStatedGaps(t *testing.T) {
	contract, err := BuildOperationContract(collectionTestWorld(true), "order_entry", "order_entry.save_collection.sales.order")
	if err != nil {
		t.Fatalf("build the collection contract: %v", err)
	}
	if contract.DetailSet == nil {
		t.Fatalf("a save_collection contract carries no detailSet: %+v", contract)
	}
	if contract.DetailSet.Relation != "sales.order.lines" {
		t.Fatalf("detailSet relation=%q", contract.DetailSet.Relation)
	}
	if contract.DetailSet.Target != "sales.order_line" {
		t.Fatalf("detailSet target=%q", contract.DetailSet.Target)
	}
	if contract.DetailSet.Guard != "not-derived" {
		t.Fatalf("detailSet guard=%q; an absent guard must be stated, not omitted", contract.DetailSet.Guard)
	}
	if contract.DetailSet.GuardReason == "" {
		t.Fatalf("a not-derived guard carries no reason")
	}
	if contract.DetailSet.Receipt {
		t.Fatalf("the derived operation claims a confirmed-result record it does not have")
	}
	if contract.DetailSet.ReceiptReason == "" {
		t.Fatalf("a missing receipt carries no reason")
	}
	// The operation remains honest about its own authority.
	found := false
	for _, limit := range contract.AuthorityLimits {
		if limit == "contract-is-not-execution-authority" {
			found = true
		}
	}
	if !found {
		t.Fatalf("the collection contract dropped the execution-authority limit: %v", contract.AuthorityLimits)
	}
}

// TestCollectionContractReadsADeclaredDetailGuard fixes the difference between
// no guard and a declared guard: the contract reports the capability's digest
// requirement, while keeping clear that a declaration is not proof the binding
// compares the digest.
func TestCollectionContractReadsADeclaredDetailGuard(t *testing.T) {
	world := collectionTestWorld(true)
	world.Semantics[0].Capabilities[0].DetailGuard = semantic.DetailGuardDigest
	contract, err := BuildOperationContract(world, "order_entry", "order_entry.save_collection.sales.order")
	if err != nil {
		t.Fatalf("build the collection contract: %v", err)
	}
	if contract.DetailSet == nil || contract.DetailSet.Guard != "digest" {
		t.Fatalf("declared detailGuard was not read: %+v", contract.DetailSet)
	}
	if contract.DetailSet.GuardReason == "" {
		t.Fatalf("the declared guard carries no qualification")
	}
	// A guard a caller cannot satisfy is not a guard: the contract names the
	// input the caller must state.
	if contract.DetailSet.DigestInput != "detail_digest" {
		t.Fatalf("digestInput=%q; a digest guard must name its input", contract.DetailSet.DigestInput)
	}
	// The receipt is still absent: declaring a guard does not invent an
	// OperationID or a confirmed-result record.
	if contract.DetailSet.Receipt {
		t.Fatalf("declaring a digest guard also invented a receipt")
	}
}

// TestCollectionContractReadsADeclaredReceipt fixes the receipt half of U9: a
// capability that declares `receipt required` is reported as requiring an
// operation identity and a confirmed-result record, while the contract keeps
// clear that the declaration is not a record.
func TestCollectionContractReadsADeclaredReceipt(t *testing.T) {
	world := collectionTestWorld(true)
	world.Semantics[0].Capabilities[0].Receipt = semantic.ReceiptRequired
	contract, err := BuildOperationContract(world, "order_entry", "order_entry.save_collection.sales.order")
	if err != nil {
		t.Fatalf("build the collection contract: %v", err)
	}
	if contract.DetailSet == nil || !contract.DetailSet.Receipt {
		t.Fatalf("declared receipt was not read: %+v", contract.DetailSet)
	}
	if contract.DetailSet.ReceiptReason == "" {
		t.Fatalf("the declared receipt carries no qualification")
	}
	// Declaring a receipt does not invent a guard: the two are separate
	// requirements, and only the one that was declared is reported.
	if contract.DetailSet.Guard != "not-derived" {
		t.Fatalf("declaring a receipt also changed the guard to %q", contract.DetailSet.Guard)
	}
}

// TestDeclaringOneRequirementDoesNotImplyTheOther fixes the pair as independent.
func TestDeclaringOneRequirementDoesNotImplyTheOther(t *testing.T) {
	guardOnly := collectionTestWorld(true)
	guardOnly.Semantics[0].Capabilities[0].DetailGuard = semantic.DetailGuardDigest
	contract, err := BuildOperationContract(guardOnly, "order_entry", "order_entry.save_collection.sales.order")
	if err != nil {
		t.Fatalf("build the guard-only contract: %v", err)
	}
	if contract.DetailSet.Receipt {
		t.Fatalf("a digest guard implied a receipt")
	}

	receiptOnly := collectionTestWorld(true)
	receiptOnly.Semantics[0].Capabilities[0].Receipt = semantic.ReceiptRequired
	contract, err = BuildOperationContract(receiptOnly, "order_entry", "order_entry.save_collection.sales.order")
	if err != nil {
		t.Fatalf("build the receipt-only contract: %v", err)
	}
	if contract.DetailSet.DigestInput != "" {
		t.Fatalf("a receipt implied a digest input %q", contract.DetailSet.DigestInput)
	}
}

// TestSingleDataContractCarriesNoDetailSet// TestSingleDataContractCarriesNoDetailSet fixes the other side: a contract for one
// Data must not grow an empty detail-set section that reads like a declaration.
func TestSingleDataContractCarriesNoDetailSet(t *testing.T) {
	contract, err := BuildOperationContract(collectionTestWorld(true), "order_entry", "order_entry.update.sales.order")
	if err != nil {
		t.Fatalf("update contract unavailable: %v", err)
	}
	if contract.DetailSet != nil {
		t.Fatalf("a single-Data operation carries a detailSet: %+v", contract.DetailSet)
	}
}

// TestNoDigestInputWithoutADeclaredGuard fixes the other side: an undeclared
// guard must not name a digest input, because a required input would make the
// operation unsavable for a reason no declaration states.
func TestNoDigestInputWithoutADeclaredGuard(t *testing.T) {
	contract, err := BuildOperationContract(collectionTestWorld(true), "order_entry", "order_entry.save_collection.sales.order")
	if err != nil {
		t.Fatalf("build the collection contract: %v", err)
	}
	if contract.DetailSet == nil {
		t.Fatalf("no detailSet")
	}
	if contract.DetailSet.Guard != "not-derived" {
		t.Fatalf("guard=%q", contract.DetailSet.Guard)
	}
	if contract.DetailSet.DigestInput != "" {
		t.Fatalf("digestInput=%q without a declared guard", contract.DetailSet.DigestInput)
	}
}
