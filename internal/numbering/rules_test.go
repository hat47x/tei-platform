package numbering_test

import (
	"context"
	"testing"
	"time"

	"tei/internal/core"
	"tei/internal/numbering"
)

func sharedRuleRows() []map[core.CanonicalID]string {
	return []map[core.CanonicalID]string{
		{"seq.rule.rule": "order", "seq.rule.counter": "41", "seq.rule.digits": "5", "seq.rule.reset": "never", "seq.rule.gaps": "allowed", "seq.rule.prefix": "ORD-"},
		{"seq.rule.rule": "invoice", "seq.rule.counter": "7", "seq.rule.digits": "3", "seq.rule.reset": "never", "seq.rule.gaps": "allowed", "seq.rule.prefix": "INV-"},
	}
}

// TestResolveRulesBindsTheNamedRule checks that one Data with two rules binds the
// requested rule only, so a wrong rule name cannot issue another rule's number.
func TestResolveRulesBindsTheNamedRule(t *testing.T) {
	rules, err := numbering.ResolveRules(ruleWorld(true), "seq.rule", sharedRuleRows())
	if err != nil {
		t.Fatal(err)
	}
	contract, state, err := rules.BindRule("order")
	if err != nil {
		t.Fatal(err)
	}
	if contract.Digits != 5 || contract.Prefix != "ORD-" || state.Current != 41 {
		t.Fatalf("contract=%+v state=%+v", contract, state)
	}
	invoice, invoiceState, err := rules.BindRule("invoice")
	if err != nil {
		t.Fatal(err)
	}
	if invoice.Digits != 3 || invoice.Prefix != "INV-" || invoiceState.Current != 7 {
		t.Fatalf("contract=%+v state=%+v", invoice, invoiceState)
	}
}

// TestBindRuleRefusesAMissingRule checks that a rule with no row is reported.
func TestBindRuleRefusesAMissingRule(t *testing.T) {
	rules, err := numbering.ResolveRules(ruleWorld(true), "seq.rule", sharedRuleRows())
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := rules.BindRule("payment"); err == nil {
		t.Fatal("a rule with no row was accepted")
	}
}

// TestBindRuleRefusesTwoRowsForOneRule checks that one rule cannot hold two
// counters, because then the caller cannot tell which counter to issue from.
func TestBindRuleRefusesTwoRowsForOneRule(t *testing.T) {
	rows := sharedRuleRows()
	rows = append(rows, map[core.CanonicalID]string{"seq.rule.rule": "order", "seq.rule.counter": "99", "seq.rule.digits": "5", "seq.rule.reset": "never", "seq.rule.gaps": "allowed"})
	rules, err := numbering.ResolveRules(ruleWorld(true), "seq.rule", rows)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := rules.BindRule("order"); err == nil {
		t.Fatal("two rows for one rule were accepted")
	}
}

// TestIssueRuleIssuesFromTheNamedRule checks the joined path: resolve, bind, and
// issue through one call, from the named rule's counter only.
func TestIssueRuleIssuesFromTheNamedRule(t *testing.T) {
	rules, err := numbering.ResolveRules(ruleWorld(true), "seq.rule", sharedRuleRows())
	if err != nil {
		t.Fatal(err)
	}
	store := numbering.NewMemoryCounterStore()
	ctx := context.Background()
	if err := store.Save(ctx, "order", 0, numbering.State{Current: 41}); err != nil {
		t.Fatal(err)
	}
	number, err := rules.IssueRule(ctx, store, "order", time.Date(2026, 11, 24, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if number != "ORD-00042" {
		t.Fatalf("number=%q", number)
	}
	invoice, _, err := store.Load(ctx, "invoice")
	if err != nil {
		t.Fatal(err)
	}
	if invoice.Current != 0 {
		t.Fatalf("another rule moved: %+v", invoice)
	}
}
