package conformance

import "testing"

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
