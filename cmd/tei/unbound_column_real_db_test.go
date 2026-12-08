package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// QualifyHeaderDetailCoverage has a reason `column %s stores %s, but input %s is
// not bound to it`: the Relation Storage says a column stores a particular source
// attribute, while the binding passes a *different* source attribute into that
// column's Query parameter. The column and the input disagree about which
// attribute they carry.
//
// To make that true while keeping validation quiet, two things have to agree:
//
//   - a second attribute of the same Semantic type as the first, because the
//     acceptance check refuses a binding whose type differs from the Query input
//     (measured: HEADER_DETAIL_BINDING_INPUT_TYPE_MISMATCH when the binding names
//     an attribute of another type);
//   - the Relation Storage still naming the first attribute, so the column and the
//     binding disagree.
//
// The read then still executes, because the Query takes the parameter the binding
// supplies; the disagreement is between the storage declaration and the binding,
// not between the Query and the database.
//
// The expectation is written from that shape: the read is partial for the
// unbound-column reason, and the rows that were read decide the rule's answer.
// Order 1200's two rows share April, so an overlap was read and refutes the rule.

// noOverlapUnboundColumnWorkspace adds an alternate attribute of the same type,
// binds it to the Query input, and leaves the Relation Storage naming the
// original attribute.
func noOverlapUnboundColumnWorkspace(t *testing.T) string {
	t.Helper()
	root := noOverlapWorkspace(t)

	// A second attribute of the same type as order_id, so the binding's type
	// matches the Query input.
	orderPath := filepath.Join(root, "semantic", "sales", "order.tei")
	order, err := os.ReadFile(orderPath)
	if err != nil {
		t.Fatal(err)
	}
	const attribute = "    attribute orderId type sales.order_id\n"
	if strings.Count(string(order), attribute) != 1 {
		t.Fatalf("unexpected Order data: %s", order)
	}
	withAlt := strings.Replace(string(order), attribute,
		attribute+"    attribute altOrderId type sales.order_id\n", 1)
	if err := os.WriteFile(orderPath, []byte(withAlt), 0o644); err != nil {
		t.Fatal(err)
	}

	// The binding passes the alternate attribute into the column the Relation
	// Storage says stores the original one.
	bindingPath := filepath.Join(root, "applications", "order-entry", "realizations", "header-detail", "order-lines.tei")
	binding, err := os.ReadFile(bindingPath)
	if err != nil {
		t.Fatal(err)
	}
	const bound = "    input sales.order.order_id to order_id\n"
	if strings.Count(string(binding), bound) != 1 {
		t.Fatalf("unexpected binding: %s", binding)
	}
	unbound := strings.Replace(string(binding), bound,
		"    input sales.order.alt_order_id to order_id\n", 1)
	if err := os.WriteFile(bindingPath, []byte(unbound), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// TestAColumnWhoseInputComesFromAnotherAttributeIsAPartialRead fixes the
// unbound-column reason on real rows.
func TestAColumnWhoseInputComesFromAnotherAttributeIsAPartialRead(t *testing.T) {
	binary, dsn := noOverlapFixture(t)
	root := noOverlapUnboundColumnWorkspace(t)
	// The mismatch is between the storage declaration and the binding, so it
	// validates: only the read can report it.
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace whose binding passes another attribute did not validate: %s%s",
			validated.stdout, validated.stderr)
	}
	report, got := runRowScopedProductView(t, binary, root, "1200")
	if got.code != 0 || !report.OK || report.Error != nil || report.Result == nil {
		t.Fatalf("CLI failed: code=%d stdout=%s stderr=%s", got.code, got.stdout, got.stderr)
	}
	if strings.Contains(got.stdout, dsn) {
		t.Fatal("the database connection string appeared in the JSON output")
	}
	read := report.Result
	if read.Coverage != "partial" {
		t.Fatalf("coverage=%q, want partial: the column and the binding name different attributes", read.Coverage)
	}
	// The reason names the unbound column, so the test is tied to that reason.
	if !strings.Contains(got.stdout, "is not bound to it") {
		t.Fatalf("the reason does not name the unbound column:\n%s", got.stdout)
	}
	// The read executed, so the rows decide the rule's answer: order 1200's two
	// rows share April, which refutes the no-overlap rule.
	if answer := read.PerRelation[noOverlapRuleID]; answer != "not-satisfied" {
		t.Fatalf("%s=%q, want not-satisfied: the rows were read and their periods share April",
			noOverlapRuleID, answer)
	}
}
