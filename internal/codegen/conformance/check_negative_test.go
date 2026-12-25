package conformance

import (
	"strings"
	"testing"
)

// The kit's own positive case exercises determinism and formatting, so a pass
// alone does not show that either check can FAIL. These tests give each check
// an output it must refuse, so a check that silently passed everything would
// fail here. #5776 asks for rejection, not only for acceptance.

func goFile(path, body string) File { return File{Path: path, Content: []byte(body)} }

// tabIndented is valid gofmt output.
const tabIndented = "package generated\n\nfunc Answer() string {\n\treturn \"ok\"\n}\n"

// spaceIndented is the same program written with spaces where gofmt uses one
// tab, so format.Source disagrees with the bytes.
const spaceIndented = "package generated\n\nfunc Answer() string {\n        return \"ok\"\n}\n"

func TestFormattingCheckRejectsOutputThatIsNotGofmtOutput(t *testing.T) {
	formatted := checkFormatting(Output{Files: []File{goFile("a.go", tabIndented)}}, nil)
	if formatted.Status != StatusPass {
		t.Fatalf("gofmt output was refused: %+v", formatted)
	}

	unformatted := checkFormatting(Output{Files: []File{goFile("a.go", spaceIndented)}}, nil)
	if unformatted.Status != StatusFail {
		t.Fatalf("a file that is not gofmt output was accepted: %+v", unformatted)
	}
	if !strings.Contains(unformatted.Detail, "not gofmt output") {
		t.Fatalf("the refusal does not name the reason: %q", unformatted.Detail)
	}

	// A file that is not Go is not this check's subject, so it is not refused
	// for formatting. An output that holds only non-Go files is not-applicable
	// rather than a pass: the kit must not report a formatter's pass for
	// targets its formatter never looked at.
	other := checkFormatting(Output{Files: []File{goFile("notes.md", "not go")}}, nil)
	if other.Status != StatusNotApplicable {
		t.Fatalf("an output with no Go file was reported as checked formatting: %+v", other)
	}
	if !strings.Contains(other.Detail, "no .go file") {
		t.Fatalf("the not-applicable result does not state the reason: %q", other.Detail)
	}

	// Go files beside other files are checked; the report names the files the
	// formatter did not judge.
	mixed := checkFormatting(Output{Files: []File{goFile("a.go", tabIndented), goFile("tei_rules.c", "int main(void) { return 0; }\n")}}, nil)
	if mixed.Status != StatusPass {
		t.Fatalf("gofmt Go beside a non-Go file was refused: %+v", mixed)
	}
	if !strings.Contains(mixed.Detail, "1 non-Go file") {
		t.Fatalf("the pass does not name the unchecked file count: %q", mixed.Detail)
	}
}

func TestFormattingCheckRejectsUnparseableGo(t *testing.T) {
	broken := checkFormatting(Output{Files: []File{goFile("a.go", "package generated\nfunc {{{\n")}}, nil)
	if broken.Status != StatusFail {
		t.Fatalf("unparseable Go was accepted: %+v", broken)
	}
	if !strings.Contains(broken.Detail, "does not parse as Go") {
		t.Fatalf("the refusal does not name the reason: %q", broken.Detail)
	}

	// A generator that failed produced no output; formatting must not report a
	// pass for a run that produced nothing.
	if failed := checkFormatting(Output{}, errProbe); failed.Status != StatusFail {
		t.Fatalf("a failed generation was reported as formatted: %+v", failed)
	}
}

var errProbe = &probeError{}

type probeError struct{}

func (*probeError) Error() string { return "the generator refused the design" }

// secondOutputAdapter returns a fixed output from Generate, so a test can decide
// whether the second generation agrees with the first.
type secondOutputAdapter struct{ second Output }

func (a secondOutputAdapter) ID() string { return "negative-probe" }

func (a secondOutputAdapter) Generate([]byte) (Output, error) { return a.second, nil }

func (a secondOutputAdapter) Execute([]byte, Output, Examples) ([]ExampleAnswers, error) {
	return nil, nil
}

func TestDeterminismCheckRejectsAGeneratorThatChangesItsOutput(t *testing.T) {
	first := Output{Files: []File{goFile("a.go", tabIndented)}}

	same := checkDeterminism(secondOutputAdapter{second: first}, []byte("design"), first, nil)
	if same.Status != StatusPass {
		t.Fatalf("two identical generations were refused: %+v", same)
	}

	changed := checkDeterminism(secondOutputAdapter{second: Output{Files: []File{goFile("a.go", spaceIndented)}}}, []byte("design"), first, nil)
	if changed.Status != StatusFail {
		t.Fatalf("two different generations were accepted: %+v", changed)
	}
	if !strings.Contains(changed.Detail, "differ at") {
		t.Fatalf("the refusal does not name where they differ: %q", changed.Detail)
	}

	extra := checkDeterminism(secondOutputAdapter{second: Output{Files: []File{goFile("a.go", tabIndented), goFile("b.go", tabIndented)}}}, []byte("design"), first, nil)
	if extra.Status != StatusFail {
		t.Fatalf("a generation that produced an extra file was accepted: %+v", extra)
	}

	// A generator that failed the first time must not be reported deterministic.
	if failed := checkDeterminism(secondOutputAdapter{second: first}, []byte("design"), Output{}, errProbe); failed.Status != StatusFail {
		t.Fatalf("a failed first generation was reported deterministic: %+v", failed)
	}
}

// A second generation is a separate invocation and may fail independently.
type failingSecondOutputAdapter struct{ secondOutputAdapter }

func (a failingSecondOutputAdapter) Generate([]byte) (Output, error) {
	return Output{}, errProbe
}

func TestDeterminismCheckComparesPathsAndDiagnostics(t *testing.T) {
	a := goFile("a.go", tabIndented)
	b := goFile("b.go", tabIndented)
	d1 := Diagnostic{Code: "FIRST", Message: "first diagnostic"}
	d2 := Diagnostic{Code: "SECOND", Message: "second diagnostic"}
	first := Output{Files: []File{a, b}, Diagnostics: []Diagnostic{d1, d2}}
	for _, tc := range []struct {
		name   string
		second Output
		status string
		detail string
	}{
		{"file order only", Output{Files: []File{b, a}, Diagnostics: []Diagnostic{d1, d2}}, StatusPass, ""},
		{"renamed file", Output{Files: []File{a, goFile("c.go", tabIndented)}, Diagnostics: []Diagnostic{d1, d2}}, StatusFail, "differ at"},
		{"missing diagnostic", Output{Files: []File{a, b}, Diagnostics: []Diagnostic{d1}}, StatusFail, "different sizes"},
		{"changed diagnostic code", Output{Files: []File{a, b}, Diagnostics: []Diagnostic{{Code: "OTHER", Message: d1.Message}, d2}}, StatusFail, "different diagnostics"},
		{"changed diagnostic message", Output{Files: []File{a, b}, Diagnostics: []Diagnostic{{Code: d1.Code, Message: "changed"}, d2}}, StatusFail, "different diagnostics"},
		{"reordered diagnostics", Output{Files: []File{a, b}, Diagnostics: []Diagnostic{d2, d1}}, StatusFail, "different diagnostics"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := checkDeterminism(secondOutputAdapter{second: tc.second}, []byte("design"), first, nil)
			if got.Status != tc.status || !strings.Contains(got.Detail, tc.detail) {
				t.Fatalf("determinism = %+v, want status %q and detail containing %q", got, tc.status, tc.detail)
			}
		})
	}
	failed := checkDeterminism(failingSecondOutputAdapter{}, []byte("design"), first, nil)
	if failed.Status != StatusFail || !strings.Contains(failed.Detail, "the second generation did not produce output") {
		t.Fatalf("second generation failure = %+v", failed)
	}
}
