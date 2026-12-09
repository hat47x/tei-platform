package doefullfactorial

import (
	"encoding/json"
	"testing"
)

// TA-04a: 2 factors × 2 levels × 2 replicates = 4 conditions, 8 runs.
// The hand-computed full factorial has 4 conditions; the 8 runs are the
// 4 conditions × 2 replicates. The run order is randomized with the seed.
func ta04aInput() Input {
	return Input{
		SchemaVersion: InputSchema,
		Factors: []Factor{
			{ID: "temperature", Levels: []string{"low", "high"}},
			{ID: "pressure", Levels: []string{"normal", "elevated"}},
		},
		Replicates: 2,
		Seed:       42,
	}
}

func TestFullFactorialHasFourConditionsAndEightRuns(t *testing.T) {
	report := Generate(ta04aInput())
	if report.Conditions != 4 {
		t.Fatalf("conditions = %d, want 4 (2 × 2)", report.Conditions)
	}
	if report.TotalRuns != 8 {
		t.Fatalf("totalRuns = %d, want 8 (4 conditions × 2 replicates)", report.TotalRuns)
	}
	if report.Seed != 42 {
		t.Fatalf("seed = %d, want 42", report.Seed)
	}
	if len(report.Factors) != 2 {
		t.Fatalf("factors = %v, want 2 factors", report.Factors)
	}
}

// The 4 conditions are the full cross-product: (low, normal), (low, elevated),
// (high, normal), (high, elevated). Each condition appears exactly 2 times
// (once per replicate).
func TestEveryConditionAppearsOncePerReplicate(t *testing.T) {
	report := Generate(ta04aInput())
	seen := map[string]int{}
	for _, run := range report.Runs {
		key := run.Condition["temperature"] + "|" + run.Condition["pressure"]
		seen[key]++
	}
	want := map[string]int{
		"low|normal":    2,
		"low|elevated":  2,
		"high|normal":   2,
		"high|elevated": 2,
	}
	for cond, count := range want {
		if seen[cond] != count {
			t.Errorf("condition %q appears %d times, want %d", cond, seen[cond], count)
		}
	}
}

// The run order is randomized: the same seed produces the same order, and a
// different seed produces a different order. The randomization is recorded
// (the run order is explicit in the output), so a reader can verify it.
func TestRandomizedRunOrderIsDeterministicPerSeed(t *testing.T) {
	first := Generate(ta04aInput())
	second := Generate(ta04aInput())
	if len(first.Runs) != len(second.Runs) {
		t.Fatalf("run count differs between seeds")
	}
	for i := range first.Runs {
		if first.Runs[i].RunOrder != second.Runs[i].RunOrder {
			t.Fatalf("run %d: runOrder %d vs %d; the same seed must produce the same order",
				i, first.Runs[i].RunOrder, second.Runs[i].RunOrder)
		}
	}

	// A different seed produces a different order (unless by coincidence).
	different := ta04aInput()
	different.Seed = 999
	third := Generate(different)
	anyDifferent := false
	for i := range first.Runs {
		if first.Runs[i].RunOrder != third.Runs[i].RunOrder {
			anyDifferent = true
			break
		}
	}
	if !anyDifferent {
		t.Fatal("different seeds produced the same run order; the randomization is not working")
	}
}

// The report is deterministic: the same input produces the same bytes.
func TestTheSameInputProducesTheSameBytes(t *testing.T) {
	first, err := json.Marshal(Generate(ta04aInput()))
	if err != nil {
		t.Fatal(err)
	}
	second, err := json.Marshal(Generate(ta04aInput()))
	if err != nil {
		t.Fatal(err)
	}
	if string(first) != string(second) {
		t.Fatalf("the same input produced different bytes:\n%s\n%s", first, second)
	}
}
