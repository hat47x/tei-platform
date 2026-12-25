package targetgen

import (
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/semantic"
)

// `tei target -rule` takes Rule IDs. A caller that mistypes one gets
// "not declared"; the refusal must name the Rules the Workspace does declare,
// because the ID cannot be derived from the value that was typed.
//
// The expectations are written from the Resources this test builds.
func TestAnUndeclaredRuleNamesWhatTheWorkspaceDeclares(t *testing.T) {
	resources := Resources{rules: map[core.CanonicalID]semantic.Validation{}}
	for _, id := range []core.CanonicalID{
		"sales.order_line.unit_price_positive",
		"sales.order_line.quantity_positive",
	} {
		resources.rules[id] = semantic.Validation{ID: id}
	}

	const requested = "sales.order_line.qty_positive"
	_, _, _, err := resources.Select(Options{Rules: []string{requested}})
	if err == nil {
		t.Fatal("a Rule the Workspace does not declare was selected")
	}
	message := err.Error()
	if !strings.Contains(message, requested) {
		t.Fatalf("the refusal does not name the Rule that was asked for: %s", message)
	}
	// The declared Rules are the alternatives, sorted.
	for _, declared := range []string{
		"sales.order_line.quantity_positive",
		"sales.order_line.unit_price_positive",
	} {
		if !strings.Contains(message, declared) {
			t.Fatalf("the refusal does not name the declared Rule %s: %s", declared, message)
		}
	}
	if strings.Index(message, "quantity_positive") > strings.Index(message, "unit_price_positive") {
		t.Fatalf("the refusal lists the Rules out of order: %s", message)
	}
	// The mistyped ID appears once (as the request), not as a candidate.
	if strings.Count(message, requested) != 1 {
		t.Fatalf("the refusal repeats the requested ID as if it were a candidate: %s", message)
	}
}

// A Workspace that declares no Rule cannot offer alternatives, so the refusal
// says that instead of printing an empty list.
func TestAWorkspaceWithNoRuleSaysSo(t *testing.T) {
	resources := Resources{rules: map[core.CanonicalID]semantic.Validation{}}
	_, _, _, err := resources.Select(Options{Rules: []string{"sales.order_line.quantity_positive"}})
	if err == nil {
		t.Fatal("a Workspace with no Rule selected one")
	}
	if !strings.Contains(err.Error(), "declares no Rule") {
		t.Fatalf("the refusal does not say the Workspace declares no Rule: %v", err)
	}
}
