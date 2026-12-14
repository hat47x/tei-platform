package dslsurface

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"tei/internal/workspace"
)

func productSelections(t *testing.T, root string) []workspace.OperatorImplementationSelection {
	t.Helper()
	result, err := workspace.Load(root)
	if err != nil {
		t.Fatalf("product loader refused %s: %v", root, err)
	}
	selections := append([]workspace.OperatorImplementationSelection(nil), result.OperatorImplementations...)
	sort.Slice(selections, func(i, j int) bool { return selections[i].Operator < selections[j].Operator })
	return selections
}

// A Workspace manifest selects implementations outside the rule source. This
// test writes those selections into the DSL as `implement` declarations and
// checks that the surface reads exactly the manifest's pairs.
func TestManifestSelectionsAreRepresentableInTheDSL(t *testing.T) {
	fixture := filepath.Join("..", "..", "testdata", "model-test-cases", "workspace")
	selections := productSelections(t, fixture)
	if len(selections) == 0 {
		t.Fatalf("fixture states no implementations")
	}

	rulesPath := filepath.Join(fixture, "semantic", "cases", "rules.tei.md")
	b, err := os.ReadFile(rulesPath)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	w, err := LowerMarkdown(rulesPath, string(b))
	if err != nil {
		t.Fatalf("lower rules: %v", err)
	}
	md, err := ProjectMarkdown(w)
	if err != nil {
		t.Fatalf("project: %v", err)
	}
	for _, s := range selections {
		md += "\nimplement " + s.Operator + " use " + s.Implementation + "\n"
	}
	forms, err := ReadMarkdown("# selections\n\n```tei\n" + md + "```\n")
	if err != nil {
		t.Fatalf("read projected selections: %v", err)
	}
	w2, err := Lower(forms)
	if err != nil {
		t.Fatalf("lower projected selections: %v", err)
	}

	got := map[string]string{}
	for op, impl := range w2.Implementations {
		got[op] = impl
	}
	want := map[string]string{}
	for _, s := range selections {
		want[s.Operator] = s.Implementation
	}
	a, _ := json.Marshal(got)
	c, _ := json.Marshal(want)
	if string(a) != string(c) {
		t.Fatalf("selections differ:\n surface: %s\n manifest: %s", a, c)
	}
}

// A manifest may select an implementation this reference does not carry. The
// selection is still representable; evaluation refuses it and names the
// implementation, because a selection is not an implementation. The name used
// here is deliberately not a product builtin either: the reference now carries
// every shipped number/text/truth/presence/any/day builtin, so "it is shipped
// but not carried" is no longer a representable fact.
func TestSelectedImplementationTheReferenceDoesNotProvideIsRefusedAtEvaluation(t *testing.T) {
	src := `namespace cases
operator cases.deliver_not_after
  takes value: date
  takes cutoff: date
implement cases.deliver_not_after use tei.example.not-provided
rule cases.order_line.deliver_by_ordered
  cases.order_line.deliver_by is cases.deliver_not_after cutoff: cases.order_line.ordered_on
`
	w, err := lowerSource(t, src)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	rows := Rows{"cases.order_line": RowSet{Rows: nil, Coverage: CoverageComplete}}
	_, err = w.Decide("cases.order_line.deliver_by_ordered", rows)
	ds, ok := err.(*Diagnostics)
	if !ok || ds.Items[0].Code != "E_NO_IMPLEMENTATION" || !strings.Contains(ds.Items[0].Message, "tei.example.not-provided") {
		t.Fatalf("err = %v", err)
	}
}

// The manifest's operator must be declared by the source. An implement line
// that names an undeclared operator is refused while reading.
func TestManifestSelectionForAnUndeclaredOperatorIsRefused(t *testing.T) {
	src := `namespace cases
implement cases.not_declared use tei.number.within
`
	_, err := lowerSource(t, src)
	ds, ok := err.(*Diagnostics)
	if !ok || ds.Items[0].Code != "E_IMPLEMENT_OPERATOR" {
		t.Fatalf("err = %v", err)
	}
}
