package conformance

import (
	"reflect"
	"strings"
	"testing"
)

// The adapter may retain its previous output and reuse its backing storage.
// Its next invocation must not rewrite the kit's earlier observation.
type snapshotProbeAdapter struct {
	generate func([]byte) (Output, error)
}

func (snapshotProbeAdapter) ID() string { return "snapshot-probe" }

func (a snapshotProbeAdapter) Generate(design []byte) (Output, error) {
	return a.generate(design)
}

func (snapshotProbeAdapter) Execute(design []byte, output Output, _ Examples) ([]ExampleAnswers, error) {
	design[0] = 'X'
	output.Files[0].Content[0] = 'X'
	output.Files[0].Path = "other.go"
	output.Diagnostics[0].Code = "OTHER"
	output.Symbols[0].Element = "other"
	return []ExampleAnswers{{Name: "one", Answers: map[string]string{"rule": "satisfied"}}}, nil
}

func (snapshotProbeAdapter) GenerateIncremental(design []byte, previous Output) (Output, error) {
	design[0] = 'X'
	previous.Files[0].Content[0] = 'X'
	return previous, nil
}

func snapshotProbeOutput() Output {
	return Output{
		Files:       []File{{Path: "a.go", Content: []byte("original"), Executable: true}},
		Diagnostics: []Diagnostic{{Code: "FIRST", Message: "first"}},
		Symbols:     []Symbol{{Element: "rule", Decision: "answer", Check: "check", File: "a.go"}},
	}
}

func TestDeterminismKeepsTheFirstOutputWhenAdapterReusesStorage(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(Output)
		want   string
	}{
		{"identical reuse", func(Output) {}, StatusPass},
		{"shared bytes", func(o Output) { o.Files[0].Content[0] = 'X' }, StatusFail},
		{"shared file list", func(o Output) { o.Files[0].Path = "b.go" }, StatusFail},
		{"shared diagnostics", func(o Output) { o.Diagnostics[0].Code = "SECOND" }, StatusFail},
	} {
		t.Run(tc.name, func(t *testing.T) {
			first := snapshotProbeOutput()
			design := []byte("design")
			adapter := snapshotProbeAdapter{generate: func(input []byte) (Output, error) {
				if string(input) != "design" {
					t.Fatalf("second input = %q, want the original design", input)
				}
				input[0] = 'X'
				tc.mutate(first)
				return first, nil
			}}
			got := checkDeterminism(adapter, design, first, nil)
			if got.Status != tc.want {
				t.Errorf("determinism = %+v, want %s", got, tc.want)
			}
			if string(design) != "design" {
				t.Errorf("second generation changed the design: %q", design)
			}
		})
	}
}

func TestOutputSnapshotAndCheckInputsKeepTheOriginalObservation(t *testing.T) {
	original := snapshotProbeOutput()
	observed := snapshotOutput(original)
	original.Files[0].Content[0] = 'X'
	original.Files[0].Path = "other.go"
	original.Files[0].Executable = false
	original.Diagnostics[0].Code = "OTHER"
	original.Symbols[0].Element = "other"
	assertOriginal := func(t *testing.T) {
		t.Helper()
		if string(observed.Files[0].Content) != "original" || observed.Files[0].Path != "a.go" || !observed.Files[0].Executable ||
			observed.Diagnostics[0].Code != "FIRST" || observed.Symbols[0].Element != "rule" {
			t.Fatalf("the original observation changed: %+v", observed)
		}
	}
	assertOriginal(t)

	design := []byte("design")
	adapter := snapshotProbeAdapter{}
	examples := Examples{Rows: []Example{{Name: "one", Expect: map[string]string{"rule": "satisfied"}}}}
	if got := checkExecution(adapter, design, observed, nil, examples); got.Status != StatusPass {
		t.Fatalf("execution = %+v", got)
	}
	assertOriginal(t)
	if got := checkIncremental(adapter, design, observed, nil); got.Status != StatusFail {
		t.Fatalf("an in-place incremental change was accepted: %+v", got)
	}
	assertOriginal(t)
	if string(design) != "design" {
		t.Fatalf("a check changed the design: %q", design)
	}
}

type exampleMutationAdapter struct {
	snapshotProbeAdapter
	execute func(Examples) []ExampleAnswers
}

func (a exampleMutationAdapter) Execute(_ []byte, _ Output, examples Examples) ([]ExampleAnswers, error) {
	return a.execute(examples), nil
}

func TestExecutionKeepsIndependentExampleExpectations(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(*Example)
		answer ExampleAnswers
		want   string
	}{
		{"honest", func(*Example) {}, ExampleAnswers{Name: "one", Answers: map[string]string{"rule": "satisfied"}}, StatusPass},
		{"rewrite expectation", func(row *Example) { row.Expect["rule"] = "wrong" }, ExampleAnswers{Name: "one", Answers: map[string]string{"rule": "wrong"}}, StatusFail},
		{"erase expectation", func(row *Example) { delete(row.Expect, "rule") }, ExampleAnswers{Name: "one"}, StatusFail},
		{"replace row name", func(row *Example) { row.Name = "other" }, ExampleAnswers{Name: "other", Answers: map[string]string{"rule": "satisfied"}}, StatusFail},
	} {
		t.Run(tc.name, func(t *testing.T) {
			original := "input"
			examples := Examples{Rows: []Example{{
				Name: "one",
				Values: map[string]*string{"value": &original, "null": nil},
				Expect: map[string]string{"rule": "satisfied"},
			}}}
			adapter := exampleMutationAdapter{execute: func(received Examples) []ExampleAnswers {
				row := &received.Rows[0]
				if row.Values["value"] == nil || *row.Values["value"] != "input" {
					t.Fatalf("adapter did not receive the declared input: %+v", row.Values)
				}
				if v, ok := row.Values["null"]; !ok || v != nil {
					t.Fatal("explicit NULL was not preserved")
				}
				if _, ok := row.Values["missing"]; ok {
					t.Fatal("an unfetched input was invented")
				}
				*row.Values["value"] = "changed"
				delete(row.Values, "null")
				row.Values["missing"] = nil
				tc.mutate(row)
				return []ExampleAnswers{tc.answer}
			}}
			got := checkExecution(adapter, []byte("design"), Output{}, nil, examples)
			if got.Status != tc.want {
				t.Fatalf("execution = %+v, want %q", got, tc.want)
			}
			want := "input"
			expected := Examples{Rows: []Example{{
				Name: "one",
				Values: map[string]*string{"value": &want, "null": nil},
				Expect: map[string]string{"rule": "satisfied"},
			}}}
			if !reflect.DeepEqual(examples, expected) {
				t.Fatalf("adapter changed the independent examples: %+v", examples)
			}
		})
	}
}

func TestExecutionRequiresIndependentExpectedAnswersBeforeRunning(t *testing.T) {
	valid := Example{Name: "valid", Expect: map[string]string{"rule": "satisfied"}}
	for _, tc := range []struct {
		name string
		rows []Example
		want string
	}{
		{"missing expectation", []Example{{Name: "missing"}}, StatusFail},
		{"empty expectation", []Example{{Name: "empty", Expect: map[string]string{}}}, StatusFail},
		{"second row has no expectation", []Example{valid, {Name: "second"}}, StatusFail},
		{"each row has an expectation", []Example{valid, {Name: "other", Expect: map[string]string{"rule": "not-satisfied"}}}, StatusPass},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			adapter := exampleMutationAdapter{execute: func(_ Examples) []ExampleAnswers {
				calls++
				return []ExampleAnswers{
					{Name: "valid", Answers: map[string]string{"rule": "satisfied"}},
					{Name: "other", Answers: map[string]string{"rule": "not-satisfied"}},
				}
			}}
			got := checkExecution(adapter, []byte("design"), Output{}, nil, Examples{Rows: tc.rows})
			if got.Status != tc.want {
				t.Fatalf("execution = %+v, want %q", got, tc.want)
			}
			if tc.want == StatusFail {
				if calls != 0 || !strings.Contains(got.Detail, "states no expected answer") {
					t.Fatalf("empty expectation was not refused before execution: calls=%d, result=%+v", calls, got)
				}
			} else if calls != 1 {
				t.Fatalf("valid examples were not executed exactly once: calls=%d", calls)
			}
		})
	}
}
