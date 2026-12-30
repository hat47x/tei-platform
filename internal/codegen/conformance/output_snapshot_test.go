package conformance

import (
	"os"
	"path/filepath"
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
				Name:   "one",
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
				Name:   "one",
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

func TestCaseKeepsTheFirstObservationAcrossChecks(t *testing.T) {
	for _, change := range []bool{false, true} {
		name := "identical reuse"
		if change {
			name = "changed reuse"
		}
		t.Run(name, func(t *testing.T) {
			for _, order := range []struct {
				name   string
				checks []string
			}{
				{"determinism first", []string{CheckDeterminism, CheckExecution, CheckOutput, CheckDiagnostics, CheckIsolation}},
				{"execution first", []string{CheckExecution, CheckDeterminism, CheckOutput, CheckDiagnostics, CheckIsolation}},
			} {
				t.Run(order.name, func(t *testing.T) {
					dir := t.TempDir()
					if err := os.Mkdir(filepath.Join(dir, "expected"), 0o755); err != nil {
						t.Fatal(err)
					}
					for path, content := range map[string]string{
						"design.json":          "design",
						"expected/a.go.golden": "original",
						"diagnostics.jsonl":    `{"code":"FIRST","message":"first"}`,
						"examples.json":        `{"schema":"tei.codegen.conformance-examples/draft.1","rows":[{"name":"one","expect":{"rule":"satisfied"}}]}`,
					} {
						if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(path)), []byte(content), 0o600); err != nil {
							t.Fatal(err)
						}
					}
					shared := snapshotProbeOutput()
					calls := 0
					adapter := snapshotProbeAdapter{generate: func(input []byte) (Output, error) {
						calls++
						if string(input) != "design" {
							t.Fatalf("generation %d received %q instead of the original design", calls, input)
						}
						input[0] = 'X'
						if calls == 2 && change {
							shared.Files[0].Content[0] = 'X'
							shared.Files[0].Path = "other.go"
							shared.Diagnostics[0].Code = "OTHER"
						}
						return shared, nil
					}}
					report, err := checkCase(dir, CaseFile{Checks: order.checks}, adapter)
					if err != nil {
						t.Fatal(err)
					}
					if calls != 2 || len(report.Checks) != len(order.checks) || report.Pass != !change {
						t.Fatalf("calls=%d report=%+v, changed=%v", calls, report, change)
					}
					for _, check := range order.checks {
						want := StatusPass
						if check == CheckDeterminism && change {
							want = StatusFail
						}
						if got := report.Checks[check]; got.Status != want {
							t.Errorf("%s = %+v, want %s", check, got, want)
						}
					}
				})
			}
		})
	}
}

func TestCaseIsolationObservesAllAdapterCalls(t *testing.T) {
	for _, order := range []struct {
		name   string
		checks []string
	}{
		{"isolation first", []string{CheckIsolation, CheckExecution}},
		{"isolation last", []string{CheckExecution, CheckIsolation}},
	} {
		t.Run(order.name, func(t *testing.T) {
			for _, change := range []bool{false, true} {
				name := "unchanged input"
				if change {
					name = "changed input"
				}
				t.Run(name, func(t *testing.T) {
					dir := t.TempDir()
					for path, content := range map[string]string{
						"design.json":       "design",
						"diagnostics.jsonl": "",
						"examples.json":     `{"schema":"tei.codegen.conformance-examples/draft.1","rows":[{"name":"one","expect":{"rule":"satisfied"}}]}`,
					} {
						if err := os.WriteFile(filepath.Join(dir, path), []byte(content), 0o600); err != nil {
							t.Fatal(err)
						}
					}
					calls := 0
					adapter := exampleMutationAdapter{
						snapshotProbeAdapter: snapshotProbeAdapter{generate: func([]byte) (Output, error) {
							return Output{}, nil
						}},
						execute: func(Examples) []ExampleAnswers {
							calls++
							if change {
								if err := os.WriteFile(filepath.Join(dir, "examples.json"), []byte("changed"), 0o600); err != nil {
									t.Fatal(err)
								}
							}
							return []ExampleAnswers{{Name: "one", Answers: map[string]string{"rule": "satisfied"}}}
						},
					}
					report, err := checkCase(dir, CaseFile{Checks: order.checks}, adapter)
					if err != nil {
						t.Fatal(err)
					}
					want := StatusPass
					if change {
						want = StatusFail
					}
					if calls != 1 || report.Pass != !change || len(report.Checks) != 2 || report.Checks[CheckExecution].Status != StatusPass {
						t.Fatalf("calls=%d report=%+v, changed=%v", calls, report, change)
					}
					got := report.Checks[CheckIsolation]
					if got.Status != want || (change && !strings.Contains(got.Detail, "examples.json changed")) {
						t.Fatalf("isolation = %+v, want %s", got, want)
					}
				})
			}
		})
	}
}

func TestRunDirIsolationPreservesCaseManifest(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(string) error
		want   string
	}{
		{"unchanged", func(string) error { return nil }, StatusPass},
		{"rewrite", func(path string) error {
			return os.WriteFile(path, []byte("changed"), 0o600)
		}, StatusFail},
		{"remove", os.Remove, StatusFail},
		{"replace with directory", func(path string) error {
			if err := os.Remove(path); err != nil {
				return err
			}
			return os.Mkdir(path, 0o700)
		}, StatusFail},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			dir := filepath.Join(root, "001")
			if err := os.Mkdir(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			for path, content := range map[string]string{
				"case.json":         `{"schema":"tei.codegen.conformance-case/draft.1","generator":"snapshot-probe","checks":["isolation"]}`,
				"design.json":       "design",
				"diagnostics.jsonl": "",
				"examples.json":     `{"schema":"tei.codegen.conformance-examples/draft.1","rows":[]}`,
			} {
				if err := os.WriteFile(filepath.Join(dir, path), []byte(content), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			calls := 0
			adapter := snapshotProbeAdapter{generate: func([]byte) (Output, error) {
				calls++
				if err := tc.change(filepath.Join(dir, "case.json")); err != nil {
					t.Fatal(err)
				}
				return Output{}, nil
			}}
			report, err := RunDir(root, adapter)
			if err != nil {
				t.Fatal(err)
			}
			if calls != 1 || len(report.Cases) != 1 || report.Pass != (tc.want == StatusPass) {
				t.Fatalf("calls=%d report=%+v, want %s", calls, report, tc.want)
			}
			got := report.Cases[0].Checks[CheckIsolation]
			if got.Status != tc.want {
				t.Fatalf("isolation = %+v, want %s", got, tc.want)
			}
		})
	}
}
