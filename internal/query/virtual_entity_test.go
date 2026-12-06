package query_test

import (
	"encoding/json"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/query"
	"tei/internal/query/analyzer"
)

// The fixture is #2387's own: 顧客C1/C2/C3, 受注O1→C1・O2/O3→C2, 明細
// O1: qty2×300・qty0×999, O2: qty1×400, O3:明細なし.
//
// These tests exercise the REAL DeriveFromAnalysis and VirtualEntities code
// against analyzer operations the TEST authors. They are not evidence that
// SQLGlot parsed any SQL, and not evidence that PostgreSQL returned these rows.
// The expectations are written from #2387's hand-computed middle results, not
// from this implementation's output.

// lineAmountToOrderTotal is the two-level CTE shape of #2387: a line_amount CTE
// over the order lines, then an order_total CTE that sums per order, then the
// root that joins customers.
func twoLevelCTEFixture() query.DerivedIR {
	result := analyzer.Result{
		ProtocolVersion: 1,
		Status:          "ok",
		Query:           core.MustCanonicalID("app.customer_totals"),
		Tables:          []string{"customer", "order", "order_line"},
		Scopes: []analyzer.Scope{
			{ID: "scope:cte:line_amount", Kind: "cte", Name: "line_amount"},
			{ID: "scope:cte:order_total", Kind: "cte", Name: "order_total", ParentID: "scope:root"},
			{ID: "scope:root", Kind: "root"},
		},
		OutputFields: []analyzer.OutputField{
			// line_amount: (order_id, line_no, amount) for the three lines.
			{ID: "out:la:order", ScopeID: "scope:cte:line_amount", Name: "order_id", Expression: "l.order_id", Inputs: []string{"ref:la:order"}},
			{ID: "out:la:line", ScopeID: "scope:cte:line_amount", Name: "line_no", Expression: "l.line_no", Inputs: []string{"ref:la:line"}},
			{ID: "out:la:amount", ScopeID: "scope:cte:line_amount", Name: "amount", Expression: "l.qty * l.unit_price", Inputs: []string{"ref:la:qty", "ref:la:price"}},
			// order_total: (order_id, total), with O3 = 0 through the LEFT JOIN
			// and COALESCE the fixture declares.
			{ID: "out:ot:order", ScopeID: "scope:cte:order_total", Name: "order_id", Expression: "o.order_id", Inputs: []string{"ref:ot:order"}},
			{ID: "out:ot:total", ScopeID: "scope:cte:order_total", Name: "total", Expression: "COALESCE(SUM(line_amount.amount), 0)", Inputs: []string{"ref:ot:amount"}},
			// root: (customer_id, total).
			{ID: "out:root:customer", ScopeID: "scope:root", Name: "customer_id", Expression: "c.customer_id", Inputs: []string{"ref:root:customer"}},
			{ID: "out:root:total", ScopeID: "scope:root", Name: "total", Expression: "order_total.total", Inputs: []string{"ref:root:total"}},
		},
		ColumnRefs: []analyzer.ColumnOccurrence{
			{ID: "ref:la:order", ScopeID: "scope:cte:line_amount", Name: "order_id", Qualifier: "l"},
			{ID: "ref:la:line", ScopeID: "scope:cte:line_amount", Name: "line_no", Qualifier: "l"},
			{ID: "ref:la:qty", ScopeID: "scope:cte:line_amount", Name: "qty", Qualifier: "l"},
			{ID: "ref:la:price", ScopeID: "scope:cte:line_amount", Name: "unit_price", Qualifier: "l"},
			{ID: "ref:ot:order", ScopeID: "scope:cte:order_total", Name: "order_id", Qualifier: "o"},
			{ID: "ref:ot:amount", ScopeID: "scope:cte:order_total", Name: "amount", Qualifier: "line_amount"},
			{ID: "ref:root:customer", ScopeID: "scope:root", Name: "customer_id", Qualifier: "c"},
			{ID: "ref:root:total", ScopeID: "scope:root", Name: "total", Qualifier: "order_total"},
		},
		Operations: []analyzer.Operation{
			{ID: "src-line", Kind: "source", ScopeID: "scope:cte:line_amount", Source: "order_line", Alias: "l"},
			{ID: "cte-line-amount", Kind: "project", ScopeID: "scope:cte:line_amount", Inputs: []string{"src-line"}},
			{ID: "src-order", Kind: "source", ScopeID: "scope:cte:order_total", Source: "order", Alias: "o"},
			{ID: "join-orders", Kind: "join", ScopeID: "scope:cte:order_total", Inputs: []string{"src-order", "cte-line-amount"}, JoinKind: "left"},
			{ID: "agg-order-total", Kind: "aggregate", ScopeID: "scope:cte:order_total", Inputs: []string{"join-orders"}, Expressions: []string{"SUM(line_amount.amount)"}},
			{ID: "src-customer", Kind: "source", ScopeID: "scope:root", Source: "customer", Alias: "c"},
			{ID: "join-customers", Kind: "join", ScopeID: "scope:root", Inputs: []string{"src-customer", "agg-order-total"}, JoinKind: "left"},
		},
		Lowering: "partial",
	}
	q := query.EmbeddedSQL{ID: core.MustCanonicalID("app.customer_totals"), Datasource: core.MustLocalName("sales")}
	return query.DeriveFromAnalysis(q, core.MustCanonicalID("sales_core"), result, nil)
}

// The hand-computed middle results of #2387, kept here so the fixture and the
// documentation do not drift:
//
//	line_amount:  (O1,600) (O1,0) (O2,400)      -- three lines, line_no kept
//	order_total:  O1=600   O2=400   O3=0        -- LEFT JOIN + SUM + COALESCE
//	root:         C1=600   C2=400   C3=0
//
// The virtual entities below do not compute these numbers: they describe the
// column surface each CTE exposes. The numbers are recorded so a reader can
// check that the surface has the columns those numbers need (order_id, amount,
// total). A surface that lacks them cannot explain the fixture.

// Each scope gets its own virtual entity, and the column set is the scope's own
// outputs -- not the union of everything the query touched.
func TestEachScopeGetsOneVirtualEntityWithItsOwnColumns(t *testing.T) {
	ir := twoLevelCTEFixture()
	entities := query.VirtualEntities(ir)
	if len(entities) != 3 {
		t.Fatalf("entities=%d, want one per scope (3): %+v", len(entities), entities)
	}
	byScope := map[string]query.VirtualEntity{}
	for _, entity := range entities {
		byScope[entity.ScopeID] = entity
	}

	// line_amount exposes its three columns and nothing from order_total.
	line, ok := byScope["scope:cte:line_amount"]
	if !ok {
		t.Fatal("the line_amount CTE has no virtual entity")
	}
	if got := columnNames(line); strings.Join(got, ",") != "amount,line_no,order_id" {
		t.Fatalf("line_amount columns=%v, want amount,line_no,order_id", got)
	}
	if line.Kind != "cte" || line.Name != "line_amount" {
		t.Fatalf("line_amount kind=%q name=%q", line.Kind, line.Name)
	}

	// order_total exposes order_id and total.
	total := byScope["scope:cte:order_total"]
	if got := columnNames(total); strings.Join(got, ",") != "order_id,total" {
		t.Fatalf("order_total columns=%v, want order_id,total", got)
	}

	// The root exposes the two selected columns.
	root := byScope["scope:root"]
	if got := columnNames(root); strings.Join(got, ",") != "customer_id,total" {
		t.Fatalf("root columns=%v, want customer_id,total", got)
	}
}

// A virtual entity never claims materialization, row identity, or row order.
// Those three are the claims #2387 forbids projecting from structure alone.
func TestAVirtualEntityClaimsNoMaterializationIdentityOrOrder(t *testing.T) {
	for _, entity := range query.VirtualEntities(twoLevelCTEFixture()) {
		if entity.Materialized {
			t.Errorf("%s claims materialization; a scope is not a temporary table", entity.ScopeID)
		}
		if entity.Identity != query.VirtualIdentityNotAsserted {
			t.Errorf("%s identity=%q, want %q", entity.ScopeID, entity.Identity, query.VirtualIdentityNotAsserted)
		}
		if entity.Order != query.VirtualOrderNotGuaranteed && entity.Order != query.VirtualOrderDeclared {
			t.Errorf("%s order=%q is not one of the two supported values", entity.ScopeID, entity.Order)
		}
		// A CTE/subquery entity must say what it cannot answer.
		if entity.Kind == "cte" || entity.Kind == "subquery" {
			if !containsValue(entity.Unresolved, "materialization-not-observed") {
				t.Errorf("%s does not record that materialization was not observed", entity.ScopeID)
			}
		}
		if !containsValue(entity.Unresolved, "business-identity-not-asserted") {
			t.Errorf("%s does not record that business identity was not asserted", entity.ScopeID)
		}
	}
}

// An opaque scope produces an opaque entity, not an empty one and not an
// invented column set. #2387 QX-03 requires exactly this distinction.
func TestAnOpaqueScopeIsOpaqueRatherThanEmpty(t *testing.T) {
	ir := twoLevelCTEFixture()
	ir.Relational.Nodes = append(ir.Relational.Nodes, query.RelNode{
		ID: "opaque-window", Kind: query.RelOpaque, ScopeID: "scope:cte:order_total",
		Resolution: "unsupported", Expressions: []string{"ROW_NUMBER() OVER (...)"},
	})
	entities := query.VirtualEntities(ir)
	for _, entity := range entities {
		if entity.ScopeID != "scope:cte:order_total" {
			continue
		}
		if entity.State() != query.VirtualColumnOpaque {
			t.Fatalf("opaque scope state=%q, want %q", entity.State(), query.VirtualColumnOpaque)
		}
		if len(entity.Columns) != 0 {
			t.Fatalf("an opaque scope invented %d columns", len(entity.Columns))
		}
		if !containsValue(entity.Unresolved, "opaque-scope: the analysis did not describe this scope's columns") {
			t.Fatalf("the opaque scope does not say why it has no columns: %v", entity.Unresolved)
		}
		return
	}
	t.Fatal("the opaque scope lost its entity entirely")
}

// A scope with a declared sort reports that order; one without reports
// not-guaranteed. The analysis is the only source of this claim.
func TestOrderFollowsTheDeclaredSortOnly(t *testing.T) {
	ir := twoLevelCTEFixture()
	entities := query.VirtualEntities(ir)
	for _, entity := range entities {
		if entity.Order != query.VirtualOrderNotGuaranteed {
			t.Fatalf("%s order=%q before any sort was declared", entity.ScopeID, entity.Order)
		}
	}
	ir.Relational.Nodes = append(ir.Relational.Nodes, query.RelNode{
		ID: "sort-customers", Kind: query.RelSort, ScopeID: "scope:root",
		Inputs: []string{"join-customers"}, Expressions: []string{"customer_id"},
	})
	for _, entity := range query.VirtualEntities(ir) {
		if entity.ScopeID != "scope:root" {
			continue
		}
		if entity.Order != query.VirtualOrderDeclared {
			t.Fatalf("root order=%q after a sort was declared", entity.Order)
		}
		return
	}
	t.Fatal("the root lost its entity")
}

// An entity with no columns is distinguishable from an opaque one.
func TestNoColumnsIsNotEmpty(t *testing.T) {
	ir := query.DerivedIR{
		Query:  core.MustCanonicalID("app.empty"),
		Scopes: []query.QueryScope{{ID: "scope:root", Kind: "root"}},
		Coverage: query.AnalysisCoverage{
			Parse: query.CoverageFull, Resolution: query.CoverageNone, Lowering: query.CoverageNone,
		},
	}
	entities := query.VirtualEntities(ir)
	if len(entities) != 1 {
		t.Fatalf("entities=%d, want 1", len(entities))
	}
	entity := entities[0]
	if entity.ColumnCount != 0 {
		t.Fatalf("columnCount=%d, want 0", entity.ColumnCount)
	}
	if entity.State() != "" {
		t.Fatalf("a scope with no columns reported state %q; empty is not a state",
			entity.State())
	}
	if containsValue(entity.Unresolved, "opaque-scope: the analysis did not describe this scope's columns") {
		t.Fatal("an empty scope was reported as an opaque one")
	}
}

// An analysis that described no scope yields no entity at all, which is
// different from yielding an empty one.
func TestAnAnalysisWithNoScopeYieldsNoEntity(t *testing.T) {
	ir := query.DerivedIR{Query: core.MustCanonicalID("app.unanalyzed")}
	if entities := query.VirtualEntities(ir); entities != nil {
		t.Fatalf("an unanalyzed query produced %d entities", len(entities))
	}
}

// The same revision produces the same entities, in the same order, so two
// readers comparing them are comparing the same observation.
func TestTheSameRevisionProducesTheSameEntities(t *testing.T) {
	first, err := json.Marshal(query.VirtualEntities(twoLevelCTEFixture()))
	if err != nil {
		t.Fatal(err)
	}
	second, err := json.Marshal(query.VirtualEntities(twoLevelCTEFixture()))
	if err != nil {
		t.Fatal(err)
	}
	if string(first) != string(second) {
		t.Fatalf("two readings of the same revision differ:\n%s\n%s", first, second)
	}
}

// A resolved reference is marked resolved and carries its physical source; an
// unresolved one is not silently promoted.
func TestColumnStateFollowsResolution(t *testing.T) {
	ir := twoLevelCTEFixture()
	// Replace one scope's references with one resolved and one name-only, so the
	// expected states are written by the test rather than read from the code.
	ir.Fields = []query.FieldRef{
		{ID: "f:resolved", ScopeID: "scope:root", Name: "customer_id", PhysicalSource: "customer.customer_id", Resolution: "schema-resolved"},
		{ID: "f:unresolved", ScopeID: "scope:root", Name: "total", Resolution: "name-only"},
	}
	ir.OutputFields = nil
	ir.Relational.Nodes = nil

	var root query.VirtualEntity
	for _, entity := range query.VirtualEntities(ir) {
		if entity.ScopeID == "scope:root" {
			root = entity
		}
	}
	states := map[string]string{}
	for _, column := range root.Columns {
		states[column.Name] = column.State
	}
	if states["customer_id"] != query.VirtualColumnResolved {
		t.Errorf("customer_id state=%q, want resolved", states["customer_id"])
	}
	if states["total"] != query.VirtualColumnUnresolved {
		t.Errorf("total state=%q, want unresolved", states["total"])
	}
	if root.Stats.Resolved != 1 || root.Stats.Unresolved != 1 {
		t.Fatalf("stats=%+v, want 1 resolved and 1 unresolved", root.Stats)
	}
}

// Describe renders the surface one line at a time so a reviewer can start at
// the scope rather than at the JSON.
func TestDescribeNamesTheScopeItsColumnsAndItsLimits(t *testing.T) {
	var line query.VirtualEntity
	for _, entity := range query.VirtualEntities(twoLevelCTEFixture()) {
		if entity.ScopeID == "scope:cte:line_amount" {
			line = entity
		}
	}
	text := line.Describe()
	for _, want := range []string{"cte line_amount", "amount", "line_no", "order_id", "order=not-guaranteed", "identity=not-asserted"} {
		if !strings.Contains(text, want) {
			t.Errorf("Describe() lacks %q: %s", want, text)
		}
	}
	if strings.Contains(text, "materialized") {
		t.Errorf("Describe() claims materialization: %s", text)
	}
}

func columnNames(entity query.VirtualEntity) []string {
	names := make([]string, 0, len(entity.Columns))
	for _, column := range entity.Columns {
		names = append(names, column.Name)
	}
	return names
}

func containsValue(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
