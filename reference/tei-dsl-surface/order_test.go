package dslsurface

import (
	"path/filepath"
	"testing"
)

// A rule may name an operator or a relation declared later in the same source,
// and in another source read with it. Lowering therefore reads the declarations
// a rule depends on before the rules themselves.
func TestRuleBeforeItsDeclarationsLowersTheSame(t *testing.T) {
	ruleFirst := `namespace sales
rule sales.order_line.quantities_at_most
  sales.order_line.quantity is sales.every_at_most limit: sales.order_line.limit per sales.order.lines

data OrderLine
  attribute quantity std.integer
  attribute limit std.integer

data Order
  attribute orderId std.identifier
  relation lines to sales.order_line many

operator sales.every_at_most
  takes value: number of each row
  takes limit: number
  refutes on some rows
implement sales.every_at_most use tei.number.every-at-most
`
	definitionsFirst := `namespace sales
data OrderLine
  attribute quantity std.integer
  attribute limit std.integer

data Order
  attribute orderId std.identifier
  relation lines to sales.order_line many

operator sales.every_at_most
  takes value: number of each row
  takes limit: number
  refutes on some rows
implement sales.every_at_most use tei.number.every-at-most

rule sales.order_line.quantities_at_most
  sales.order_line.quantity is sales.every_at_most limit: sales.order_line.limit per sales.order.lines
`
	a, err := lowerSource(t, ruleFirst)
	if err != nil {
		t.Fatalf("rule-first: %v", err)
	}
	b, err := lowerSource(t, definitionsFirst)
	if err != nil {
		t.Fatalf("definitions-first: %v", err)
	}
	if canonical(t, a) != canonical(t, b) {
		t.Fatalf("declaration order changed the candidate:\n%s\n%s", canonical(t, a), canonical(t, b))
	}
	rd, _ := a.RuleByID("sales.order_line.quantities_at_most")
	if rd.ScopeRelation != "sales.order.lines" || rd.Target != "sales.order_line" {
		t.Fatalf("rule = %+v", rd)
	}
	if got := a.Implementations["sales.every_at_most"]; got != "tei.number.every-at-most" {
		t.Fatalf("selection = %q", got)
	}
}

// The same declarations split across two sources lower the same as one source,
// whichever file the rule is written in.
func TestCrossSourceRuleAndDefinitionsLowerTheSame(t *testing.T) {
	rulesOnly := `namespace sales
rule sales.order_line.quantities_at_most
  sales.order_line.quantity is sales.every_at_most limit: sales.order_line.limit per sales.order.lines
`
	definitions := `namespace sales
data OrderLine
  attribute quantity std.integer
  attribute limit std.integer

data Order
  attribute orderId std.identifier
  relation lines to sales.order_line many

operator sales.every_at_most
  takes value: number of each row
  takes limit: number
  refutes on some rows
implement sales.every_at_most use tei.number.every-at-most
`
	ruleForms, err := Read([]byte(rulesOnly))
	if err != nil {
		t.Fatalf("read rules: %v", err)
	}
	defForms, err := Read([]byte(definitions))
	if err != nil {
		t.Fatalf("read definitions: %v", err)
	}
	// The rule file is read first, as an alphabetical source order could.
	merged, err := Lower(append(ruleForms, defForms...))
	if err != nil {
		t.Fatalf("merge: %v", err)
	}
	combined, err := lowerSource(t, definitions+"\n"+rulesOnly)
	if err != nil {
		t.Fatalf("combined: %v", err)
	}
	if canonical(t, merged) != canonical(t, combined) {
		t.Fatalf("two sources and one source differ:\n%s\n%s", canonical(t, merged), canonical(t, combined))
	}

	rows := Rows{"sales.order_line": RowSet{Rows: []Row{
		{"sales.order_line.quantity": {Kind: ValueNumber, Number: 3}, "sales.order_line.limit": {Kind: ValueNumber, Number: 10}},
		{"sales.order_line.quantity": {Kind: ValueNumber, Number: 12}, "sales.order_line.limit": {Kind: ValueNumber, Number: 10}},
	}, Coverage: CoverageComplete}}
	got, err := merged.Decide("sales.order_line.quantities_at_most", rows)
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if got.State != StateNotSatisfied {
		t.Fatalf("got = %+v", got)
	}
	_ = filepath.Join
}
