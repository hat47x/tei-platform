package operations

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/database"
	"tei/internal/database/persistence"
	"tei/internal/ir"
	"tei/internal/semantic"
)

// recipeWorld is a small fixture whose expected composition is written by hand
// below. Each Data exists to exercise one state and one declaration shape:
//
//	sales.order       list/read/create/update derived; browse + record + command
//	                  declared; has a retire gap because an update intent exists
//	                  without a lifecycle.
//	sales.order_line  list/read/create/update derived; header-detail declares it
//	                  through the relation target.
//	customer.customer read-only alias, so no writes; reference declares it
//	                  through the relation target.
//	sales.note        no key at all, so read is a gap while list still derives.
func recipeWorld() ir.World {
	return ir.World{
		Semantics: []semantic.Namespace{{ID: "sales",
			Data: []semantic.Data{
				{ID: "sales.order", Symbol: "Order",
					Attributes:    []semantic.Attribute{{ID: "sales.order.order_id", TypeRef: "std.identifier"}},
					CandidateKeys: []semantic.CandidateKey{{ID: "sales.order.id", Attributes: []core.CanonicalID{"sales.order.order_id"}}},
					Relations: []semantic.Relation{
						{ID: "sales.order.lines", Symbol: "lines", Target: "sales.order_line", Cardinality: semantic.CardinalityMany},
						{ID: "sales.order.customer", Symbol: "customer", Target: "customer.customer", Cardinality: semantic.CardinalityOne},
					}},
				{ID: "sales.order_line", Symbol: "OrderLine",
					Attributes:    []semantic.Attribute{{ID: "sales.order_line.order_line_id", TypeRef: "std.identifier"}},
					CandidateKeys: []semantic.CandidateKey{{ID: "sales.order_line.id", Attributes: []core.CanonicalID{"sales.order_line.order_line_id"}}}},
				{ID: "customer.customer", Symbol: "Customer",
					Attributes:    []semantic.Attribute{{ID: "customer.customer.customer_id", TypeRef: "std.identifier"}},
					CandidateKeys: []semantic.CandidateKey{{ID: "customer.customer.id", Attributes: []core.CanonicalID{"customer.customer.customer_id"}}}},
				{ID: "sales.note", Symbol: "Note"},
			},
			Capabilities: []semantic.Capability{
				{ID: "sales.order.submit", Symbol: "submit",
					Inputs: []semantic.Parameter{{Name: "order", Type: "sales.order"}},
					Effect: &semantic.DataEffect{Kind: semantic.DataEffectUpdate, Data: "sales.order"}},
			}},
		},
		Databases: []database.Database{{ID: "sales_core"}, {ID: "master_data"}},
		Persistence: []persistence.Mapping{
			{ID: "sales_core.order", Database: "sales_core", SemanticData: "sales.order", Table: "order",
				PrimaryKey: []core.CanonicalID{"sales.order.order_id"},
				Columns:    []persistence.ColumnMapping{{Attribute: "sales.order.order_id", Column: "order_id", Storage: persistence.StorageInt64}}},
			{ID: "sales_core.order_line", Database: "sales_core", SemanticData: "sales.order_line", Table: "order_line",
				PrimaryKey: []core.CanonicalID{"sales.order_line.order_line_id"},
				Columns:    []persistence.ColumnMapping{{Attribute: "sales.order_line.order_line_id", Column: "order_line_id", Storage: persistence.StorageInt64}}},
			{ID: "sales_core.note", Database: "sales_core", SemanticData: "sales.note", Table: "note"},
			{ID: "master_data.customer", Database: "master_data", SemanticData: "customer.customer", Table: "customer",
				PrimaryKey: []core.CanonicalID{"customer.customer.customer_id"},
				Columns:    []persistence.ColumnMapping{{Attribute: "customer.customer.customer_id", Column: "customer_id", Storage: persistence.StorageInt64}}},
		},
		Applications: []application.Application{{ID: "order_entry",
			Databases: []application.DatabaseRequirement{
				{Alias: "master", TargetDatabase: "master_data", Access: database.AccessRead},
				{Alias: "sales", TargetDatabase: "sales_core", Access: database.AccessReadWrite},
			},
			Patterns: []application.Pattern{
				{ID: "order_entry.recent_orders", Kind: application.PatternBrowse, Data: "sales.order", Query: "order_entry.recent_orders"},
				{ID: "order_entry.order_record", Kind: application.PatternRecord, Data: "sales.order"},
				{ID: "order_entry.submit_order", Kind: application.PatternCommand, Capability: "sales.order.submit"},
				{ID: "order_entry.customer_reference", Kind: application.PatternReference, Relation: "sales.order.customer", Datasource: "master"},
				{ID: "order_entry.order_lines", Kind: application.PatternHeaderDetail, Relation: "sales.order.lines"},
			}}},
	}
}

func compositionOf(t *testing.T, report StandardRecipeReport, data string) DataComposition {
	t.Helper()
	for _, composition := range report.Compositions {
		if composition.Data == data {
			return composition
		}
	}
	t.Fatalf("composition for %s is missing: %+v", data, report.Compositions)
	return DataComposition{}
}

// The expected values below are written from the fixture's declarations, not
// from a run of the derivation: each row states what the fixture says and what
// the report must therefore show.
func TestStandardRecipesReportEachDataWithItsDerivedKinds(t *testing.T) {
	report := DeriveStandardRecipes(recipeWorld(), "order_entry")
	for data, want := range map[string][]string{
		"customer.customer": {"list", "read"},
		"sales.note":        {"list"},
		"sales.order":       {"list", "read", "create", "update"},
		"sales.order_line":  {"list", "read", "create", "update"},
	} {
		got := compositionOf(t, report, data)
		if !reflect.DeepEqual(got.Operations, want) {
			t.Fatalf("%s operations = %v, want %v", data, got.Operations, want)
		}
		if len(got.OperationIDs) != len(want) {
			t.Fatalf("%s operationIds = %v, want one per kind", data, got.OperationIDs)
		}
	}
	// The report must name the compositions in one stable order.
	var order []string
	for _, composition := range report.Compositions {
		order = append(order, composition.Data)
	}
	want := []string{"customer.customer", "sales.note", "sales.order", "sales.order_line"}
	if !reflect.DeepEqual(order, want) {
		t.Fatalf("composition order = %v, want %v", order, want)
	}
}

// A Data whose list and read both derive is usable; a Data with no key derives a
// list but not a read, so it is partial and its gap names the missing key. A Data
// with no alias and mapping at all derives nothing, which the state vocabulary
// names blocked; the fixture reaches that state by asking for a Data the
// Application does not alias.
func TestStandardRecipesStateFollowsTheDerivedKinds(t *testing.T) {
	report := DeriveStandardRecipes(recipeWorld(), "order_entry")
	for data, want := range map[string]string{
		"sales.order":       CompositionUsable,
		"sales.order_line":  CompositionUsable,
		"customer.customer": CompositionUsable,
		"sales.note":        CompositionPartial,
	} {
		if got := compositionOf(t, report, data).State; got != want {
			t.Fatalf("%s state = %q, want %q", data, got, want)
		}
	}
	note := compositionOf(t, report, "sales.note")
	if note.NextStep == nil || note.NextStep.Kind != "read" || note.NextStep.Reason != "missing-semantics" {
		t.Fatalf("sales.note next step = %+v, want the read gap", note.NextStep)
	}
}

// The state vocabulary is closed and ordered: two kinds are not enough to call a
// Data usable unless they are exactly list and read, and no derived kind at all
// is blocked rather than "empty".
func TestStandardRecipesStateVocabulary(t *testing.T) {
	for _, testCase := range []struct {
		name  string
		kinds []string
		want  string
	}{
		{"nothing derived", nil, CompositionBlocked},
		{"list only", []string{"list"}, CompositionPartial},
		{"list and read", []string{"list", "read"}, CompositionUsable},
		{"read and create without list", []string{"read", "create"}, CompositionPartial},
		{"write kinds only", []string{"create", "update"}, CompositionPartial},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			if got := compositionState(testCase.kinds); got != testCase.want {
				t.Fatalf("compositionState(%v) = %q, want %q", testCase.kinds, got, testCase.want)
			}
		})
	}
}

// The first gap is chosen by operation kind rank, so a Data with several gaps
// answers with the earliest kind and not with whichever gap was reported first.
func TestStandardRecipesNextStepUsesTheKindOrderNotTheReportOrder(t *testing.T) {
	report := DeriveStandardRecipes(recipeWorld(), "order_entry")
	order := compositionOf(t, report, "sales.order")
	var kinds []string
	for _, gap := range order.Gaps {
		kinds = append(kinds, gap.Kind)
	}
	if len(kinds) == 0 {
		t.Fatalf("the fixture declares an update intent without a lifecycle, so a retire gap must exist: %+v", order)
	}
	if order.NextStep == nil || order.NextStep.Kind != "retire" {
		t.Fatalf("sales.order next step = %+v, want the retire gap", order.NextStep)
	}
	// The next step is one of the reported gaps, never a synthesized one.
	found := false
	for _, gap := range order.Gaps {
		if gap == *order.NextStep {
			found = true
		}
	}
	if !found {
		t.Fatalf("next step %+v is not one of the reported gaps %+v", order.NextStep, order.Gaps)
	}
}

// A declared Pattern is reported beside the Data it names, with the subject that
// decided the entry. The derivation is not changed by the declaration.
func TestStandardRecipesReportDeclarationsBesideTheDerivation(t *testing.T) {
	report := DeriveStandardRecipes(recipeWorld(), "order_entry")

	order := compositionOf(t, report, "sales.order")
	var orderDeclarations []string
	for _, declaration := range order.Declarations {
		orderDeclarations = append(orderDeclarations, declaration.Pattern+"="+declaration.Via)
	}
	// Declarations are ordered by pattern kind and then by pattern ID, so two
	// runs over the same declarations answer in one order.
	want := []string{
		"order_entry.recent_orders=" + CompositionViaData,
		"order_entry.submit_order=" + CompositionViaCapability,
		"order_entry.order_record=" + CompositionViaData,
	}
	if !reflect.DeepEqual(orderDeclarations, want) {
		t.Fatalf("sales.order declarations = %v, want %v", orderDeclarations, want)
	}

	customer := compositionOf(t, report, "customer.customer")
	if len(customer.Declarations) != 1 || customer.Declarations[0].Pattern != "order_entry.customer_reference" ||
		customer.Declarations[0].Via != CompositionViaRelation || customer.Declarations[0].Subject != "customer.customer" {
		t.Fatalf("customer declarations = %+v, want the reference read through its relation target", customer.Declarations)
	}

	lines := compositionOf(t, report, "sales.order_line")
	if len(lines.Declarations) != 1 || lines.Declarations[0].Via != CompositionViaRelation ||
		lines.Declarations[0].Subject != "sales.order_line" {
		t.Fatalf("line declarations = %+v, want the header-detail read through its relation target", lines.Declarations)
	}

	// sales.note has no declaration at all. That is reported, not filled.
	if got := compositionOf(t, report, "sales.note"); len(got.Declarations) != 0 {
		t.Fatalf("sales.note declarations = %+v, want none", got.Declarations)
	}
	if report.Summary.Undeclared != 1 || report.Summary.Declared != 3 {
		t.Fatalf("summary declared=%d undeclared=%d, want 3 and 1", report.Summary.Declared, report.Summary.Undeclared)
	}
}

// A command whose capability declares no effect names no Data of this
// derivation. It must stay unnamed rather than be attached by guess, and it must
// be reported as unreached so a designer who declared it gets an answer instead
// of silence.
func TestStandardRecipesDoNotAttachAnEffectlessCommandToAData(t *testing.T) {
	world := recipeWorld()
	world.Semantics[0].Capabilities = append(world.Semantics[0].Capabilities, semantic.Capability{
		ID: "sales.order.quote", Symbol: "quote",
		Inputs: []semantic.Parameter{{Name: "order", Type: "sales.order"}},
		Output: "sales.order",
	})
	world.Applications[0].Patterns = append(world.Applications[0].Patterns, application.Pattern{
		ID: "order_entry.preview_quote", Kind: application.PatternCommand, Capability: "sales.order.quote",
	})
	report := DeriveStandardRecipes(world, "order_entry")
	for _, composition := range report.Compositions {
		for _, declaration := range composition.Declarations {
			if declaration.Pattern == "order_entry.preview_quote" {
				t.Fatalf("an effectless command was attached to %s: %+v", composition.Data, declaration)
			}
		}
	}
	// The absence is explained: the declaration is reported as unreached and the
	// reason names the effectless capability.
	got := unreachedOf(t, report, "order_entry.preview_quote")
	if got.Reason != UnreachedCapabilityNoEffect || got.Subject != "sales.order.quote" || got.Kind != "command" {
		t.Fatalf("preview_quote unreached = %+v, want the effectless-capability reason", got)
	}
}

// unreachedOf returns the one unreached declaration for a pattern, failing when
// it is missing or reported twice.
func unreachedOf(t *testing.T, report StandardRecipeReport, pattern string) UnreachedDeclaration {
	t.Helper()
	var found []UnreachedDeclaration
	for _, declaration := range report.Unreached {
		if declaration.Pattern == pattern {
			found = append(found, declaration)
		}
	}
	if len(found) != 1 {
		t.Fatalf("%s unreached declarations = %+v, want exactly one", pattern, found)
	}
	return found[0]
}

// A declaration that names something this projection cannot place beside a Data
// must be reported with the reason, not dropped. The four reasons below are
// written from the fixture's declarations, one per stop point.
func TestStandardRecipesReportDeclarationsThatReachNoData(t *testing.T) {
	world := recipeWorld()
	// An unresolvable relation: the reference names a relation no Data declares.
	world.Applications[0].Patterns = append(world.Applications[0].Patterns, application.Pattern{
		ID: "order_entry.gone_relation", Kind: application.PatternReference, Relation: "sales.order.gone", Datasource: "master",
	})
	// A browse that names no data at all.
	world.Applications[0].Patterns = append(world.Applications[0].Patterns, application.Pattern{
		ID: "order_entry.no_data", Kind: application.PatternBrowse,
	})
	// A reference whose relation target is a Data with no persistence mapping
	// reachable through this application's aliases. customer.customer has a
	// mapping in recipeWorld, so this uses a Data the fixture declares but never
	// maps.
	world.Semantics[0].Data = append(world.Semantics[0].Data, semantic.Data{
		ID: "sales.orphan", Symbol: "Orphan",
		CandidateKeys: []semantic.CandidateKey{{ID: "sales.orphan.id", Attributes: []core.CanonicalID{"sales.orphan.orphan_id"}}},
	})
	world.Semantics[0].Data[0].Relations = append(world.Semantics[0].Data[0].Relations, semantic.Relation{
		ID: "sales.order.orphan", Symbol: "orphan", Target: "sales.orphan", Cardinality: semantic.CardinalityOne,
	})
	world.Applications[0].Patterns = append(world.Applications[0].Patterns, application.Pattern{
		ID: "order_entry.orphan_reference", Kind: application.PatternReference, Relation: "sales.order.orphan", Datasource: "master",
	})

	report := DeriveStandardRecipes(world, "order_entry")

	if got := unreachedOf(t, report, "order_entry.gone_relation"); got.Reason != UnreachedRelationUnresolved ||
		got.Subject != "sales.order.gone" {
		t.Fatalf("gone_relation = %+v, want %s", got, UnreachedRelationUnresolved)
	}
	if got := unreachedOf(t, report, "order_entry.no_data"); got.Reason != UnreachedMissingDeclaration || got.Subject != "" {
		t.Fatalf("no_data = %+v, want %s with no subject", got, UnreachedMissingDeclaration)
	}
	if got := unreachedOf(t, report, "order_entry.orphan_reference"); got.Reason != UnreachedNoPersistence ||
		got.Subject != "sales.orphan" {
		t.Fatalf("orphan_reference = %+v, want %s on sales.orphan", got, UnreachedNoPersistence)
	}
	if report.Summary.Unreached != len(report.Unreached) || report.Summary.Unreached != 3 {
		t.Fatalf("summary unreached=%d, list=%d, want 3", report.Summary.Unreached, len(report.Unreached))
	}
	// An unplaceable declaration never silently joins a composition.
	for _, composition := range report.Compositions {
		for _, declaration := range composition.Declarations {
			switch declaration.Pattern {
			case "order_entry.gone_relation", "order_entry.no_data", "order_entry.orphan_reference":
				t.Fatalf("%s was placed beside %s: %+v", declaration.Pattern, composition.Data, declaration)
			}
		}
	}
}

// A declaration whose Kind this rule does not read is named with the
// unsupported-kind reason rather than skipped. The fixture uses a Kind the
// projection's rule text does not cover.
func TestStandardRecipesReportAnUnsupportedKind(t *testing.T) {
	world := recipeWorld()
	// A kind outside the five the rule reads. It is declared here to prove the
	// report names it instead of dropping it.
	world.Applications[0].Patterns = append(world.Applications[0].Patterns, application.Pattern{
		ID: "order_entry.unread_kind", Kind: application.PatternKind("dashboard"), Data: "sales.order",
	})
	report := DeriveStandardRecipes(world, "order_entry")
	got := unreachedOf(t, report, "order_entry.unread_kind")
	if got.Reason != UnreachedUnsupportedKind || got.Kind != "dashboard" {
		t.Fatalf("unread_kind = %+v, want %s", got, UnreachedUnsupportedKind)
	}
}

// A report with nothing unplaced states that as an empty list rather than an
// absent field, so a reader never has to tell "none" from "not reported".
func TestStandardRecipesStateAnEmptyUnreachedList(t *testing.T) {
	report := DeriveStandardRecipes(recipeWorld(), "order_entry")
	if report.Unreached == nil {
		t.Fatal("unreached is nil; an empty list must be stated as []")
	}
	if len(report.Unreached) != 0 {
		t.Fatalf("the fixture places every declaration, but unreached = %+v", report.Unreached)
	}
	if report.Summary.Unreached != 0 {
		t.Fatalf("summary unreached = %d, want 0", report.Summary.Unreached)
	}
}

// The report states its authority and is repeatable. A projection that could not
// be re-read identically would let a consumer believe the model moved.
func TestStandardRecipesAreRepeatableAndStateTheirLimits(t *testing.T) {
	first := DeriveStandardRecipes(recipeWorld(), "")
	second := DeriveStandardRecipes(recipeWorld(), "")
	if !reflect.DeepEqual(first, second) {
		t.Fatal("the report is not repeatable")
	}
	if first.Rule.ID != standardRecipeRuleID || first.Rule.Version != standardRecipeRuleVersion ||
		first.Rule.Fingerprint == "" {
		t.Fatalf("rule identity is incomplete: %+v", first.Rule)
	}
	limits := map[string]bool{}
	for _, limit := range first.AuthorityLimits {
		limits[limit] = true
	}
	for _, want := range []string{
		"composition-status-is-not-execution-authority",
		"declared-pattern-is-reported-beside-the-derivation-not-instead-of-it",
		"a-missing-declaration-is-reported-and-never-invented",
	} {
		if !limits[want] {
			t.Fatalf("authority limit %q is missing: %v", want, first.AuthorityLimits)
		}
	}
	if first.Summary.Compositions != 4 || first.Summary.Usable != 3 || first.Summary.Partial != 1 {
		t.Fatalf("summary = %+v", first.Summary)
	}
	if first.Summary.MaxOperations != 4 {
		t.Fatalf("maxOperationsPerData = %d, want 4", first.Summary.MaxOperations)
	}
}

// The application filter selects one Application and leaves the rest out; an
// unknown filter yields no composition rather than every composition.
func TestStandardRecipesApplicationFilter(t *testing.T) {
	report := DeriveStandardRecipes(recipeWorld(), "order_entry")
	if report.Summary.Applications != 1 || len(report.Compositions) != 4 {
		t.Fatalf("filtered report = %+v", report.Summary)
	}
	empty := DeriveStandardRecipes(recipeWorld(), "no_such_application")
	if len(empty.Compositions) != 0 || empty.Summary.Applications != 0 {
		t.Fatalf("an unknown application must yield no composition: %+v", empty.Summary)
	}
}

// The documented reference Workspace is the standing check that the projection
// works on the accepted model and not only on the synthetic fixture.
func TestStandardRecipesWorkspaceReference(t *testing.T) {
	report, err := StandardRecipesWorkspace("../../reference/workspace", "order_entry")
	if err != nil {
		t.Fatal(err)
	}
	if report.WorldFingerprint == "" || report.ModelRevision == "" {
		t.Fatalf("workspace report is not bound to a model revision: %+v", report)
	}
	if len(report.Compositions) == 0 {
		t.Fatal("the reference Workspace derives no composition")
	}
	order := compositionOf(t, report, "sales.order")
	if order.State != CompositionUsable {
		t.Fatalf("sales.order state = %q, want usable", order.State)
	}
	if len(order.Declarations) == 0 {
		t.Fatalf("sales.order declarations = %+v, want the reference patterns", order.Declarations)
	}
}

// The point of the projection is that a small declaration buys a whole
// function. This test fixes that claim on the reference Workspace: one
// persistence mapping added to a COPY of the workspace turns a declaration that
// reached no Data into a usable composition, and the derived operation IDs are
// the ones a caller would use next.
//
// The expectations below are written from the two declaration sets, not from a
// run: before the mapping, customer.customer has no persistence mapping inside
// repair_intake's alias, so its reference reaches no Data; after the mapping,
// list and read derive for that Data.
func TestStandardRecipesOneDeclarationBuysOneFunction(t *testing.T) {
	const reference = "../../reference/workspace"

	before, err := StandardRecipesWorkspace(reference, "repair_intake")
	if err != nil {
		t.Fatal(err)
	}
	if len(before.Compositions) != 0 {
		t.Fatalf("repair_intake composes nothing before the mapping, but the report has %+v", before.Compositions)
	}
	if len(before.Unreached) != 1 || before.Unreached[0].Reason != UnreachedNoPersistence ||
		before.Unreached[0].Pattern != "repair_intake.customer_reference" {
		t.Fatalf("before: unreached = %+v, want the one reference stopped at no-persistence", before.Unreached)
	}

	// Add exactly one declaration: a persistence mapping for the Data the
	// reference already names. Nothing else changes.
	copied := t.TempDir()
	if err := os.CopyFS(copied, os.DirFS(reference)); err != nil {
		t.Fatal(err)
	}
	mapping := filepath.Join(copied, "databases", "master-data", "persistence")
	if err := os.MkdirAll(mapping, 0o755); err != nil {
		t.Fatal(err)
	}
	const customerMapping = `persist master_data.customer {
    database master_data
    semantic customer.customer
    table public.customer

    column customer.customer.customer_id -> customer_id storage int64 required
    column customer.customer.name -> name storage varchar required

    primary-key customer.customer.customer_id
}
`
	if err := os.WriteFile(filepath.Join(mapping, "customer.tei"), []byte(customerMapping), 0o644); err != nil {
		t.Fatal(err)
	}

	after, err := StandardRecipesWorkspace(copied, "repair_intake")
	if err != nil {
		t.Fatal(err)
	}
	if len(after.Unreached) != 0 {
		t.Fatalf("after: unreached = %+v, want every declaration placed", after.Unreached)
	}
	if len(after.Compositions) != 1 {
		t.Fatalf("after: compositions = %+v, want one", after.Compositions)
	}
	composition := after.Compositions[0]
	if composition.Data != "customer.customer" || composition.State != CompositionUsable {
		t.Fatalf("after: composition = %+v, want customer.customer usable", composition)
	}
	// The same declaration that reached no Data now sits beside the composition,
	// read through its relation target.
	if len(composition.Declarations) != 1 ||
		composition.Declarations[0].Pattern != "repair_intake.customer_reference" ||
		composition.Declarations[0].Via != CompositionViaRelation {
		t.Fatalf("after: declarations = %+v", composition.Declarations)
	}
	wantIDs := []string{"repair_intake.list.customer.customer", "repair_intake.read.customer.customer"}
	if !reflect.DeepEqual(composition.OperationIDs, wantIDs) {
		t.Fatalf("after: operationIds = %v, want %v", composition.OperationIDs, wantIDs)
	}
	// The one declaration moved the counts by exactly one composition and two
	// operations; it did not touch any other Data of the Workspace.
	if after.Summary.Compositions != before.Summary.Compositions+1 {
		t.Fatalf("compositions %d -> %d, want exactly one more", before.Summary.Compositions, after.Summary.Compositions)
	}
	if after.Summary.Operations != before.Summary.Operations+2 {
		t.Fatalf("operations %d -> %d, want exactly two more", before.Summary.Operations, after.Summary.Operations)
	}
}

// An unreached declaration is a diagnosis; the next proposal turns it into the
// one declaration that would clear it. The expectations below are written from
// the fixture's declarations: the quote capability has an input and an output on
// sales.order and declares no effect, and customer.customer has no persistence
// mapping while master_data already declares the customer namespace.
func TestStandardRecipesProposeTheNextDeclaration(t *testing.T) {
	world := recipeWorld()
	// A capability that names its Data but declares no effect, and a command that
	// uses it. This is the shape the reference Workspace's submit_order has.
	world.Semantics[0].Capabilities = append(world.Semantics[0].Capabilities, semantic.Capability{
		ID: "sales.order.quote", Symbol: "quote",
		Inputs: []semantic.Parameter{{Name: "order", Type: "sales.order"}},
		Output: "sales.order",
	})
	world.Applications[0].Patterns = append(world.Applications[0].Patterns, application.Pattern{
		ID: "order_entry.preview_quote", Kind: application.PatternCommand, Capability: "sales.order.quote",
	})
	report := DeriveStandardRecipes(world, "order_entry")

	// capability-without-effect: propose an effect on the capability, naming the
	// Data the capability already mentions. The same Data appears as an input
	// and as an output, so it must be named once, not twice.
	effect := unreachedOf(t, report, "order_entry.preview_quote")
	if effect.Next == nil {
		t.Fatalf("preview_quote has no next declaration: %+v", effect)
	}
	if effect.Next.Kind != "effect" || effect.Next.Subject != "sales.order.quote" {
		t.Fatalf("effect proposal = %+v, want an effect on sales.order.quote", effect.Next)
	}
	if !reflect.DeepEqual(effect.Next.Elements, []string{"sales.order"}) {
		t.Fatalf("effect elements = %v, want the one Data the capability mentions, deduplicated", effect.Next.Elements)
	}
	if effect.Next.Where != "sales" {
		t.Fatalf("effect where = %q, want the namespace sales", effect.Next.Where)
	}
	if effect.Next.Detail == "" || effect.Next.Basis == "" {
		t.Fatalf("effect proposal states no detail or basis: %+v", effect.Next)
	}
}

// The proposal never invents an element. A persistence proposal names only a
// Data the declaration already named and a database the Workspace already
// declares; when no database declares the Data's namespace, Where stays empty
// rather than inventing a name.
func TestStandardRecipesNextProposalNamesOnlyExistingElements(t *testing.T) {
	world := recipeWorld()
	// Orphan data: declared, no persistence mapping, and no database claims its
	// namespace, so the projection must not invent a database name.
	world.Semantics[0].Data = append(world.Semantics[0].Data, semantic.Data{
		ID: "unowned.thing", Symbol: "Thing",
		CandidateKeys: []semantic.CandidateKey{{ID: "unowned.thing.id", Attributes: []core.CanonicalID{"unowned.thing.thing_id"}}},
	})
	world.Semantics[0].Data[0].Relations = append(world.Semantics[0].Data[0].Relations, semantic.Relation{
		ID: "sales.order.thing", Symbol: "thing", Target: "unowned.thing", Cardinality: semantic.CardinalityOne,
	})
	world.Applications[0].Patterns = append(world.Applications[0].Patterns, application.Pattern{
		ID: "order_entry.thing_reference", Kind: application.PatternReference, Relation: "sales.order.thing", Datasource: "master",
	})

	report := DeriveStandardRecipes(world, "order_entry")
	proposal := unreachedOf(t, report, "order_entry.thing_reference").Next
	if proposal == nil {
		t.Fatal("thing_reference has no next declaration")
	}
	if proposal.Kind != "persistence" || proposal.Subject != "unowned.thing" {
		t.Fatalf("proposal = %+v, want a persistence mapping for unowned.thing", proposal)
	}
	if proposal.Where != "" {
		t.Fatalf("proposal invented a database %q for a namespace no database declares", proposal.Where)
	}
	// Every element it names is a subject the fixture already declares.
	for _, element := range proposal.Elements {
		if element != "unowned.thing" {
			t.Fatalf("proposal named %q, which the proposal is not entitled to name", element)
		}
	}
}

// A relation proposal cannot invent a target, so it names the relation the
// declaration already used and leaves the target to the author.
func TestStandardRecipesRelationProposalDoesNotInventATarget(t *testing.T) {
	world := recipeWorld()
	world.Applications[0].Patterns = append(world.Applications[0].Patterns, application.Pattern{
		ID: "order_entry.gone_relation", Kind: application.PatternReference, Relation: "sales.order.gone", Datasource: "master",
	})
	report := DeriveStandardRecipes(world, "order_entry")
	proposal := unreachedOf(t, report, "order_entry.gone_relation").Next
	if proposal == nil {
		t.Fatal("gone_relation has no next declaration")
	}
	if proposal.Kind != "relation" || proposal.Subject != "sales.order.gone" {
		t.Fatalf("proposal = %+v, want a relation proposal for sales.order.gone", proposal)
	}
	if len(proposal.Elements) != 0 {
		t.Fatalf("relation proposal named elements %v, but no target exists to name", proposal.Elements)
	}
}

// A declaration that names nothing, or a Kind this rule does not read, gets no
// proposal: there is no single declaration to name until the author decides what
// it is about. The absence is explicit rather than a guessed proposal.
func TestStandardRecipesDoNotProposeForUndecidableDeclarations(t *testing.T) {
	world := recipeWorld()
	world.Applications[0].Patterns = append(world.Applications[0].Patterns,
		application.Pattern{ID: "order_entry.no_data", Kind: application.PatternBrowse},
		application.Pattern{ID: "order_entry.unread_kind", Kind: application.PatternKind("dashboard"), Data: "sales.order"},
	)
	report := DeriveStandardRecipes(world, "order_entry")
	for _, pattern := range []string{"order_entry.no_data", "order_entry.unread_kind"} {
		if proposal := unreachedOf(t, report, pattern).Next; proposal != nil {
			t.Fatalf("%s got the proposal %+v, want none", pattern, proposal)
		}
	}
}

// Applying a proposal must do what the proposal says it does. This closes the
// loop the projection exists for: take the ONE declaration `next` names, write
// it against the subjects `next` named, and check that the unreached declaration
// becomes a usable composition and the report says nothing is left unplaced.
//
// The expectation is derived from the proposal's own words (kind=persistence,
// subject=customer.customer, where=master_data), not from a run of the
// projection: the test writes the mapping and then re-reads the report.
func TestStandardRecipesApplyingTheProposalClearsTheGap(t *testing.T) {
	const reference = "../../reference/workspace"
	copied := t.TempDir()
	if err := os.CopyFS(copied, os.DirFS(reference)); err != nil {
		t.Fatal(err)
	}

	before, err := StandardRecipesWorkspace(copied, "repair_intake")
	if err != nil {
		t.Fatal(err)
	}
	if len(before.Unreached) != 1 || before.Unreached[0].Next == nil {
		t.Fatalf("before: want one unreached declaration with a proposal, got %+v", before.Unreached)
	}
	proposal := before.Unreached[0].Next
	// The test only applies a proposal it can follow mechanically. A proposal
	// that named no subject or no place could not be applied this way, which is
	// itself the property worth pinning.
	if proposal.Kind != "persistence" || proposal.Subject != "customer.customer" || proposal.Where != "master_data" {
		t.Fatalf("proposal = %+v, want persistence/customer.customer/master_data", proposal)
	}

	// Write exactly the declaration the proposal named, in the database it named.
	dir := filepath.Join(copied, "databases", "master-data", "persistence")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	mapping := `persist master_data.customer {
    database master_data
    semantic customer.customer
    table public.customer

    column customer.customer.customer_id -> customer_id storage int64 required
    column customer.customer.name -> name storage varchar required

    primary-key customer.customer.customer_id
}
`
	if err := os.WriteFile(filepath.Join(dir, "customer.tei"), []byte(mapping), 0o644); err != nil {
		t.Fatal(err)
	}

	after, err := StandardRecipesWorkspace(copied, "repair_intake")
	if err != nil {
		t.Fatal(err)
	}
	if len(after.Unreached) != 0 {
		t.Fatalf("after applying the proposal: unreached = %+v, want none", after.Unreached)
	}
	if len(after.Compositions) != 1 {
		t.Fatalf("after applying the proposal: compositions = %+v, want one", after.Compositions)
	}
	composition := after.Compositions[0]
	if composition.Data != "customer.customer" || composition.State != CompositionUsable {
		t.Fatalf("after applying the proposal: composition = %+v", composition)
	}
	if len(composition.Declarations) != 1 ||
		composition.Declarations[0].Pattern != "repair_intake.customer_reference" {
		t.Fatalf("after applying the proposal: declarations = %+v, want the original reference placed", composition.Declarations)
	}
}

// Two Applications that need the SAME missing declaration share one proposal.
// This is the report-level question a designer asks: "how many declarations do I
// have to write?" — not "how many entries are unreached?".
//
// The fixture declares two Applications, each with a reference through a
// relation to a Data that has no persistence mapping reachable through its
// alias. Since both name the same Data in the same database, one persistence
// mapping would clear both.
func TestStandardRecipesGroupTheSameDeclarationAcrossApplications(t *testing.T) {
	world := recipeWorld()
	// A Data the fixture declares but never maps, so a reference to it reaches
	// no composition. Both Applications name it through the SAME relation, so
	// both need the same persistence mapping.
	world.Semantics[0].Data = append(world.Semantics[0].Data, semantic.Data{
		ID: "shared.thing", Symbol: "Thing",
		CandidateKeys: []semantic.CandidateKey{{ID: "shared.thing.id", Attributes: []core.CanonicalID{"shared.thing.thing_id"}}},
	})
	world.Semantics[0].Data[0].Relations = append(world.Semantics[0].Data[0].Relations, semantic.Relation{
		ID: "sales.order.thing", Symbol: "thing", Target: "shared.thing", Cardinality: semantic.CardinalityOne,
	})
	world.Applications[0].Patterns = append(world.Applications[0].Patterns, application.Pattern{
		ID: "order_entry.thing_reference", Kind: application.PatternReference, Relation: "sales.order.thing", Datasource: "master",
	})
	// A second Application reaching the same unowned Data through the same
	// database alias, with its own reference pattern.
	world.Applications = append(world.Applications, application.Application{
		ID: "claims",
		Databases: []application.DatabaseRequirement{
			{Alias: "master", TargetDatabase: "master_data", Access: database.AccessRead},
		},
		Patterns: []application.Pattern{
			{ID: "claims.thing_reference", Kind: application.PatternReference,
				Relation: "sales.order.thing", Datasource: "master"},
		},
	})
	report := DeriveStandardRecipes(world, "")

	// Two entries, because two declarations are unreached...
	if len(report.Unreached) != 2 {
		t.Fatalf("unreached = %+v, want the two references", report.Unreached)
	}
	// ...but ONE proposal, because both name one declaration.
	if len(report.Proposals) != 1 {
		t.Fatalf("proposals = %+v, want one shared declaration", report.Proposals)
	}
	proposal := report.Proposals[0]
	if proposal.Kind != "persistence" || proposal.Subject != "shared.thing" {
		t.Fatalf("proposal = %+v, want persistence on shared.thing", proposal)
	}
	if !reflect.DeepEqual(proposal.Clears, []string{
		"claims/claims.thing_reference",
		"order_entry/order_entry.thing_reference",
	}) {
		t.Fatalf("clears = %v, want both references, sorted", proposal.Clears)
	}
	if !reflect.DeepEqual(proposal.Applications, []string{"claims", "order_entry"}) {
		t.Fatalf("applications = %v, want both, deduplicated", proposal.Applications)
	}
	if report.Summary.Proposals != 1 || report.Summary.Unreached != 2 {
		t.Fatalf("summary = %+v, want 2 unreached but 1 proposal", report.Summary)
	}
}
func TestStandardRecipesDoNotMergeProposalsThatNameDifferentPlaces(t *testing.T) {
	// The grouping key is kind+subject+where. This test builds two entries whose
	// proposals have the SAME kind and subject but DIFFERENT where, and asserts
	// they stay separate: a mapping in one database does not clear a declaration
	// that needs the mapping in another.
	//
	// It exercises groupProposals directly because the derivation picks one
	// database per Data, so two places for one subject cannot both come out of a
	// single Application.
	unreached := []UnreachedDeclaration{
		{Application: "a", Pattern: "a.ref", Kind: "reference", Subject: "shared.thing", Reason: UnreachedNoPersistence,
			Next: &NextDeclaration{Kind: "persistence", Subject: "shared.thing", Where: "db_one", Detail: "d"}},
		{Application: "b", Pattern: "b.ref", Kind: "reference", Subject: "shared.thing", Reason: UnreachedNoPersistence,
			Next: &NextDeclaration{Kind: "persistence", Subject: "shared.thing", Where: "db_two", Detail: "d"}},
	}
	proposals := groupProposals(unreached, "")
	if len(proposals) != 2 {
		t.Fatalf("proposals = %+v, want two: different places are different declarations", proposals)
	}
	if proposals[0].Where == proposals[1].Where {
		t.Fatalf("proposals = %+v, want distinct places", proposals)
	}
	// Same kind+subject+where merges.
	merged := groupProposals([]UnreachedDeclaration{
		{Application: "a", Pattern: "a.ref", Kind: "reference", Subject: "s", Reason: UnreachedNoPersistence,
			Next: &NextDeclaration{Kind: "persistence", Subject: "s", Where: "db", Detail: "d"}},
		{Application: "b", Pattern: "b.ref", Kind: "reference", Subject: "s", Reason: UnreachedNoPersistence,
			Next: &NextDeclaration{Kind: "persistence", Subject: "s", Where: "db", Detail: "d"}},
	}, "")
	if len(merged) != 1 {
		t.Fatalf("proposals = %+v, want one merged declaration", merged)
	}
	if !reflect.DeepEqual(merged[0].Applications, []string{"a", "b"}) {
		t.Fatalf("applications = %v", merged[0].Applications)
	}
	if !reflect.DeepEqual(merged[0].Clears, []string{"a/a.ref", "b/b.ref"}) {
		t.Fatalf("clears = %v", merged[0].Clears)
	}
}
func TestStandardRecipesProposalsAreRankedByCoverageNotBusinessPriority(t *testing.T) {
	// The ranking is a fact about the declarations: how many unreached entries
	// each declaration reaches, in how many Applications. It is NOT a business
	// priority, which is the Owner's judgement.
	//
	// The fixture: a Data two Applications name but nobody maps, plus the
	// effectless command. That gives three unreached entries and two proposals:
	// the shared persistence mapping reaches two entries in two Applications,
	// the effect reaches one.
	world := recipeWorld()
	world.Semantics[0].Data = append(world.Semantics[0].Data, semantic.Data{
		ID: "shared.thing", Symbol: "Thing",
		CandidateKeys: []semantic.CandidateKey{{ID: "shared.thing.id", Attributes: []core.CanonicalID{"shared.thing.thing_id"}}},
	})
	world.Semantics[0].Data[0].Relations = append(world.Semantics[0].Data[0].Relations, semantic.Relation{
		ID: "sales.order.thing", Symbol: "thing", Target: "shared.thing", Cardinality: semantic.CardinalityOne,
	})
	world.Applications[0].Patterns = append(world.Applications[0].Patterns, application.Pattern{
		ID: "order_entry.thing_reference", Kind: application.PatternReference, Relation: "sales.order.thing", Datasource: "master",
	})
	world.Applications = append(world.Applications, application.Application{
		ID: "claims",
		Databases: []application.DatabaseRequirement{
			{Alias: "master", TargetDatabase: "master_data", Access: database.AccessRead},
		},
		Patterns: []application.Pattern{
			{ID: "claims.thing_reference", Kind: application.PatternReference,
				Relation: "sales.order.thing", Datasource: "master"},
		},
	})
	// A second, narrower proposal: an effectless capability plus the command
	// that uses it. It reaches ONE entry, so coverage order must put the shared
	// mapping ahead of it whatever the kinds sort as.
	world.Semantics[0].Capabilities = append(world.Semantics[0].Capabilities, semantic.Capability{
		ID: "sales.order.quote", Symbol: "quote",
		Inputs: []semantic.Parameter{{Name: "order", Type: "sales.order"}},
		Output: "sales.order",
	})
	world.Applications[0].Patterns = append(world.Applications[0].Patterns, application.Pattern{
		ID: "order_entry.preview_quote", Kind: application.PatternCommand, Capability: "sales.order.quote",
	})
	// No filter: the ranking compares across Applications, so both must be in.
	report := DeriveStandardRecipes(world, "")
	if len(report.Proposals) != 2 {
		t.Fatalf("proposals = %+v, want two", report.Proposals)
	}
	// Coverage order puts the wider declaration first, whatever its kind sorts as.
	if report.Proposals[0].Subject != "shared.thing" || report.Proposals[0].Kind != "persistence" {
		t.Fatalf("rank 1 = %+v, want the shared persistence mapping", report.Proposals[0])
	}
	if report.Proposals[0].Rank != 1 || report.Proposals[1].Rank != 2 {
		t.Fatalf("ranks = %d and %d, want 1 and 2", report.Proposals[0].Rank, report.Proposals[1].Rank)
	}
	if len(report.Proposals[0].Clears) != 2 || len(report.Proposals[1].Clears) != 1 {
		t.Fatalf("coverage = %+v, want 2 clears then 1", report.Proposals)
	}
	// The basis names the counts, so a reader can see the order is coverage and
	// not a judgement.
	if report.Proposals[0].Basis == "" || report.Proposals[1].Basis == "" {
		t.Fatalf("basis missing: %+v", report.Proposals)
	}
	// The repeatability check now runs on the ranked list.
	second := DeriveStandardRecipes(world, "")
	if !reflect.DeepEqual(report.Proposals, second.Proposals) {
		t.Fatal("proposal list is not repeatable")
	}
}

// Ties in coverage fall back to kind/subject/where, so the order stays stable
// when two declarations reach the same number of entries.
func TestStandardRecipesProposalRankTieBreaksAreStable(t *testing.T) {
	// Two proposals of the same coverage must stay in a stable order. The
	// fixture builds two effectless commands, each with its own capability: both
	// proposals reach exactly one entry, so the tie is broken by kind and
	// subject, never by map iteration.
	world := recipeWorld()
	world.Semantics[0].Capabilities = append(world.Semantics[0].Capabilities,
		semantic.Capability{ID: "sales.order.quote", Symbol: "quote",
			Inputs: []semantic.Parameter{{Name: "order", Type: "sales.order"}},
			Output: "sales.order"},
		semantic.Capability{ID: "sales.order.archive", Symbol: "archive",
			Inputs: []semantic.Parameter{{Name: "order", Type: "sales.order"}},
			Output: "sales.order"},
	)
	world.Applications[0].Patterns = append(world.Applications[0].Patterns,
		application.Pattern{ID: "order_entry.preview_quote", Kind: application.PatternCommand, Capability: "sales.order.quote"},
		application.Pattern{ID: "order_entry.archive_order", Kind: application.PatternCommand, Capability: "sales.order.archive"},
	)
	report := DeriveStandardRecipes(world, "order_entry")
	if len(report.Proposals) != 2 {
		t.Fatalf("proposals = %+v, want two tied proposals", report.Proposals)
	}
	for i := 1; i < len(report.Proposals); i++ {
		left, right := report.Proposals[i-1], report.Proposals[i]
		if len(left.Clears) < len(right.Clears) {
			t.Fatalf("coverage order broken: %+v before %+v", left, right)
		}
		if len(left.Clears) == len(right.Clears) && left.Subject > right.Subject {
			t.Fatalf("tie not broken by subject: %+v", report.Proposals)
		}
		if left.Rank >= right.Rank {
			t.Fatalf("ranks are not ascending: %d then %d", left.Rank, right.Rank)
		}
	}
}

// A report with nothing unreached states an empty proposal list, not a missing
// field, so "no work left" is a stated answer.
func TestStandardRecipesStateAnEmptyProposalList(t *testing.T) {
	report := DeriveStandardRecipes(recipeWorld(), "order_entry")
	if report.Proposals == nil {
		t.Fatal("proposals is nil; an empty list must be stated as []")
	}
	if len(report.Unreached) == 0 && len(report.Proposals) != 0 {
		t.Fatalf("no unreached declarations but %d proposals", len(report.Proposals))
	}
}

// A filtered report ranks within the filter. The same declaration that is rank
// 1 workspace-wide with two clears is rank 1 with ONE clear in a report
// filtered to a single application, and its basis must say so: a reader who
// takes the filtered rank for a workspace-wide one would overstate the
// declaration's reach.
func TestStandardRecipesRankBasisStatesTheReportScope(t *testing.T) {
	world := recipeWorld()
	world.Semantics[0].Data = append(world.Semantics[0].Data, semantic.Data{
		ID: "shared.thing", Symbol: "Thing",
		CandidateKeys: []semantic.CandidateKey{{ID: "shared.thing.id", Attributes: []core.CanonicalID{"shared.thing.thing_id"}}},
	})
	world.Semantics[0].Data[0].Relations = append(world.Semantics[0].Data[0].Relations, semantic.Relation{
		ID: "sales.order.thing", Symbol: "thing", Target: "shared.thing", Cardinality: semantic.CardinalityOne,
	})
	world.Applications[0].Patterns = append(world.Applications[0].Patterns, application.Pattern{
		ID: "order_entry.thing_reference", Kind: application.PatternReference, Relation: "sales.order.thing", Datasource: "master",
	})
	world.Applications = append(world.Applications, application.Application{
		ID: "claims",
		Databases: []application.DatabaseRequirement{
			{Alias: "master", TargetDatabase: "master_data", Access: database.AccessRead},
		},
		Patterns: []application.Pattern{
			{ID: "claims.thing_reference", Kind: application.PatternReference,
				Relation: "sales.order.thing", Datasource: "master"},
		},
	})

	wide := DeriveStandardRecipes(world, "")
	if wide.Summary.Proposals != 1 {
		t.Fatalf("proposals = %+v, want one shared mapping", wide.Proposals)
	}
	if wide.Proposals[0].Basis == "" || !strings.Contains(wide.Proposals[0].Basis,
		"The counts cover every application in this Workspace") {
		t.Fatalf("wide basis = %q, want the workspace-wide scope", wide.Proposals[0].Basis)
	}

	narrow := DeriveStandardRecipes(world, "order_entry")
	if narrow.Summary.Proposals != 1 {
		t.Fatalf("proposals = %+v, want one", narrow.Proposals)
	}
	if !strings.Contains(narrow.Proposals[0].Basis, "cover application order_entry only") {
		t.Fatalf("narrow basis = %q, want the filter scope", narrow.Proposals[0].Basis)
	}
	// The filtered counts are smaller, and the basis says the reach may be
	// larger outside the filter.
	if strings.Contains(narrow.Proposals[0].Basis, "in 2 application(s)") {
		t.Fatalf("a filtered report must not claim the workspace-wide reach: %q", narrow.Proposals[0].Basis)
	}
}

// TestStandardRecipesReportReplacementsBesideTheDerivation fixes that the
// composition reads the operation surface's declared-pattern priority: the
// declaration that replaced a derived operation is named beside the operation,
// and the derived operation stays listed. The expected lists are written from
// recipeWorld's declarations, not from a run.
func TestStandardRecipesReportReplacementsBesideTheDerivation(t *testing.T) {
	report := DeriveStandardRecipes(recipeWorld(), "order_entry")

	want := map[string][]CompositionReplacement{
		"sales.order": {
			{Kind: "list", Pattern: "order_entry.recent_orders"},
			{Kind: "read", Pattern: "order_entry.order_record"},
			{Kind: "update", Pattern: "order_entry.submit_order"},
		},
		"sales.order_line": {
			{Kind: "list", Pattern: "order_entry.order_lines"},
			{Kind: "read", Pattern: "order_entry.order_lines"},
		},
		"customer.customer": {
			{Kind: "read", Pattern: "order_entry.customer_reference"},
		},
	}
	for data, replacements := range want {
		composition := compositionOf(t, report, data)
		if !reflect.DeepEqual(composition.Replacements, replacements) {
			t.Fatalf("%s replacements = %+v, want %+v", data, composition.Replacements, replacements)
		}
		if len(composition.Conflicts) != 0 {
			t.Fatalf("%s conflicts = %+v, want none", data, composition.Conflicts)
		}
	}
	if got := len(compositionOf(t, report, "sales.note").Replacements); got != 0 {
		t.Fatalf("sales.note has %d replacements, want none", got)
	}

	// A replacement does not remove the derived operation: the composition still
	// lists the kinds and their operation IDs.
	order := compositionOf(t, report, "sales.order")
	if !reflect.DeepEqual(order.Operations, []string{"list", "read", "create", "update"}) {
		t.Fatalf("sales.order operations = %v, want the derived kinds to stay", order.Operations)
	}
	if len(order.OperationIDs) != len(order.Operations) {
		t.Fatalf("sales.order operationIds = %v", order.OperationIDs)
	}

	if report.Summary.Replacements != 6 || report.Summary.Conflicts != 0 {
		t.Fatalf("summary replacements=%d conflicts=%d, want 6 and 0",
			report.Summary.Replacements, report.Summary.Conflicts)
	}
}

// TestStandardRecipesReportConflictsAndDoNotChoose fixes that two declarations
// competing for one operation are copied into the composition as conflicts:
// neither is applied, the derived operations stay, and the report states the
// conflict instead of picking a declaration.
func TestStandardRecipesReportConflictsAndDoNotChoose(t *testing.T) {
	world := recipeWorld()
	world.Applications[0].Patterns = append(world.Applications[0].Patterns, application.Pattern{
		ID: "order_entry.order_lines_from_day", Kind: application.PatternHeaderDetail,
		Relation: "sales.order.lines",
	})
	report := DeriveStandardRecipes(world, "order_entry")

	lines := compositionOf(t, report, "sales.order_line")
	var kinds []string
	for _, conflict := range lines.Conflicts {
		kinds = append(kinds, conflict.Kind)
		if !strings.Contains(conflict.Detail, "order_entry.order_lines") ||
			!strings.Contains(conflict.Detail, "order_entry.order_lines_from_day") {
			t.Fatalf("conflict must name both declarations: %+v", conflict)
		}
	}
	if !reflect.DeepEqual(kinds, []string{"list", "read"}) {
		t.Fatalf("sales.order_line conflicts = %v, want list and read", kinds)
	}
	if len(lines.Replacements) != 0 {
		t.Fatalf("conflicted declarations must not be applied: %+v", lines.Replacements)
	}
	if !reflect.DeepEqual(lines.Operations, []string{"list", "read", "create", "update"}) {
		t.Fatalf("conflicted declarations must not remove derived operations: %v", lines.Operations)
	}

	// The other composition keeps its replacements; only the shared target is
	// conflicted.
	order := compositionOf(t, report, "sales.order")
	if len(order.Replacements) != 3 {
		t.Fatalf("sales.order replacements = %+v, want the three declared replacements", order.Replacements)
	}
	if report.Summary.Conflicts != 2 {
		t.Fatalf("summary conflicts = %d, want 2", report.Summary.Conflicts)
	}
}
