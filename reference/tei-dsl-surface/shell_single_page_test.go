package dslsurface

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The Shell runs on a Workspace that came from one Markdown home page: the
// macro-made Data is visible, the projections are observable, the decisions
// come from typed rows, and the authored examples check out. Keeping the Shell
// usable on this Workspace is what lets the page be inspected without
// re-writing a split layout.
func TestShellRunsOnTheSingleMarkdownPage(t *testing.T) {
	w, _ := lowerMarkdownFile(t, filepath.Join("fixtures", "integration.tei.md"))

	rows := `{"demo.item":[{"demo.item.qty":3,"demo.item.cap":8},{"demo.item.qty":5,"demo.item.cap":8}]}`
	rowsPath := filepath.Join(t.TempDir(), "rows.demo.json")
	if err := os.WriteFile(rowsPath, []byte(rows), 0o644); err != nil {
		t.Fatalf("rows: %v", err)
	}

	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	script := []string{
		":show data",
		":show rules",
		":show examples",
		":check-projectability",
		":decide demo.item.qty_at_most " + rowsPath,
		":check-examples",
	}
	for _, line := range script {
		if code, err := sh.Execute(line); err != nil {
			t.Fatalf("%s: %v (output so far: %s)", line, err, out.String())
		} else if code != ShellOK {
			t.Fatalf("%s: exit %d (output so far: %s)", line, code, out.String())
		}
	}
	got := out.String()

	for _, want := range []string{
		"demo.item",             // Data from the page
		"demo.extra",            // Data the macro made
		"demo.item.qty_at_most", // the rule
		"ok projectability",     // no product boundary
		"demo.item.qty_at_most", // decision line
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("shell output misses %q:\n%s", want, got)
		}
	}
	if !strings.Contains(got, "satisfied") {
		t.Fatalf("decision did not report satisfied:\n%s", got)
	}
}
