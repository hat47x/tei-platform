package solvenum

import (
	"encoding/json"
	"testing"
)

// TA-03a: x, y ∈ {0,1,2,3}, constraint x + 2y ≥ 4, objective min(x+y).
// The optimal solution is x=0, y=2, objective=2 (hand-computed).
func ta03aInput() Input {
	return Input{
		SchemaVersion: InputSchema,
		Variables: []Variable{
			{ID: "x", Domain: []int{0, 1, 2, 3}},
			{ID: "y", Domain: []int{0, 1, 2, 3}},
		},
		Constraints: []Constraint{
			{ID: "c1", Description: "x + 2y >= 4",
				Evaluate: func(a map[string]int) bool { return a["x"]+2*a["y"] >= 4 }},
		},
		Objective: Objective{Direction: "minimise",
			Evaluate: func(a map[string]int) int { return a["x"] + a["y"] }},
	}
}

func TestOptimalSolutionMatchesTheHandComputation(t *testing.T) {
	report := Solve(ta03aInput())
	if report.Status != StatusOptimal {
		t.Fatalf("status = %q, want optimal", report.Status)
	}
	if report.TotalCombos != 16 {
		t.Fatalf("totalCombinations = %d, want 16 (4 x 4)", report.TotalCombos)
	}
	// Hand-computed feasible assignments:
	// x=0: y>=2 → y=2(2), y=3(3) — objectives 2, 3
	// x=1: y>=2 → y=2(3), y=3(4) — objectives 3, 4
	// x=2: y>=1 → y=1(3), y=2(4), y=3(5) — objectives 3, 4, 5
	// x=3: y>=1 → y=1(4), y=2(5), y=3(6) — objectives 4, 5, 6
	// feasible count = 10
	if report.FeasibleCount != 10 {
		t.Fatalf("feasibleCount = %d, want 10 (hand-computed)", report.FeasibleCount)
	}
	if report.Best == nil {
		t.Fatal("best is nil; the report must carry the optimal assignment")
	}
	if report.Best.Variables["x"] != 0 || report.Best.Variables["y"] != 2 {
		t.Fatalf("best = x=%d y=%d, want x=0 y=2 (hand-computed optimal)",
			report.Best.Variables["x"], report.Best.Variables["y"])
	}
	if report.Best.Objective != 2 {
		t.Fatalf("best objective = %d, want 2", report.Best.Objective)
	}
}

// The review's counterexample: the same input with a contradictory constraint
// is infeasible, not zero-feasible. A run that returned "0 feasible" would be
// confused with "0 is the optimal value".
func TestContradictoryConstraintsAreInfeasibleNotZero(t *testing.T) {
	in := ta03aInput()
	in.Constraints = append(in.Constraints,
		Constraint{ID: "c2", Description: "x >= 2",
			Evaluate: func(a map[string]int) bool { return a["x"] >= 2 }},
		Constraint{ID: "c3", Description: "x <= 1",
			Evaluate: func(a map[string]int) bool { return a["x"] <= 1 }},
	)
	report := Solve(in)
	if report.Status != StatusInfeasible {
		t.Fatalf("status = %q, want infeasible", report.Status)
	}
	if report.FeasibleCount != 0 {
		t.Fatalf("feasibleCount = %d, want 0", report.FeasibleCount)
	}
	if report.Best != nil {
		t.Fatalf("best = %+v; an infeasible problem has no best assignment", report.Best)
	}
}

// A single-variable program exercises the boundary: one variable, one
// constraint, the optimal assignment is the smallest feasible value.
func TestSingleVariableProgram(t *testing.T) {
	in := Input{
		SchemaVersion: InputSchema,
		Variables: []Variable{
			{ID: "z", Domain: []int{3, 1, 4, 1, 5}},
		},
		Objective: Objective{Direction: "minimise",
			Evaluate: func(a map[string]int) int { return a["z"] }},
	}
	report := Solve(in)
	if report.Status != StatusOptimal {
		t.Fatalf("status = %q, want optimal", report.Status)
	}
	if report.TotalCombos != 5 {
		t.Fatalf("totalCombinations = %d, want 5", report.TotalCombos)
	}
	if report.FeasibleCount != 5 {
		t.Fatalf("feasibleCount = %d, want 5 (no constraints)", report.FeasibleCount)
	}
	if report.Best == nil || report.Best.Variables["z"] != 1 {
		t.Fatalf("best = %+v, want z=1 (the smallest value in the declared domain)", report.Best)
	}
}

// The report is deterministic: the same input produces the same bytes.
func TestTheSameInputProducesTheSameBytes(t *testing.T) {
	first, err := json.Marshal(Solve(ta03aInput()))
	if err != nil {
		t.Fatal(err)
	}
	second, err := json.Marshal(Solve(ta03aInput()))
	if err != nil {
		t.Fatal(err)
	}
	if string(first) != string(second) {
		t.Fatalf("the same input produced different bytes:\n%s\n%s", first, second)
	}
}
