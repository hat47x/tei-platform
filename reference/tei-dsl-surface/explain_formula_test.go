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

// The three spellings must produce the same visible comparison and execution
// observations, but the generated rule must still point to its macro call.
func TestScalarComparisonAcrossSpellings(t *testing.T) {
	const prefix = `namespace demo
data Item
  attribute qty std.decimal
  attribute floor std.decimal
operator demo.at_least
  takes value: number
  takes floor: number
implement demo.at_least use tei.number.at-least
`
	const id = "demo.item.qty_at_least"
	const comparison = "demo.item.qty >= demo.item.floor"
	var digest string
	for i, tc := range []struct {
		name, body string
		line       int
		macro      bool
	}{
		{"indented", "rule " + id + "\n  demo.item.qty is demo.at_least floor: demo.item.floor\n", 9, false},
		{"parenthesized", "(rule " + id + " (attribute demo.item.qty) (is demo.at_least) (input floor demo.item.floor))\n", 9, false},
		{"macro", "macro bound\n  params id\n  template\n    rule $id\n      demo.item.qty is demo.at_least floor: demo.item.floor\nbound " + id + "\n", 14, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := prefix + tc.body
			e := ExplainSource([]byte(source))
			if len(e.Diagnostics) != 0 || len(e.Rules) != 1 {
				t.Fatalf("expected one rule, got %+v; diagnostics: %v", e.Rules, e.Diagnostics)
			}
			rule := e.Rules[0]
			if rule.ID != id || rule.Line != tc.line || rule.Comparison != comparison {
				t.Fatalf("unexpected explained rule: %+v", rule)
			}
			if tc.macro {
				if len(e.Expansions) != 1 || e.Expansions[0].Line != tc.line {
					t.Fatalf("expected macro call provenance at line %d: %+v", tc.line, e.Expansions)
				}
			} else if len(e.Expansions) != 0 {
				t.Fatalf("unexpected macro provenance: %+v", e.Expansions)
			}
			if !strings.Contains(e.Markdown(), "`"+comparison+"` (comparison of present values only)") {
				t.Fatal("Markdown omitted the comparison or its boundary")
			}
			if i == 0 {
				digest = e.Digest
			}
			if e.Digest == "" || e.Digest != digest {
				t.Fatalf("meaning digest %q, expected %q", e.Digest, digest)
			}
			w, err := lowerSource(t, source)
			if err != nil {
				t.Fatal(err)
			}
			for _, example := range []struct {
				qty  float64
				want string
			}{{4, StateNotSatisfied}, {5, StateSatisfied}, {6, StateSatisfied}} {
				rows := Rows{"demo.item": {Coverage: CoverageComplete, Rows: []Row{{
					"demo.item.qty":   {Kind: ValueNumber, Number: example.qty},
					"demo.item.floor": {Kind: ValueNumber, Number: 5},
				}}}}
				got, err := w.Decide(id, rows)
				if err != nil || got.State != example.want {
					t.Errorf("qty %g, floor 5: got %+v, err=%v, want %s", example.qty, got, err, example.want)
				}
			}
		})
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
