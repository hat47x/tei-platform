// Package solvenum is the read-only reference for the Solver family's
// operation (TA-03) of #4660, the cross-domain toolkit plan. It solves a
// small integer program by exhaustive enumeration of the declared variable
// domains, and classifies the result as feasible, optimal, infeasible or
// unknown.
//
// The package deliberately does not use a solver library. The enumeration is
// exhaustive and small enough to verify by hand: the expected values are
// hand-computed from the fixture, not from this package's output.
//
// The result status is a closed vocabulary (feasible, optimal, infeasible,
// unknown), mirroring the facet catalog's solver-status requirement
// (DSF-13). A run that returned a value is not the same as a proof of
// optimality; the package distinguishes them because the facet catalog
// demands it.
package solvenum

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
)

const (
	InputSchema    = "tei.reference.solver-enumeration-input/v0"
	ExpectedSchema = "tei.reference.solver-enumeration-expected/v0"
	ReportSchema   = "tei.reference.solver-enumeration-report/v0"
)

// ResultStatus is the closed vocabulary for a solver run's result. The facet
// catalog (DSF-13) requires the descriptor to declare which vocabulary it
// carries; this package uses the same set.
const (
	StatusFeasible   = "feasible"
	StatusOptimal    = "optimal"
	StatusInfeasible = "infeasible"
	StatusUnknown    = "unknown"
)

// Variable is one integer variable with a declared domain. The domain is the
// closed set of values the variable may take; the enumeration tries every
// combination.
type Variable struct {
	ID     string `json:"id"`
	Domain []int  `json:"domain"`
}

// Constraint is one declared constraint. The expression is a human-readable
// description of the constraint; the evaluation function is declared
// separately so the checker and the enumeration use the same rule.
type Constraint struct {
	ID          string `json:"id"`
	Description string `json:"description"`
	// Evaluate returns true when the assignment satisfies this constraint.
	// The function is declared in Go, not in the JSON, because the facet
	// catalog carries the constraint's meaning, not its encoding.
	Evaluate func(assign map[string]int) bool `json:"-"`
}

// Objective is the declared objective function. Minimise is the only mode
// this reference supports; maximise is a different solver contract.
type Objective struct {
	Direction string `json:"direction"`
	// Evaluate returns the objective value for one assignment.
	Evaluate func(assign map[string]int) int `json:"-"`
}

// Input is the declaration under judgment.
type Input struct {
	SchemaVersion string       `json:"schemaVersion"`
	Variables     []Variable   `json:"variables"`
	Constraints   []Constraint `json:"-"`
	Objective     Objective    `json:"objective"`
}

// Assignment is one variable assignment with its objective value.
type Assignment struct {
	Variables map[string]int `json:"variables"`
	Objective int            `json:"objective"`
}

// Report is what the enumeration says. The verdict and the assignments are
// always explicit; a missing solution is not a zero.
type Report struct {
	SchemaVersion string       `json:"schemaVersion"`
	Status        string       `json:"status"`
	Assignments   []Assignment `json:"assignments,omitempty"`
	Best          *Assignment  `json:"best,omitempty"`
	TotalCombos   int          `json:"totalCombinations"`
	FeasibleCount int          `json:"feasibleCount"`
}

// Solve enumerates every combination of the declared variable domains,
// checks the constraints, and classifies the result.
func Solve(in Input) Report {
	report := Report{
		SchemaVersion: ReportSchema,
		TotalCombos:   0,
		FeasibleCount: 0,
	}
	var ids []string
	for _, v := range in.Variables {
		ids = append(ids, v.ID)
	}
	sort.Strings(ids)
	domains := map[string][]int{}
	for _, v := range in.Variables {
		domains[v.ID] = v.Domain
	}

	var enumerate func(index int, assign map[string]int)
	var feasible []Assignment
	enumerate = func(index int, assign map[string]int) {
		if index == len(ids) {
			report.TotalCombos++
			allSatisfied := true
			for _, c := range in.Constraints {
				if !c.Evaluate(assign) {
					allSatisfied = false
					break
				}
			}
			if !allSatisfied {
				return
			}
			report.FeasibleCount++
			value := in.Objective.Evaluate(assign)
			feasible = append(feasible, Assignment{
				Variables: copyAssign(assign),
				Objective: value,
			})
			return
		}
		for _, value := range domains[ids[index]] {
			assign[ids[index]] = value
			enumerate(index+1, assign)
			delete(assign, ids[index])
		}
	}
	enumerate(0, map[string]int{})

	if report.FeasibleCount == 0 {
		report.Status = StatusInfeasible
		return report
	}
	sort.SliceStable(feasible, func(i, j int) bool {
		if feasible[i].Objective != feasible[j].Objective {
			return feasible[i].Objective < feasible[j].Objective
		}
		return renderVars(feasible[i].Variables) < renderVars(feasible[j].Variables)
	})
	best := feasible[0]
	bestCopy := Assignment{Variables: copyAssign(best.Variables), Objective: best.Objective}
	report.Assignments = feasible
	report.Best = &bestCopy
	report.Status = StatusOptimal
	return report
}

func copyAssign(assign map[string]int) map[string]int {
	out := make(map[string]int, len(assign))
	for k, v := range assign {
		out[k] = v
	}
	return out
}

func renderVars(assign map[string]int) string {
	keys := make([]string, 0, len(assign))
	for k := range assign {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := ""
	for _, k := range keys {
		out += fmt.Sprintf("%s=%d,", k, assign[k])
	}
	return out
}

// LoadInput reads the JSON envelope. The constraints and the objective are
// declared in Go, not in the JSON, so the envelope only carries the variables.
func LoadInput(path string) (Input, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Input{}, err
	}
	var in Input
	if err := json.Unmarshal(raw, &in); err != nil {
		return Input{}, fmt.Errorf("solvenum: parse input: %w", err)
	}
	if in.SchemaVersion != InputSchema {
		return Input{}, fmt.Errorf("solvenum: unsupported input schema %q; want %q", in.SchemaVersion, InputSchema)
	}
	return in, nil
}
