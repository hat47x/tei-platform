package etlbatchslice_test

import (
	"strings"
	"testing"

	"tei/internal/semantic"
	"tei/internal/workspace"
	etlbatchslice "tei/tools/reference-etl-batch-slice"
)

// The declared quality gate reuses the Workspace's own `validation ... positive`
// rules. Every expectation below is hand-computed from the fixed input and the
// rules the example Workspace declares; none is generated from the
// implementation's output.
//
// The example Workspace declares, over etl.order_row:
//
//	validation etl.order_row.quantity_positive positive {
//	    attribute etl.order_row.quantity
//	}
//
// so a row whose quantity is positive satisfies the gate, a row whose quantity
// is zero or negative does not, and a row whose quantity cell is empty is
// undecided — the difference between "the rule did not hold" and "the run
// could not tell" (N-01), in validationeval's own words.

// The fixed input's accepted rows all carry positive quantities, so the whole
// run passes the gate and the record carries the per-rule answer.
func TestTheDeclaredPositiveRulesPassTheFixedInput(t *testing.T) {
	dir := t.TempDir()
	response := run(t, etlbatchslice.ReadOptions{}, fixedInput(t), dir)
	if !response.Complete() {
		t.Fatalf("verdict=%s reason=%q, want complete", response.Record.Verdict, response.Record.Reason)
	}
	if len(response.Quality.Rules) != 1 {
		t.Fatalf("rules=%d, want 1 declared positive rule", len(response.Quality.Rules))
	}
	rule := response.Quality.Rules[0]
	if rule.ID != "etl.order_row.quantity_positive" {
		t.Fatalf("rule=%q, want etl.order_row.quantity_positive", rule.ID)
	}
	// The fixed input has seven well-formed rows; the two the Filter excludes
	// (draft, cancelled) are business selections, not data-quality exemptions,
	// and the declared rule speaks about every row of the Data. All seven carry
	// a positive quantity.
	if rule.Satisfied != 7 || rule.NotSatisfied != 0 || rule.Undecided != 0 {
		t.Fatalf("satisfied=%d notSatisfied=%d undecided=%d, want 7/0/0",
			rule.Satisfied, rule.NotSatisfied, rule.Undecided)
	}
	if len(response.Quality.Rows) != 7 {
		t.Fatalf("quality rows=%d, want 7", len(response.Quality.Rows))
	}
	for _, answer := range response.Quality.Rows {
		if !answer.Satisfied {
			t.Fatalf("row %d did not satisfy the gate: %+v", answer.Row, answer)
		}
	}
	if recordRuleCount := len(response.Record.Quality.Rules); recordRuleCount != 1 {
		t.Fatalf("record quality rules=%d, want 1", recordRuleCount)
	}
}

// A zero quantity is a business answer the gate refuses: the run goes partial
// and the row is named. The zero is never silently read as satisfying or as
// absent.
func TestAZeroQuantityRefusesTheDeclaredRule(t *testing.T) {
	input := "order_id\tcustomer\tstatus\tquantity\tunit_price\tcurrency\n" +
		"O-6001\tACME\taccepted\t0\t100.000\tJPY\n"
	response := run(t, etlbatchslice.ReadOptions{}, []byte(input), t.TempDir())
	if response.Complete() {
		t.Fatalf("a zero quantity passed the gate: verdict=%s", response.Record.Verdict)
	}
	if response.Record.Verdict != etlbatchslice.VPartial {
		t.Fatalf("verdict=%s, want partial", response.Record.Verdict)
	}
	if !strings.Contains(response.Record.Reason, "did not satisfy the declared quality rules") {
		t.Fatalf("reason=%q, want the quality refusal", response.Record.Reason)
	}
	var refused bool
	for _, answer := range response.Quality.Rows {
		if answer.Satisfied {
			continue
		}
		refused = true
		if !containsCode(answer.Codes, "quality:etl.order_row.quantity_positive:not-satisfied") {
			t.Fatalf("row %d codes=%v, want the rule's not-satisfied code", answer.Row, answer.Codes)
		}
	}
	if !refused {
		t.Fatalf("no row carries the refusal: %+v", response.Quality.Rows)
	}
}

// An empty quantity cell is refused by the read as an undecided row
// (cell-absent), so the run goes partial with the read's own reason and the
// row is never evaluated a second time by the gate. One problem is reported
// once, by the owner that saw it.
func TestAnAbsentQuantityCellIsUndecided(t *testing.T) {
	input := "order_id\tcustomer\tstatus\tquantity\tunit_price\tcurrency\n" +
		"O-6002\tACME\taccepted\t\t100.000\tJPY\n"
	response := run(t, etlbatchslice.ReadOptions{}, []byte(input), t.TempDir())
	if response.Complete() {
		t.Fatalf("an undecided row passed the gate: verdict=%s", response.Record.Verdict)
	}
	if !strings.Contains(response.Record.Reason, "could not be decided") {
		t.Fatalf("reason=%q, want the undecided reason", response.Record.Reason)
	}
	// The gate evaluated no row: the read already named the row's problem.
	if len(response.Quality.Rows) != 0 {
		t.Fatalf("quality rows=%d, want 0 (the read owns the undecided row)", len(response.Quality.Rows))
	}
}

// A negative quantity refuses the rule like a zero does, but with its own row
// answer: the gate reports rows, not one merged verdict.
func TestANegativeQuantityRefusesTheDeclaredRule(t *testing.T) {
	input := "order_id\tcustomer\tstatus\tquantity\tunit_price\tcurrency\n" +
		"O-6003\tACME\taccepted\t-2\t100.000\tJPY\n"
	response := run(t, etlbatchslice.ReadOptions{}, []byte(input), t.TempDir())
	if response.Complete() {
		t.Fatalf("a negative quantity passed the gate: verdict=%s", response.Record.Verdict)
	}
	found := false
	for _, answer := range response.Quality.Rows {
		if containsCode(answer.Codes, "quality:etl.order_row.quantity_positive:not-satisfied") {
			found = true
		}
	}
	if !found {
		t.Fatalf("no row carries the refusal: %+v", response.Quality.Rows)
	}
}

// A partial read is not evaluated against the gate a second time: the read's
// own partial verdict wins, and the gate's answer stays beside it without
// changing the reason (N-04's discipline, not double-counted).
func TestAPartialReadKeepsTheReadReason(t *testing.T) {
	response := run(t, etlbatchslice.ReadOptions{TruncateAtRow: 2}, fixedInput(t), t.TempDir())
	if response.Complete() {
		t.Fatalf("a partial read completed: verdict=%s", response.Record.Verdict)
	}
	if !strings.Contains(response.Record.Reason, "could not be read to its end") {
		t.Fatalf("reason=%q, want the read reason", response.Record.Reason)
	}
	// The gate still evaluated the rows that were read.
	if len(response.Quality.Rows) != 2 {
		t.Fatalf("quality rows=%d, want 2", len(response.Quality.Rows))
	}
}

// A rule the caller names that the Workspace does not declare is refused before
// any row is evaluated: evaluating fewer rules than declared would quietly
// lower the gate.
func TestAnUnknownQualityRuleIsRefused(t *testing.T) {
	loaded, err := workspace.Load(workspaceRoot)
	if err != nil {
		t.Fatalf("load Workspace: %v", err)
	}
	_, err = etlbatchslice.Quality(
		etlbatchslice.NamespaceSourceOf(loaded.World),
		nil, // a Data that carries no attribute: the rule cannot apply
		[]string{"etl.order_row.quantity_positive"},
		etlbatchslice.Reading{},
	)
	if err == nil {
		t.Fatalf("a rule with no matching attribute was accepted")
	}
	_, err = etlbatchslice.Quality(
		etlbatchslice.NamespaceSourceOf(loaded.World),
		nil,
		[]string{"no.such.rule"},
		etlbatchslice.Reading{},
	)
	if err == nil {
		t.Fatalf("an unknown rule was accepted")
	}
}

// fixtureNamespaces carries two positive rules over two attributes of one Data,
// so the multi-rule counting is pinned without loading a second Workspace.
func fixtureNamespaces() []semantic.Namespace {
	return []semantic.Namespace{{
		ID: "etl",
		Data: []semantic.Data{{
			ID: "etl.order_row",
			Attributes: []semantic.Attribute{
				{ID: "etl.order_row.quantity", Symbol: "quantity"},
				{ID: "etl.order_row.unit_price", Symbol: "unit_price"},
			},
		}},
		Validations: []semantic.Validation{
			{ID: "etl.order_row.quantity_positive", Kind: semantic.ValidationPositive, Attribute: "etl.order_row.quantity"},
			{ID: "etl.order_row.price_positive", Kind: semantic.ValidationPositive, Attribute: "etl.order_row.unit_price"},
		},
	}}
}

// With two declared rules, each rule counts its rows on its own: a row that
// satisfies one rule and refuses the other is one not-satisfied for the refused
// rule and one satisfied for the other, never a merged answer.
func TestTwoRulesCountTheirRowsIndependently(t *testing.T) {
	// quantity is 2 (satisfies) and unit_price is 0 (refuses) on the same row.
	reading := etlbatchslice.Reading{
		Columns: []string{"quantity", "unit_price"},
		Rows: []etlbatchslice.Row{
			{Row: 2, Cells: map[string]etlbatchslice.Cell{
				"quantity":   {Present: true, Raw: "2"},
				"unit_price": {Present: true, Raw: "0"},
			}},
		},
		Completeness: etlbatchslice.VComplete,
	}
	quality, err := etlbatchslice.Quality(
		etlbatchslice.NamespacesSource(fixtureNamespaces()),
		&fixtureNamespaces()[0].Data[0],
		[]string{"etl.order_row.quantity_positive", "etl.order_row.price_positive"},
		reading,
	)
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	if len(quality.Rules) != 2 {
		t.Fatalf("rules=%d, want 2", len(quality.Rules))
	}
	byID := map[string]etlbatchslice.QualityRule{}
	for _, rule := range quality.Rules {
		byID[rule.ID] = rule
	}
	quantity := byID["etl.order_row.quantity_positive"]
	price := byID["etl.order_row.price_positive"]
	if quantity.Satisfied != 1 || quantity.NotSatisfied != 0 {
		t.Fatalf("quantity rule: %+v, want satisfied 1 / notSatisfied 0", quantity)
	}
	if price.NotSatisfied != 1 || price.Satisfied != 0 {
		t.Fatalf("price rule: %+v, want notSatisfied 1 / satisfied 0", price)
	}
	if len(quality.Rows) != 1 || quality.Rows[0].Satisfied {
		t.Fatalf("row answer: %+v, want one unsatisfied row", quality.Rows)
	}
	if !containsCode(quality.Rows[0].Codes, "quality:etl.order_row.price_positive:not-satisfied") {
		t.Fatalf("codes=%v, want only the price refusal", quality.Rows[0].Codes)
	}
}

// A row the read already refused is not evaluated by the gate: the read owns
// the row's problem, and the gate must not double-report it as a rule refusal.
func TestTheGateDoesNotDoubleReportAReadRefusedRow(t *testing.T) {
	// The read rejected row 2 for a type mismatch and dropped it from Rows; the
	// outcome list still names it.
	reading := etlbatchslice.Reading{
		Columns: []string{"quantity"},
		Rows: []etlbatchslice.Row{
			{Row: 3, Cells: map[string]etlbatchslice.Cell{
				"quantity": {Present: true, Raw: "5"},
			}},
		},
		Outcomes: []etlbatchslice.RowOutcome{
			{Row: 2, Status: etlbatchslice.OutcomeRejected, Codes: []string{"type-mismatch:quantity"}},
			{Row: 3, Status: etlbatchslice.OutcomeOK},
		},
		Completeness: etlbatchslice.VComplete,
	}
	quality, err := etlbatchslice.Quality(
		etlbatchslice.NamespacesSource(fixtureNamespaces()),
		&fixtureNamespaces()[0].Data[0],
		[]string{"etl.order_row.quantity_positive"},
		reading,
	)
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	// Only the row that survived the read was evaluated.
	if len(quality.Rows) != 1 || quality.Rows[0].Row != 3 {
		t.Fatalf("quality rows=%+v, want only row 3", quality.Rows)
	}
	if quality.Rules[0].Satisfied != 1 {
		t.Fatalf("satisfied=%d, want 1", quality.Rules[0].Satisfied)
	}
}

func containsCode(codes []string, want string) bool {
	for _, code := range codes {
		if code == want {
			return true
		}
	}
	return false
}

// relationFixtureNamespaces carries one Data with a self-relation and one
// relation-unique rule over its sku attribute, so the relation-scope judgment
// is pinned without loading a second Workspace. The relation's target is the
// Data itself: the read reads the rows of the relation's target, so a rule
// over the same Data's attribute is in scope.
func relationFixtureNamespaces() []semantic.Namespace {
	data := semantic.Data{
		ID: "etl.item",
		Attributes: []semantic.Attribute{
			{ID: "etl.item.sku", Symbol: "sku"},
		},
		Relations: []semantic.Relation{{
			ID:     "etl.item.items",
			Target: "etl.item",
		}},
	}
	return []semantic.Namespace{{
		ID:   "etl",
		Data: []semantic.Data{data},
		Validations: []semantic.Validation{
			{ID: "etl.item.skus_unique", Kind: semantic.ValidationRelationUnique, Relation: "etl.item.items", Attribute: "etl.item.sku"},
		},
	}}
}

func relationFixtureData() *semantic.Data {
	return &relationFixtureNamespaces()[0].Data[0]
}

func relationRuleID() []string {
	return []string{"etl.item.skus_unique"}
}

// Two present keys that differ satisfy the rule: one answer per rule, over
// every observation the read kept.
func TestARelationUniqueRuleSatisfiedByDistinctKeys(t *testing.T) {
	reading := etlbatchslice.Reading{
		Columns:           []string{"sku"},
		Completeness:      etlbatchslice.VComplete,
		ObservedAttribute: "sku",
		KeyObservations: []etlbatchslice.KeyObservation{
			{Row: 2, HasCells: true, Present: true, Value: "A"},
			{Row: 3, HasCells: true, Present: true, Value: "B"},
		},
	}
	result, err := etlbatchslice.QualityRelationRules(
		etlbatchslice.NamespacesSource(relationFixtureNamespaces()),
		relationFixtureData(),
		relationRuleID(),
		reading,
	)
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	if len(result.Rules) != 1 {
		t.Fatalf("rules=%d, want 1", len(result.Rules))
	}
	if result.Rules[0].State != "satisfied" {
		t.Fatalf("state=%q, want satisfied", result.Rules[0].State)
	}
	if result.Rules[0].ObservedKeys != 2 {
		t.Fatalf("observedKeys=%d, want 2", result.Rules[0].ObservedKeys)
	}
	if len(result.Unchecked) != 0 {
		t.Fatalf("unchecked=%v, want none", result.Unchecked)
	}
}

// Two present keys that are equal refuse the rule — including when one of the
// two rows was excluded by the read: the observation was kept before the
// exclusion, so a duplicate the read refused still refuses the relation. This
// is the case the Codex decision named: judging from Rows alone would let the
// same run answer satisfied.
func TestADuplicateTheReadRefusedStillRefusesTheRelation(t *testing.T) {
	reading := etlbatchslice.Reading{
		Columns:           []string{"sku"},
		Completeness:      etlbatchslice.VComplete,
		ObservedAttribute: "sku",
		KeyObservations: []etlbatchslice.KeyObservation{
			{Row: 2, HasCells: true, Present: true, Value: "A"},
			{Row: 3, HasCells: true, Present: true, Value: "A"}, // refused by the read as a duplicate
		},
		Outcomes: []etlbatchslice.RowOutcome{
			{Row: 2, Status: etlbatchslice.OutcomeOK},
			{Row: 3, Status: etlbatchslice.OutcomeRejected, Codes: []string{"duplicate-key-of-row-2"}},
		},
	}
	result, err := etlbatchslice.QualityRelationRules(
		etlbatchslice.NamespacesSource(relationFixtureNamespaces()),
		relationFixtureData(),
		relationRuleID(),
		reading,
	)
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	if result.Rules[0].State != "not-satisfied" {
		t.Fatalf("state=%q, want not-satisfied", result.Rules[0].State)
	}
	if result.Rules[0].ObservedKeys != 2 {
		t.Fatalf("observedKeys=%d, want 2 (the refused row still entered the relation)", result.Rules[0].ObservedKeys)
	}
}

// A partial read cannot vouch for the whole relation: the rule stays undecided
// with the evaluator's own reason, and does not round to satisfied.
func TestAPartialReadLeavesTheRelationUndecided(t *testing.T) {
	reading := etlbatchslice.Reading{
		Columns:           []string{"sku"},
		Completeness:      etlbatchslice.VPartial,
		ObservedAttribute: "sku",
		KeyObservations: []etlbatchslice.KeyObservation{
			{Row: 2, HasCells: true, Present: true, Value: "A"},
		},
	}
	result, err := etlbatchslice.QualityRelationRules(
		etlbatchslice.NamespacesSource(relationFixtureNamespaces()),
		relationFixtureData(),
		relationRuleID(),
		reading,
	)
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	if result.Rules[0].State != "undecided" {
		t.Fatalf("state=%q, want undecided", result.Rules[0].State)
	}
	if result.Rules[0].Undecided != "relation-partially-read" {
		t.Fatalf("undecided=%q, want relation-partially-read", result.Rules[0].Undecided)
	}
}

// Two NULL keys do not decide the rule either way: whether rows without a
// value share a key is not stated by the rule, and the gate does not guess.
func TestTwoNullKeysLeaveTheRelationUndecided(t *testing.T) {
	reading := etlbatchslice.Reading{
		Columns:           []string{"sku"},
		Completeness:      etlbatchslice.VComplete,
		ObservedAttribute: "sku",
		KeyObservations: []etlbatchslice.KeyObservation{
			{Row: 2, HasCells: true, Present: false},
			{Row: 3, HasCells: true, Present: false},
		},
	}
	result, err := etlbatchslice.QualityRelationRules(
		etlbatchslice.NamespacesSource(relationFixtureNamespaces()),
		relationFixtureData(),
		relationRuleID(),
		reading,
	)
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	if result.Rules[0].State != "undecided" {
		t.Fatalf("state=%q, want undecided", result.Rules[0].State)
	}
	if result.Rules[0].Undecided != "relation-key-null" {
		t.Fatalf("undecided=%q, want relation-key-null", result.Rules[0].Undecided)
	}
}

// A row whose cells were never built (field-count mismatch) was not read: its
// key is not-fetched, not null, and the rule stays undecided.
func TestAnUnreadRowLeavesTheRelationUndecided(t *testing.T) {
	reading := etlbatchslice.Reading{
		Columns:           []string{"sku"},
		Completeness:      etlbatchslice.VComplete,
		ObservedAttribute: "sku",
		KeyObservations: []etlbatchslice.KeyObservation{
			{Row: 2, HasCells: true, Present: true, Value: "A"},
			{Row: 3, HasCells: false}, // field-count mismatch: nothing was observed
		},
	}
	result, err := etlbatchslice.QualityRelationRules(
		etlbatchslice.NamespacesSource(relationFixtureNamespaces()),
		relationFixtureData(),
		relationRuleID(),
		reading,
	)
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	if result.Rules[0].State != "undecided" {
		t.Fatalf("state=%q, want undecided", result.Rules[0].State)
	}
	if result.Rules[0].Undecided != "relation-key-not-fetched" {
		t.Fatalf("undecided=%q, want relation-key-not-fetched", result.Rules[0].Undecided)
	}
}

// A rule whose relation does not resolve to the read Data stays unchecked with
// its reason, and is never half-decided from rows that are not the relation's.
func TestARelationThatDoesNotResolveStaysUnchecked(t *testing.T) {
	namespaces := relationFixtureNamespaces()
	// The rule now aims at a relation the Data does not declare.
	namespaces[0].Validations[0].Relation = "etl.item.nowhere"
	reading := etlbatchslice.Reading{
		Columns:           []string{"sku"},
		Completeness:      etlbatchslice.VComplete,
		ObservedAttribute: "sku",
		KeyObservations: []etlbatchslice.KeyObservation{
			{Row: 2, HasCells: true, Present: true, Value: "A"},
		},
	}
	result, err := etlbatchslice.QualityRelationRules(
		etlbatchslice.NamespacesSource(namespaces),
		relationFixtureData(),
		relationRuleID(),
		reading,
	)
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	if len(result.Rules) != 0 {
		t.Fatalf("rules=%d, want 0 (the rule is not half-decided)", len(result.Rules))
	}
	if len(result.Unchecked) != 1 {
		t.Fatalf("unchecked=%v, want the named reason", result.Unchecked)
	}
}
