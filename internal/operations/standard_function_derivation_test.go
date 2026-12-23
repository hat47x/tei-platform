package operations

import (
	"encoding/json"
	"strings"
	"testing"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/database"
	"tei/internal/database/persistence"
	"tei/internal/ir"
	"tei/internal/semantic"
)

// standardFunctionWorld is one synthetic Workspace with the four derivation
// inputs the goal names: semantic types on the attributes, a data structure
// (Data + candidate key + persistence), semantic roles (the capabilities' create
// and update intents and their confirmed outcomes), and operation contracts
// (the application Patterns). It is deliberately small: one Data, two write
// capabilities, five Patterns and one effect-less command.
func standardFunctionWorld() ir.World {
	order := semantic.Data{
		ID:     "sales.order",
		Symbol: "Order",
		Attributes: []semantic.Attribute{
			{ID: "sales.order.order_id", Symbol: "orderId", TypeRef: "std.identifier"},
			{ID: "sales.order.status", Symbol: "status", TypeRef: "sales.order.status"},
			{ID: "sales.order.ordered_at", Symbol: "orderedAt", TypeRef: "std.datetime"},
			{ID: "sales.order.total", Symbol: "total", TypeRef: "std.money"},
		},
		CandidateKeys: []semantic.CandidateKey{{
			ID: "sales.order.business_key", Symbol: "businessKey",
			Attributes: []core.CanonicalID{"sales.order.order_id"},
		}},
	}
	return ir.World{
		Semantics: []semantic.Namespace{{
			ID:   "sales",
			Data: []semantic.Data{order},
			Capabilities: []semantic.Capability{
				{
					ID:     "sales.order.register",
					Inputs: []semantic.Parameter{{Name: "order", Type: "sales.order"}},
					Output: "sales.order",
					Outcomes: []semantic.Outcome{
						{Name: "created"},
						{Name: "duplicate"},
					},
					Effect: &semantic.DataEffect{Kind: semantic.DataEffectCreate, Data: "sales.order"},
				},
				{
					ID:     "sales.order.cancel",
					Inputs: []semantic.Parameter{{Name: "order", Type: "sales.order"}},
					Output: "sales.order",
					// No named outcomes here: this world exercises the existing
					// command-to-update replacement path. Outcome-named update
					// commands keep separate operation ids (see
					// outcome_named_action_test.go).
					Effect: &semantic.DataEffect{Kind: semantic.DataEffectUpdate, Data: "sales.order"},
				},
				{
					ID:     "sales.order.probe",
					Output: "sales.order",
				},
			},
		}},
		Applications: []application.Application{{
			ID: "order_entry",
			Databases: []application.DatabaseRequirement{{
				Alias: "sales", TargetDatabase: "sales_core", Access: database.AccessReadWrite,
			}},
			Patterns: []application.Pattern{
				{ID: "order_entry.recent_orders", Kind: application.PatternBrowse, Data: "sales.order"},
				{ID: "order_entry.all_orders", Kind: application.PatternBrowse, Data: "sales.order"},
				{ID: "order_entry.order_record", Kind: application.PatternRecord, Data: "sales.order"},
				{ID: "order_entry.submit_order", Kind: application.PatternCommand, Capability: "sales.order.cancel"},
				{ID: "order_entry.noop_command", Kind: application.PatternCommand, Capability: "sales.order.probe"},
			},
		}},
		Persistence: []persistence.Mapping{{
			ID: "sales_core.order", Database: "sales_core", SemanticData: "sales.order",
			Table: "orders", PrimaryKey: []core.CanonicalID{"sales.order.order_id"},
			Columns: []persistence.ColumnMapping{
				{Attribute: "sales.order.order_id", Column: "order_id", Storage: persistence.StorageInt64, Nullability: persistence.Required},
				{Attribute: "sales.order.status", Column: "status", Storage: persistence.StorageVarchar, Nullability: persistence.Required},
				{Attribute: "sales.order.ordered_at", Column: "ordered_at", Storage: persistence.StorageDateTimeTZ, Nullability: persistence.Required},
				{Attribute: "sales.order.total", Column: "total", Storage: persistence.StorageDecimal, Nullability: persistence.Required},
			},
		}},
	}
}

// TestTheSameDerivationFeedsEveryConsumer is the one-scenario acceptance this
// goal asks for: one synthetic World produces the standard operations, one
// declaration replaces a derived operation, two declarations compete for another,
// and every consumer reads the same facts without a second derivation. The
// expected values are written from the declarations above, not from a run.
func TestTheSameDerivationFeedsEveryConsumer(t *testing.T) {
	world := standardFunctionWorld()

	// 1. Derivation: the standard operations exist without per-operation
	// declarations; the declaration priority rule replaces only the operations it
	// names and reports the competing pair instead of choosing.
	surface := DeriveOperationSurface(world, "order_entry")
	if len(surface.Operations) != 5 {
		t.Fatalf("operations = %d (%+v), want 4 standard operations plus the declared command",
			len(surface.Operations), surface.Operations)
	}
	list := operationByID(t, surface, "order_entry.list.sales.order")
	if list.Origin != "derived" {
		t.Fatalf("a conflicted list must stay derived: %+v", list)
	}
	read := operationByID(t, surface, "order_entry.read.sales.order")
	if read.Origin != "overridden" || read.OverriddenBy != "order_entry.order_record" {
		t.Fatalf("record must replace read: %+v", read)
	}
	update := operationByID(t, surface, "order_entry.update.sales.order")
	if update.Origin != "overridden" || update.OverriddenBy != "order_entry.submit_order" {
		t.Fatalf("command must replace the bound update: %+v", update)
	}
	create := operationByID(t, surface, "order_entry.create.sales.order")
	if create.Origin != "derived" || create.Binding != "sales.order.register" {
		t.Fatalf("create must stay derived and bound: %+v", create)
	}
	command := operationByID(t, surface, "order_entry.noop_command")
	if command.Kind != "command" || command.Origin != "declared" || command.Autonomy != "human-gated" {
		t.Fatalf("an effect-less command must be a declared human-gated command: %+v", command)
	}
	if len(surface.Conflicts) != 1 || surface.Conflicts[0].Application != "order_entry" ||
		surface.Conflicts[0].Target != "sales.order" || surface.Conflicts[0].Kind != "list" {
		t.Fatalf("conflicts = %+v, want the competing browse declarations on sales.order/list", surface.Conflicts)
	}
	if surface.Summary.Derived != 2 || surface.Summary.Overridden != 2 ||
		surface.Summary.Declared != 1 || surface.Summary.Conflicts != 1 {
		t.Fatalf("summary = %+v, want derived 2 / overridden 2 / declared 1 / conflicts 1", surface.Summary)
	}

	// 2. Determinism: the same World answers the same bytes.
	first, err := json.Marshal(surface)
	if err != nil {
		t.Fatal(err)
	}
	second, err := json.Marshal(DeriveOperationSurface(world, "order_entry"))
	if err != nil {
		t.Fatal(err)
	}
	if string(first) != string(second) {
		t.Fatal("the derivation is not deterministic")
	}

	// 3. Contract: the replaced read names its declaration; a declared command
	// refuses a contract with the reason instead of describing invented storage.
	contract, err := BuildOperationContract(world, "order_entry", "order_entry.read.sales.order")
	if err != nil {
		t.Fatalf("read contract: %v", err)
	}
	if contract.Origin != "overridden" || contract.OverriddenBy != "order_entry.order_record" {
		t.Fatalf("contract lost the declaring pattern: %+v", contract)
	}
	if _, err := BuildOperationContract(world, "order_entry", "order_entry.noop_command"); err == nil ||
		!strings.Contains(err.Error(), "declared command") {
		t.Fatalf("declared command contract must be refused with its reason: %v", err)
	}
	form, err := BuildOperationForm(world, "order_entry", "order_entry.update.sales.order")
	if err != nil {
		t.Fatalf("update form: %v", err)
	}
	if form.Origin != "overridden" || form.OverriddenBy != "order_entry.submit_order" {
		t.Fatalf("form lost the declaring pattern: %+v", form)
	}

	// 4. Application API: the document publishes the operations with contracts and
	// names the conflicted operation plus the refused declaration.
	doc, err := BuildApplicationAPI(world, "order_entry")
	if err != nil {
		t.Fatalf("application api: %v", err)
	}
	if len(doc.Conflicts) != 1 || doc.Conflicts[0].Application != "order_entry" {
		t.Fatalf("application api conflicts = %+v", doc.Conflicts)
	}
	if len(doc.Operations) != 4 {
		t.Fatalf("application api published %d operations, want the 4 derivable ones", len(doc.Operations))
	}
	foundRefusal := false
	for _, unresolved := range doc.Unresolved {
		if unresolved.Subject == "order_entry.noop_command" &&
			strings.Contains(unresolved.Detail, "declared command") {
			foundRefusal = true
		}
	}
	if !foundRefusal {
		t.Fatalf("the refused declaration must be named in the document: %+v", doc.Unresolved)
	}

	// 5. Dialogue: a booting channel sees the replacement and the unreadable
	// declaration, not a smaller application.
	index, err := BuildDialogueIndex(world, "order_entry", dialogueChannelCLI)
	if err != nil {
		t.Fatalf("dialogue index: %v", err)
	}
	var entry *DialogueIndexEntry
	for i := range index.Entries {
		if index.Entries[i].Operation == "order_entry.read.sales.order" {
			entry = &index.Entries[i]
		}
	}
	if entry == nil || entry.Origin != "overridden" || entry.OverriddenBy != "order_entry.order_record" {
		t.Fatalf("dialogue entry lost the declaring pattern: %+v", entry)
	}
	unsupported := false
	for _, gap := range index.Unsupported {
		if gap.Operation == "order_entry.noop_command" {
			unsupported = true
		}
	}
	if !unsupported {
		t.Fatalf("the declared command must be unsupported, not silently absent: %+v", index.Unsupported)
	}

	// 6. Composition: the recipe view copies the replacements and the conflict
	// beside the derived kinds.
	report := DeriveStandardRecipes(world, "order_entry")
	composition := recipeComposition(t, report, "sales.order")
	if len(composition.Replacements) != 2 {
		t.Fatalf("replacements = %+v, want read and update", composition.Replacements)
	}
	if len(composition.Conflicts) != 1 || composition.Conflicts[0].Kind != "list" {
		t.Fatalf("composition conflicts = %+v, want the list conflict", composition.Conflicts)
	}
	if len(composition.Operations) != 4 {
		t.Fatalf("composition must keep the derived kinds: %+v", composition.Operations)
	}

	// 7. Design artifact: the artifact package reads the same World and carries
	// the conflict as unresolved. That side is pinned by
	// internal/artifact's own tests (TestRenderOperationSurfaceCarriesConflictsAsUnresolved
	// and the reference-workspace consistency test); this scenario stops at the
	// surface so the two packages do not import each other.
}

func operationByID(t *testing.T, surface OperationSurface, id string) Operation {
	t.Helper()
	for _, operation := range surface.Operations {
		if operation.ID == id {
			return operation
		}
	}
	t.Fatalf("operation %s is missing: %+v", id, surface.Operations)
	return Operation{}
}

func recipeComposition(t *testing.T, report StandardRecipeReport, data string) DataComposition {
	t.Helper()
	for _, composition := range report.Compositions {
		if composition.Data == data {
			return composition
		}
	}
	t.Fatalf("composition for %s is missing: %+v", data, report.Compositions)
	return DataComposition{}
}
