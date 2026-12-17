package dslsurface

import (
	"strings"
	"testing"
)

func TestLowerBoundHintAgreesWithReferenceDecision(t *testing.T) {
	const id = "demo.item.qty_at_least"
	e := ExplainSource([]byte(oneSidedNumberSource))
	if len(e.Diagnostics) != 0 {
		t.Fatalf("diagnostics: %+v", e.Diagnostics)
	}
	found := false
	for _, rule := range e.Rules {
		if rule.ID != id {
			continue
		}
		found = true
		if rule.Comparison != "demo.item.qty >= demo.item.floor" {
			t.Fatalf("lower-bound comparison = %q", rule.Comparison)
		}
	}
	if !found {
		t.Fatal("lower-bound rule is missing")
	}
	for _, tc := range []struct {
		qty  float64
		want string
	}{{4, StateNotSatisfied}, {5, StateSatisfied}, {6, StateSatisfied}} {
		if got := decideOneSided(t, id, tc.qty, 5); got.State != tc.want {
			t.Errorf("qty %g, floor 5: got %s, want %s", tc.qty, got.State, tc.want)
		}
	}
}

func TestExplainScalarComparisonIsOnlyAPresentValueHint(t *testing.T) {
	source := string(fixtureBytes(t, "integration.demo.dsl"))
	for _, tc := range []struct{ name, implementation, want string }{
		{"upper bound", "tei.number.at-most", "demo.ticket.qty <= demo.ticket.cap"},
		{"mismatched at-least signature", "tei.number.at-least", ""},
		{"unknown implementation with familiar suffix", "custom.number.at-most", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			text := strings.Replace(source, "use tei.number.at-most", "use "+tc.implementation, 1)
			e := ExplainSource([]byte(text))
			if len(e.Diagnostics) != 0 {
				t.Fatalf("diagnostics: %+v", e.Diagnostics)
			}
			found := false
			for _, rule := range e.Rules {
				want := ""
				if rule.ID == "demo.ticket.qty_at_most" {
					found = true
					want = tc.want
				}
				if rule.Comparison != want {
					t.Errorf("%s: comparison %q, want %q", rule.ID, rule.Comparison, want)
				}
			}
			if !found {
				t.Fatal("comparison rule is missing")
			}
			if tc.want != "" && !strings.Contains(e.Markdown(), "`"+tc.want+"` (comparison of present values only)") {
				t.Fatal("Markdown omitted the comparison or its boundary")
			}
		})
	}
}
