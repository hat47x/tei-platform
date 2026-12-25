package dslsurface

import (
	"strings"
	"testing"
)

// A declared operator contract and its implementation are separate
// declarations. The same implementation can be selected by a differently
// named operator, and the rule's answer must follow the implementation.
func TestSelectionMapsACustomOperatorToAGenericImplementation(t *testing.T) {
	src := `namespace sales
data OrderLine
  attribute quantity std.integer
  attribute limit std.integer
data Order
  attribute orderId std.identifier
  relation lines to sales.order_line many
operator sales.amount_limit
  takes value: number of each row
  takes limit: number
  refutes on some rows
implement sales.amount_limit use tei.number.every-at-most
rule sales.order_line.amount_at_most
  sales.order_line.quantity is sales.amount_limit limit: sales.order_line.limit per sales.order.lines
`
	w, err := lowerSource(t, src)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	rows := Rows{"sales.order_line": RowSet{Rows: []Row{
		{"sales.order_line.quantity": {Kind: ValueNumber, Number: 3}, "sales.order_line.limit": {Kind: ValueNumber, Number: 10}},
		{"sales.order_line.quantity": {Kind: ValueNumber, Number: 12}, "sales.order_line.limit": {Kind: ValueNumber, Number: 10}},
	}, Coverage: CoverageComplete}}
	got, err := w.Decide("sales.order_line.amount_at_most", rows)
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if got.State != StateNotSatisfied || got.Reason != "counterexample-in-rows" {
		t.Fatalf("got = %+v", got)
	}
	if w.Implementations["sales.amount_limit"] != "tei.number.every-at-most" {
		t.Fatalf("selection = %q", w.Implementations["sales.amount_limit"])
	}
}

// A declaration without a selected implementation cannot be asked, even when
// an implementation with the same name exists: a contract is not execution
// authority.
func TestUnselectedOperatorIsRefusedEvenIfAnImplementationSharesItsName(t *testing.T) {
	src := `namespace sales
data OrderLine
  attribute quantity std.integer
operator tei.number.every_at_most
  takes value: number of each row
  takes limit: number
rule sales.order_line.amount_at_most
  sales.order_line.quantity is tei.number.every_at_most limit: sales.order_line.quantity
`
	w, err := lowerSource(t, src)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	rows := Rows{"sales.order_line": RowSet{Rows: []Row{{"sales.order_line.quantity": {Kind: ValueNumber, Number: 3}}}, Coverage: CoverageComplete}}
	_, err = w.Decide("sales.order_line.amount_at_most", rows)
	ds, ok := err.(*Diagnostics)
	if !ok || ds.Items[0].Code != "E_NO_IMPLEMENTATION" || !strings.Contains(ds.Items[0].Message, "no selected implementation") {
		t.Fatalf("err = %v", err)
	}
}

func TestSelectionToAnUnprovidedImplementationIsRefused(t *testing.T) {
	src := `namespace sales
data OrderLine
  attribute quantity std.integer
operator sales.op
  takes value: number
implement sales.op use sales.missing_impl
rule sales.order_line.quantity_check
  sales.order_line.quantity is sales.op
`
	w, err := lowerSource(t, src)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	rows := Rows{"sales.order_line": RowSet{Rows: []Row{{"sales.order_line.quantity": {Kind: ValueNumber, Number: 3}}}, Coverage: CoverageComplete}}
	_, err = w.Decide("sales.order_line.quantity_check", rows)
	ds, ok := err.(*Diagnostics)
	if !ok || ds.Items[0].Code != "E_NO_IMPLEMENTATION" || !strings.Contains(ds.Items[0].Message, "sales.missing_impl") {
		t.Fatalf("err = %v", err)
	}
}

func TestSelectionMustNameADeclaredOperator(t *testing.T) {
	src := `namespace sales
data OrderLine
  attribute quantity std.integer
implement sales.unknown use tei.number.every-at-most
`
	_, err := lowerSource(t, src)
	ds, ok := err.(*Diagnostics)
	if !ok || ds.Items[0].Code != "E_IMPLEMENT_OPERATOR" {
		t.Fatalf("err = %v", err)
	}
}

func TestDuplicateSelectionIsRefused(t *testing.T) {
	src := `namespace sales
operator sales.op
  takes value: number
implement sales.op use sales.a
implement sales.op use sales.b
`
	_, err := lowerSource(t, src)
	ds, ok := err.(*Diagnostics)
	if !ok || ds.Items[0].Code != "E_DUPLICATE_IMPLEMENTATION" {
		t.Fatalf("err = %v", err)
	}
}

func TestShellShowsImplementations(t *testing.T) {
	w, err := lowerSource(t, `namespace sales
operator sales.selected
  takes value: number
implement sales.selected use tei.number.non-negative
operator sales.unselected
  takes value: number
`)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	var out strings.Builder
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if _, err := sh.Execute(":show implementations"); err != nil {
		t.Fatalf("show implementations: %v", err)
	}
	got := out.String()
	if !strings.Contains(got, "implement sales.selected use tei.number.non-negative") {
		t.Fatalf("selection missing:\n%s", got)
	}
	if !strings.Contains(got, "operator sales.unselected unselected") {
		t.Fatalf("unselected line missing:\n%s", got)
	}
}
