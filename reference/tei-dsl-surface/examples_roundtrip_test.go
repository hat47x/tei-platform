package dslsurface

import (
	"path/filepath"
	"sort"
	"testing"
)

// Examples travel both ways: the reference projects its examples to the product
// Markdown form and reads that form back. The two readings must state the same
// Data, the same item headers, the same row cells, and the same expectations
// (rule, row index, expected answer).
func TestProjectedExamplesReadBackIdentically(t *testing.T) {
	w, _ := lowerMarkdownFile(t, filepath.Join("fixtures", "integration.tei.md"))
	if len(w.Examples) != 1 {
		t.Fatalf("examples = %d", len(w.Examples))
	}
	original := w.Examples[0]

	projected, err := ProjectExamples(w, w.Examples)
	if err != nil {
		t.Fatalf("project: %v", err)
	}
	readBack, err := ReadExamples(projected)
	if err != nil {
		t.Fatalf("read back: %v", err)
	}
	if len(readBack) != 1 {
		t.Fatalf("read back tables = %d", len(readBack))
	}
	got := readBack[0]

	if got.Data != original.Data {
		t.Fatalf("data = %q, want %q", got.Data, original.Data)
	}
	if len(got.Headers) != len(original.Headers) {
		t.Fatalf("headers = %v, want %v", got.Headers, original.Headers)
	}
	for i := range original.Headers {
		if got.Headers[i] != original.Headers[i] {
			t.Fatalf("header %d = %q, want %q", i, got.Headers[i], original.Headers[i])
		}
	}
	if len(got.Rows) != len(original.Rows) {
		t.Fatalf("rows = %d, want %d", len(got.Rows), len(original.Rows))
	}
	for i := range original.Rows {
		if len(got.Rows[i]) != len(original.Rows[i]) {
			t.Fatalf("row %d cells = %d, want %d", i, len(got.Rows[i]), len(original.Rows[i]))
		}
		for j := range original.Rows[i] {
			if got.Rows[i][j] != original.Rows[i][j] {
				t.Fatalf("cell %d,%d = %q, want %q", i, j, got.Rows[i][j], original.Rows[i][j])
			}
		}
	}
	if len(got.Expectations) != len(original.Expectations) {
		t.Fatalf("expectations = %d, want %d", len(got.Expectations), len(original.Expectations))
	}
	type key struct {
		rule   string
		row    int
		expect string
	}
	keys := func(table ExampleTable) []key {
		var out []key
		for _, e := range table.Expectations {
			out = append(out, key{e.Rule, e.Row, e.Expect})
		}
		sort.Slice(out, func(i, j int) bool { return out[i].rule < out[j].rule })
		return out
	}
	want := keys(original)
	have := keys(got)
	for i := range want {
		if have[i] != want[i] {
			t.Fatalf("expectation %d = %+v, want %+v", i, have[i], want[i])
		}
	}
}
