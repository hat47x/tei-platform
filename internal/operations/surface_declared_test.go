package operations

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/database"
	"tei/internal/database/persistence"
	"tei/internal/ir"
	"tei/internal/semantic"
)

// withPatterns returns a copy of the base derivation world that also declares
// the given Application Patterns. The derivation inputs (data, persistence,
// capabilities, aliases) are unchanged, so a test can isolate what the
// declaration priority rule did.
func withPatterns(world ir.World, patterns ...application.Pattern) ir.World {
	world.Applications[0].Patterns = append([]application.Pattern(nil), patterns...)
	return world
}

func findConflict(surface OperationSurface, target, kind string) (SurfaceConflict, bool) {
	for _, conflict := range surface.Conflicts {
		if conflict.Target == target && conflict.Kind == kind {
			return conflict, true
		}
	}
	return SurfaceConflict{}, false
}

// TestDeclaredBrowseAndRecordReplaceTheDerivedListAndRead fixes the design's
// priority rule (section 7 of the operation surface design):
// a declaration replaces the derived operation of the same kind and
// target, and the replaced operation keeps its entry with the declaring
// pattern's id.
func TestDeclaredBrowseAndRecordReplaceTheDerivedListAndRead(t *testing.T) {
	world := withPatterns(surfaceTestWorld(database.AccessReadWrite, true),
		application.Pattern{ID: "order_entry.recent_orders", Kind: application.PatternBrowse, Data: "sales.order"},
		application.Pattern{ID: "order_entry.order_record", Kind: application.PatternRecord, Data: "sales.order"},
	)
	surface := DeriveOperationSurface(world, "order_entry")

	list, ok := findOperation(surface, "order_entry.list.sales.order")
	if !ok {
		t.Fatalf("the derived list must keep its entry: %+v", surface.Operations)
	}
	if list.Origin != "overridden" || list.OverriddenBy != "order_entry.recent_orders" {
		t.Fatalf("browse must replace list: origin=%q overriddenBy=%q", list.Origin, list.OverriddenBy)
	}
	read, ok := findOperation(surface, "order_entry.read.sales.order")
	if !ok {
		t.Fatalf("the derived read must keep its entry: %+v", surface.Operations)
	}
	if read.Origin != "overridden" || read.OverriddenBy != "order_entry.order_record" {
		t.Fatalf("record must replace read: origin=%q overriddenBy=%q", read.Origin, read.OverriddenBy)
	}
	// The declarations are browse/record only: the write operations are still
	// derived, and the read paths keep their identifying inputs.
	if create, _ := findOperation(surface, "order_entry.create.sales.order"); create.Origin != "derived" {
		t.Fatalf("a read declaration must not replace create: %+v", create)
	}
	if update, _ := findOperation(surface, "order_entry.update.sales.order"); update.Origin != "derived" {
		t.Fatalf("a read declaration must not replace update: %+v", update)
	}
	if len(read.Inputs) == 0 {
		t.Fatalf("replacing a read must not drop its identifying inputs: %+v", read)
	}
	if surface.Summary.Overridden != 2 || surface.Summary.Derived != 2 || surface.Summary.Declared != 0 {
		t.Fatalf("summary=%+v, want 2 overridden and 2 derived", surface.Summary)
	}
	if len(surface.Gaps) != 0 || len(surface.Conflicts) != 0 {
		t.Fatalf("a clean replacement must not report gaps or conflicts: %+v %+v", surface.Gaps, surface.Conflicts)
	}
}

// TestDeclaredPriorityIsDeterministic fixes that the added rule does not read
// declaration order or map iteration order into the output.
func TestDeclaredPriorityIsDeterministic(t *testing.T) {
	world := withPatterns(surfaceTestWorld(database.AccessReadWrite, true),
		application.Pattern{ID: "order_entry.order_record", Kind: application.PatternRecord, Data: "sales.order"},
		application.Pattern{ID: "order_entry.recent_orders", Kind: application.PatternBrowse, Data: "sales.order"},
	)
	first, err := json.Marshal(DeriveOperationSurface(world, "order_entry"))
	if err != nil {
		t.Fatalf("marshal first surface: %v", err)
	}
	// Re-declare the same patterns in the opposite authored order: the result
	// must not depend on which declaration was written first.
	reordered := withPatterns(surfaceTestWorld(database.AccessReadWrite, true),
		application.Pattern{ID: "order_entry.recent_orders", Kind: application.PatternBrowse, Data: "sales.order"},
		application.Pattern{ID: "order_entry.order_record", Kind: application.PatternRecord, Data: "sales.order"},
	)
	second, err := json.Marshal(DeriveOperationSurface(reordered, "order_entry"))
	if err != nil {
		t.Fatalf("marshal second surface: %v", err)
	}
	if string(first) != string(second) {
		t.Fatalf("declaration order reached the output:\nfirst=%s\nsecond=%s", first, second)
	}
}

// TestDeclaredCommandWithoutEffectIsOutOfScope fixes the design's refusal: a
// command whose capability declares no effect has no derived write operation,
// and the rule does not add an effect to make a link appear. The declaration is
// still visible as a declared operation on the capability it names, and the gap
// says it replaces nothing.
func TestDeclaredCommandWithoutEffectIsOutOfScope(t *testing.T) {
	world := surfaceTestWorld(database.AccessReadWrite, true)
	world.Semantics[0].Capabilities = []semantic.Capability{{
		ID:     "sales.order.submit",
		Inputs: []semantic.Parameter{{Name: "order", Type: "sales.order"}},
		Output: "sales.order",
	}}
	world = withPatterns(world,
		application.Pattern{ID: "order_entry.submit_order", Kind: application.PatternCommand, Capability: "sales.order.submit"})
	surface := DeriveOperationSurface(world, "order_entry")

	// No derived operation may be replaced: an effect-less command is not a
	// write.
	for _, operation := range surface.Operations {
		if operation.Origin == "overridden" {
			t.Fatalf("a no-effect command must not replace any operation: %+v", operation)
		}
	}
	command, ok := findOperation(surface, "order_entry.submit_order")
	if !ok {
		t.Fatalf("the declared command must be visible as an operation: %+v", surface.Operations)
	}
	if command.Origin != "declared" || command.Kind != "command" ||
		command.Target != "sales.order.submit" || command.Basis != "declared:order_entry.submit_order" {
		t.Fatalf("the declared command must name its business procedure: %+v", command)
	}
	if command.Autonomy != "human-gated" {
		t.Fatalf("an unresolved command effect must be human-gated: %+v", command)
	}
	gap, ok := findGap(surface, "sales.order.submit", "command")
	if !ok {
		t.Fatalf("a no-effect command must be reported as a gap: %+v", surface.Gaps)
	}
	if gap.Reason != "out-of-scope" || gap.Detail == "" {
		t.Fatalf("the gap must say it is out of scope and why: %+v", gap)
	}
	if surface.Summary.Declared != 1 || surface.Summary.Overridden != 0 {
		t.Fatalf("summary=%+v, want one declared command", surface.Summary)
	}
}

// TestDeclaredCommandNamingAnUnknownCapabilityIsReported fixes that a command
// whose capability is not declared is listed and reported, not dropped or
// silently given a write effect.
func TestDeclaredCommandNamingAnUnknownCapabilityIsReported(t *testing.T) {
	world := withPatterns(surfaceTestWorld(database.AccessReadWrite, true),
		application.Pattern{ID: "order_entry.ghost", Kind: application.PatternCommand, Capability: "sales.order.ghost"})
	surface := DeriveOperationSurface(world, "order_entry")

	if command, ok := findOperation(surface, "order_entry.ghost"); !ok || command.Origin != "declared" {
		t.Fatalf("the declared command must be visible: %+v", surface.Operations)
	}
	gap, ok := findGap(surface, "sales.order.ghost", "command")
	if !ok || gap.Reason != "missing-input" {
		t.Fatalf("an undeclared capability must be reported as missing input: %+v", surface.Gaps)
	}
}

// TestDeclaredCommandWithAnOutOfScopeEffectIsReported fixes that a delete
// effect has no standard write operation in this rule, so the declaration is
// reported as out-of-scope instead of being mapped to create or update.
func TestDeclaredCommandWithAnOutOfScopeEffectIsReported(t *testing.T) {
	world := surfaceTestWorld(database.AccessReadWrite, true)
	world.Semantics[0].Capabilities = []semantic.Capability{{
		ID:     "sales.order.purge",
		Output: "sales.order",
		Effect: &semantic.DataEffect{Kind: semantic.DataEffectDelete, Data: "sales.order"},
	}}
	world = withPatterns(world,
		application.Pattern{ID: "order_entry.purge_order", Kind: application.PatternCommand, Capability: "sales.order.purge"})
	surface := DeriveOperationSurface(world, "order_entry")

	for _, operation := range surface.Operations {
		if operation.Origin == "overridden" {
			t.Fatalf("a delete effect must not replace a standard write: %+v", operation)
		}
	}
	gap, ok := findGap(surface, "sales.order", "command")
	if !ok || gap.Reason != "out-of-scope" {
		t.Fatalf("a delete effect must be reported as out of scope: %+v", surface.Gaps)
	}
}

// TestDeclaredCommandWithEffectReplacesTheBoundWrite fixes that a command is
// linked only when the capability declares the effect and is the derived
// operation's binding.
func TestDeclaredCommandWithEffectReplacesTheBoundWrite(t *testing.T) {
	world := surfaceTestWorld(database.AccessReadWrite, true)
	world.Semantics[0].Capabilities = []semantic.Capability{{
		ID:     "sales.order.register",
		Inputs: []semantic.Parameter{{Name: "order", Type: "sales.order"}},
		Output: "sales.order",
		Effect: &semantic.DataEffect{Kind: semantic.DataEffectCreate, Data: "sales.order"},
	}}
	world = withPatterns(world,
		application.Pattern{ID: "order_entry.register_order", Kind: application.PatternCommand, Capability: "sales.order.register"})
	surface := DeriveOperationSurface(world, "order_entry")

	create, ok := findOperation(surface, "order_entry.create.sales.order")
	if !ok {
		t.Fatalf("create must stay in the surface: %+v", surface.Operations)
	}
	if create.Origin != "overridden" || create.OverriddenBy != "order_entry.register_order" {
		t.Fatalf("command must replace create: %+v", create)
	}
	if create.Binding != "sales.order.register" {
		t.Fatalf("the replaced create must keep the declared execution binding: %+v", create)
	}
	if update, _ := findOperation(surface, "order_entry.update.sales.order"); update.Origin != "derived" {
		t.Fatalf("a create command must not replace update: %+v", update)
	}
	if len(surface.Gaps) != 0 || len(surface.Conflicts) != 0 {
		t.Fatalf("a bound replacement must not report gaps or conflicts: %+v %+v", surface.Gaps, surface.Conflicts)
	}
}

// TestDeclaredHeaderDetailReplacesListAndReadOnTheRelationTarget fixes the
// relation read-through: header-detail reads as list and read on the Relation's
// target Data, not on the Relation id.
func TestDeclaredHeaderDetailReplacesListAndReadOnTheRelationTarget(t *testing.T) {
	world := surfaceTestWorld(database.AccessReadWrite, true)
	world.Semantics[0].Data[0].Relations = []semantic.Relation{{
		ID: "sales.order.lines", Target: "sales.order_line",
	}}
	world.Semantics[0].Data = append(world.Semantics[0].Data, semantic.Data{
		ID: "sales.order_line",
		Attributes: []semantic.Attribute{
			{ID: "sales.order_line.order_line_id", Symbol: "orderLineId", TypeRef: "std.identifier"},
		},
		CandidateKeys: []semantic.CandidateKey{{
			ID: "sales.order_line.business_key", Symbol: "businessKey",
			Attributes: []core.CanonicalID{"sales.order_line.order_line_id"},
		}},
	})
	world.Persistence = append(world.Persistence, persistence.Mapping{
		ID: "sales_core.order_line", Database: "sales_core", SemanticData: "sales.order_line",
		Table: "order_lines", PrimaryKey: []core.CanonicalID{"sales.order_line.order_line_id"},
		Columns: []persistence.ColumnMapping{{
			Attribute: "sales.order_line.order_line_id", Column: "order_line_id",
			Storage: persistence.StorageInt64, Nullability: persistence.Required,
		}},
	})
	world = withPatterns(world,
		application.Pattern{ID: "order_entry.order_lines", Kind: application.PatternHeaderDetail, Relation: "sales.order.lines"})
	surface := DeriveOperationSurface(world, "order_entry")

	for _, id := range []string{"order_entry.list.sales.order_line", "order_entry.read.sales.order_line"} {
		operation, ok := findOperation(surface, id)
		if !ok {
			t.Fatalf("relation target %s must be derived: %+v", id, surface.Operations)
		}
		if operation.Origin != "overridden" || operation.OverriddenBy != "order_entry.order_lines" {
			t.Fatalf("%s must be replaced through the relation target: %+v", id, operation)
		}
	}
	// The header-detail declaration names a Relation, not the header Data: the
	// header's own operations are not replaced.
	if list, _ := findOperation(surface, "order_entry.list.sales.order"); list.Origin == "overridden" {
		t.Fatalf("header-detail must not replace the header data's operations: %+v", list)
	}
}

// TestTwoDeclarationsForOneOperationAreAConflict fixes that the rule never
// chooses between two declarations.
func TestTwoDeclarationsForOneOperationAreAConflict(t *testing.T) {
	world := withPatterns(surfaceTestWorld(database.AccessReadWrite, true),
		application.Pattern{ID: "order_entry.recent_orders", Kind: application.PatternBrowse, Data: "sales.order"},
		application.Pattern{ID: "order_entry.all_orders", Kind: application.PatternBrowse, Data: "sales.order"},
	)
	surface := DeriveOperationSurface(world, "order_entry")

	list, _ := findOperation(surface, "order_entry.list.sales.order")
	if list.Origin != "derived" || list.OverriddenBy != "" {
		t.Fatalf("a conflicted declaration must not be applied: %+v", list)
	}
	conflict, ok := findConflict(surface, "sales.order", "list")
	if !ok {
		t.Fatalf("two declarations for one operation must be reported: %+v", surface.Conflicts)
	}
	if conflict.Detail == "" || conflict.Application != "order_entry" {
		t.Fatalf("the conflict must name its application and both declarations: %+v", conflict)
	}
	if surface.Summary.Conflicts != 1 || surface.Summary.Overridden != 0 {
		t.Fatalf("summary=%+v, want 1 conflict and 0 overridden", surface.Summary)
	}
}

// TestDeclaredPatternWithoutDerivedCounterpartIsListedAsDeclared fixes that the
// authored operation is visible and the missing derivation is named.
func TestDeclaredPatternWithoutDerivedCounterpartIsListedAsDeclared(t *testing.T) {
	world := surfaceTestWorld(database.AccessReadWrite, true)
	world.Semantics[0].Data[0].Relations = []semantic.Relation{{
		ID: "sales.order.customer", Target: "customer.customer",
	}}
	// customer.customer is declared as meaning but has no persistence mapping,
	// so no derived read exists for it.
	world.Semantics[0].Data = append(world.Semantics[0].Data, semantic.Data{
		ID: "customer.customer",
		Attributes: []semantic.Attribute{
			{ID: "customer.customer.customer_id", Symbol: "customerId", TypeRef: "std.identifier"},
		},
	})
	world = withPatterns(world,
		application.Pattern{ID: "order_entry.customer_reference", Kind: application.PatternReference, Relation: "sales.order.customer"})
	surface := DeriveOperationSurface(world, "order_entry")

	if len(surface.Conflicts) != 0 {
		t.Fatalf("a declaration without a derived counterpart is not a conflict: %+v", surface.Conflicts)
	}
	customerRead, ok := findOperation(surface, "order_entry.read.customer.customer")
	if !ok {
		t.Fatalf("the authored read-through must be listed: %+v", surface.Operations)
	}
	if customerRead.Origin != "declared" || !strings.HasPrefix(customerRead.Basis, "declared:order_entry.customer_reference") {
		t.Fatalf("a declaration without a derived counterpart must be marked declared: %+v", customerRead)
	}
	if !strings.Contains(customerRead.Basis, "via relation sales.order.customer") {
		t.Fatalf("the relation read-through must stay in the operation's basis: %+v", customerRead)
	}
	if customerRead.Autonomy != "unattended" {
		t.Fatalf("a read-only declaration is unattended: %+v", customerRead)
	}
	gap, ok := findGap(surface, "customer.customer", "read")
	if !ok || gap.Reason != "missing-input" {
		t.Fatalf("the missing derivation must be named as a gap: %+v", surface.Gaps)
	}
	if surface.Summary.Declared != 1 || surface.Summary.Overridden != 0 {
		t.Fatalf("summary=%+v, want one declared operation", surface.Summary)
	}
}

// TestDeclaredRelationWithoutTargetIsReportedNotGuessed fixes that an unresolved
// Relation is a gap, not an operation targeting an invented Data.
func TestDeclaredRelationWithoutTargetIsReportedNotGuessed(t *testing.T) {
	world := withPatterns(surfaceTestWorld(database.AccessReadWrite, true),
		application.Pattern{ID: "order_entry.customer_reference", Kind: application.PatternReference, Relation: "sales.order.customer"})
	surface := DeriveOperationSurface(world, "order_entry")

	if len(surface.Conflicts) != 0 {
		t.Fatalf("an unresolved relation is a gap, not a conflict: %+v", surface.Conflicts)
	}
	gap, ok := findGap(surface, "", "read")
	if !ok || gap.Reason != "missing-input" {
		t.Fatalf("the unresolved relation must be reported: %+v", surface.Gaps)
	}
	if surface.Summary.Declared != 0 {
		t.Fatalf("nothing can be declared when the relation does not resolve: %+v", surface.Summary)
	}
}

// TestDeclaredPatternInteractionEffectsMakeItHumanGated fixes the safe side of
// the autonomy rule: a declaration that attaches hooks or commands may carry
// effects this rule does not read, so it does not stay unattended.
func TestDeclaredPatternInteractionEffectsMakeItHumanGated(t *testing.T) {
	world := withPatterns(surfaceTestWorld(database.AccessReadWrite, true),
		application.Pattern{
			ID: "order_entry.recent_orders", Kind: application.PatternBrowse, Data: "sales.order",
			Interaction: &application.Interaction{
				Hooks: []application.Hook{{Phase: "before-read"}},
			},
		})
	surface := DeriveOperationSurface(world, "order_entry")

	list, _ := findOperation(surface, "order_entry.list.sales.order")
	if list.Origin != "overridden" || list.Autonomy != "human-gated" {
		t.Fatalf("a hook-carrying declaration must be human-gated: %+v", list)
	}
	gap, ok := findGap(surface, "sales.order", "list")
	if !ok || gap.Reason != "out-of-scope" {
		t.Fatalf("the hooks must be reported as unread: %+v", surface.Gaps)
	}
}

// TestDeclaredWriteWithHooksIsHumanGatedAndReported fixes the safe side for a
// write declaration that attaches interaction hooks: this rule does not read
// their effects, so the replaced operation drops to human-gated and the unread
// effects are reported instead of being ignored.
func TestDeclaredWriteWithHooksIsHumanGatedAndReported(t *testing.T) {
	world := surfaceTestWorld(database.AccessReadWrite, true)
	world.Semantics[0].Capabilities = []semantic.Capability{{
		ID:     "sales.order.register",
		Inputs: []semantic.Parameter{{Name: "order", Type: "sales.order"}},
		Output: "sales.order",
		Effect: &semantic.DataEffect{Kind: semantic.DataEffectCreate, Data: "sales.order"},
	}}
	world = withPatterns(world, application.Pattern{
		ID: "order_entry.register_order", Kind: application.PatternCommand, Capability: "sales.order.register",
		Interaction: &application.Interaction{Hooks: []application.Hook{{Phase: "before-create"}}},
	})
	surface := DeriveOperationSurface(world, "order_entry")

	create, _ := findOperation(surface, "order_entry.create.sales.order")
	if create.Origin != "overridden" || create.Autonomy != "human-gated" {
		t.Fatalf("a hook-carrying write declaration must not stay attended: %+v", create)
	}
	gap, ok := findGap(surface, "sales.order", "create")
	if !ok || gap.Reason != "out-of-scope" {
		t.Fatalf("the unread hook effects must be reported: %+v", surface.Gaps)
	}
}

// TestDeclaredCommandBoundToAnotherCapabilityIsAConflict fixes that the rule
// does not silently merge two ways to execute one operation: a command that
// declares the effect but is not the derived operation's binding is reported.
func TestDeclaredCommandBoundToAnotherCapabilityIsAConflict(t *testing.T) {
	world := surfaceTestWorld(database.AccessReadWrite, true)
	world.Semantics[0].Capabilities = []semantic.Capability{
		{
			ID:     "sales.order.register",
			Inputs: []semantic.Parameter{{Name: "order", Type: "sales.order"}},
			Output: "sales.order",
			Effect: &semantic.DataEffect{Kind: semantic.DataEffectCreate, Data: "sales.order"},
		},
		{
			ID:     "sales.order.register_other",
			Inputs: []semantic.Parameter{{Name: "order", Type: "sales.order"}},
			Output: "sales.order",
			Effect: &semantic.DataEffect{Kind: semantic.DataEffectCreate, Data: "sales.order"},
		},
	}
	// Derivation orders bindings by capability id, so the derived create is
	// bound to register; a command naming register_other is a second way.
	world = withPatterns(world,
		application.Pattern{ID: "order_entry.register_other", Kind: application.PatternCommand, Capability: "sales.order.register_other"})
	surface := DeriveOperationSurface(world, "order_entry")

	create, _ := findOperation(surface, "order_entry.create.sales.order")
	if create.Origin == "overridden" {
		t.Fatalf("a second binding must not silently replace the derived one: %+v", create)
	}
	conflict, ok := findConflict(surface, "sales.order", "create")
	if !ok || conflict.Detail == "" {
		t.Fatalf("two ways to execute one create must be reported: %+v", surface.Conflicts)
	}
}

// version and its policy text move together: a reader can tell from the
// fingerprint whether a surface was produced with the priority rule.
func TestSurfaceRuleVersionNamesTheDeclaredPatternPriority(t *testing.T) {
	surface := DeriveOperationSurface(withPatterns(surfaceTestWorld(database.AccessReadWrite, true),
		application.Pattern{ID: "order_entry.recent_orders", Kind: application.PatternBrowse, Data: "sales.order"},
	), "order_entry")
	if surface.Rule.Version != "v3" {
		t.Fatalf("rule version = %q, want v2", surface.Rule.Version)
	}
	if surface.Rule.Fingerprint == "" {
		t.Fatalf("the rule fingerprint must cover the policy text: %+v", surface.Rule)
	}
}

// TestSurfaceWorkspaceReferenceCarriesTheDeclaredPatternLinks reads the shipped
// reference workspace. The declarations there are authored by the workspace, not
// by this test, so the expected links are written from the design rule.
func TestSurfaceWorkspaceReferenceCarriesTheDeclaredPatternLinks(t *testing.T) {
	root := filepath.Join("..", "..", "reference", "workspace")
	if _, err := os.Stat(root); err != nil {
		t.Skipf("reference workspace is not available: %v", err)
	}
	surface, err := SurfaceWorkspace(root, "order_entry")
	if err != nil {
		t.Fatalf("derive reference surface: %v", err)
	}

	// The workspace declares `recent_orders` as browse on sales.order and
	// `order_record` as record on the same data.
	list, _ := findOperation(surface, "order_entry.list.sales.order")
	if list.Origin != "overridden" || list.OverriddenBy != "order_entry.recent_orders" {
		t.Fatalf("reference list must be replaced by the browse declaration: %+v", list)
	}
	read, _ := findOperation(surface, "order_entry.read.sales.order")
	if read.Origin != "overridden" || read.OverriddenBy != "order_entry.order_record" {
		t.Fatalf("reference read must be replaced by the record declaration: %+v", read)
	}

	// `submit_order` names a capability that declares no effect.
	gap, ok := findGap(surface, "sales.order.submit", "command")
	if !ok || gap.Reason != "out-of-scope" {
		t.Fatalf("the reference command without an effect must be out of scope: %+v", surface.Gaps)
	}

	// Two header-detail declarations (`order_lines` and `order_lines_from_day`)
	// name the same relation, so list and read on its target are conflicted and
	// neither declaration is applied.
	for _, kind := range []string{"list", "read"} {
		conflict, ok := findConflict(surface, "sales.order_line", kind)
		if !ok || conflict.Application != "order_entry" {
			t.Fatalf("reference must report the competing header-detail declarations for %s with their application: %+v", kind, surface.Conflicts)
		}
		operation, _ := findOperation(surface, "order_entry."+kind+".sales.order_line")
		if operation.Origin != "derived" || operation.OverriddenBy != "" {
			t.Fatalf("a conflicted %s must stay derived: %+v", kind, operation)
		}
		_ = conflict
	}

	// The reference pattern reads through the relation to customer.customer, for
	// which no derived read exists. The authored operation is listed and the
	// missing derivation is named.
	if customerRead, ok := findOperation(surface, "order_entry.read.customer.customer"); !ok {
		t.Fatalf("the reference read-through declaration must be listed: %+v", surface.Operations)
	} else if customerRead.Origin != "declared" ||
		!strings.HasPrefix(customerRead.Basis, "declared:order_entry.customer_reference") {
		t.Fatalf("a declaration without a derived counterpart must be marked declared: %+v", customerRead)
	}

	// The command whose capability declares no effect is listed as a declared
	// command on that capability; it replaces no derived write.
	command, ok := findOperation(surface, "order_entry.submit_order")
	if !ok || command.Origin != "declared" || command.Kind != "command" ||
		command.Target != "sales.order.submit" || command.Autonomy != "human-gated" {
		t.Fatalf("the reference command without an effect must be a declared command: %+v", command)
	}
}
