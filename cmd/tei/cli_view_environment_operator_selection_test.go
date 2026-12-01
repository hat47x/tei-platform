//go:build !tei_api_only

package main

import (
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/driver"
	"tei/internal/ir"
	"tei/internal/semantic"
	"tei/internal/semantic/validationeval"
	"tei/internal/workspace"
)

// A rule decided by a declared operator must be answerable through the same
// `tei view -environment` entry the guide uses.
//
// Two things are checked here, both decided before PostgreSQL is opened, so
// neither needs a database: a selection this binary cannot honour is refused
// with a message that says what it could have chosen, and the selected
// implementation arrives bound to the operator the Workspace selected.
//
// The Workspace below is the reference one, copied and given an operator rule
// against an attribute it already declares. Using the real Workspace matters:
// a hand-built one would have to re-declare a Pattern and a Contract Query
// binding, and then this test would be about the fixture rather than about the
// reader.

// declaredOperatorByID returns the declared operator the resolver reports, or
// nil when the Workspace does not declare it. The reference Workspace declares
// operators of its own now, so a test names the one it added.
func declaredOperatorByID(world ir.World, id core.CanonicalID) *semantic.Operator {
	for _, operator := range driver.NewResolver(world).Operators() {
		if operator.ID == id {
			return &operator
		}
	}
	return nil
}

// hasImplementationSelection reports whether the loaded list carries the entry
// for one operator, whatever implementation it names when want is empty.
func hasImplementationSelection(selections []workspace.OperatorImplementationSelection, operator, want string) bool {
	for _, selection := range selections {
		if selection.Operator != operator {
			continue
		}
		if want == "" || selection.Implementation == want {
			return true
		}
	}
	return false
}

// ImplementationList is the subset of the resolved implementations one operator
// got, so a test can name the operator it is about.
type ImplementationList []validationeval.OperatorImplementation

func operatorViewWorkspace(t *testing.T, implementations string) workspace.Result {
	t.Helper()
	root := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "reference", "workspace"), root)

	manifest := filepath.Join(root, "tei.workspace.yaml")
	content, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	addAuthoringManifestSections(t, manifest, "languages:\n  - tei.authoring/v1\n"+implementations)

	// The rule reads an attribute the reference Workspace already declares, so
	// no semantic model has to be invented for this check.
	rule := "# 数量の規則\n\n数量は負の数にしない。0は正しい入力である。\n\n```tei\n" +
		"namespace sales\n\noperator sales.non_negative: takes number\n\n" +
		"rule sales.order_line.quantity_non_negative:\n  sales.order_line.quantity is sales.non_negative\n```\n"
	if err := os.WriteFile(filepath.Join(root, "semantic", "sales", "quantity-non-negative.tei.md"), []byte(rule), 0o644); err != nil {
		t.Fatal(err)
	}

	application := filepath.Join(root, "applications", "order-entry", "application.tei")
	content, err = os.ReadFile(application)
	if err != nil {
		t.Fatal(err)
	}
	const anchor = "    uses validation sales.order.lines.line_number_unique\n"
	if strings.Count(string(content), anchor) != 1 {
		t.Fatalf("application.tei does not hold %q exactly once", anchor)
	}
	edited := strings.Replace(string(content), anchor,
		anchor+"    uses validation sales.order_line.quantity_non_negative\n", 1)
	if err := os.WriteFile(application, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}

	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatalf("the operator Workspace did not load: %v", err)
	}
	return loaded
}

// The reader refuses a selection it cannot honour before it opens PostgreSQL.
// A missing DSN must not mask it: if the connection were attempted first, the
// reader would report a database problem for a Workspace mistake.
func TestEnvironmentRefusesAnUnavailableOperatorImplementationBeforeConnection(t *testing.T) {
	const unavailable = "implementations:\n  - operator: sales.non_negative\n    use: tei.number.does-not-exist\n"
	loaded := operatorViewWorkspace(t, unavailable)
	// The reference Workspace selects its own typed-predicate implementations;
	// this copy adds one. What matters here is that the unavailable entry
	// arrives as a selection, so the reader can refuse it by name.
	if !hasImplementationSelection(loaded.OperatorImplementations, "sales.non_negative", "tei.number.does-not-exist") {
		t.Fatalf("test setup: the copy's selection did not load: %+v", loaded.OperatorImplementations)
	}

	t.Setenv("TEI_VIEW_PG_DSN", "")
	_, err := readEnvironmentRows(
		loaded.World, "order_entry", "order_entry.order_lines", "development",
		map[string]string{"order_id": "1001"},
		scenarioImplementationSelections(loaded.OperatorImplementations),
	)
	if err == nil {
		t.Fatal("an unavailable implementation was accepted")
	}
	if !strings.Contains(err.Error(), "TEI_OPERATOR_IMPLEMENTATION_UNAVAILABLE") {
		t.Fatalf("the refusal did not name the unavailable implementation: %v", err)
	}
	// The names this binary does carry must appear, so the reader is told what
	// could have been selected instead of being left to guess.
	if !strings.Contains(err.Error(), "tei.number.non-negative") {
		t.Fatalf("the refusal did not list what is available: %v", err)
	}
	if strings.Contains(err.Error(), "TEI_VIEW_PG_DSN") {
		t.Fatalf("the database connection was considered before the selection was refused: %v", err)
	}
}

// The selected implementation arrives bound to the operator the Workspace
// selected. 0 is the value where "not negative" and "not zero" disagree, so
// deciding 0 proves which implementation was reached and not merely that some
// implementation was.
func TestEnvironmentResolvesTheSelectedOperatorImplementation(t *testing.T) {
	const selected = "implementations:\n  - operator: sales.non_negative\n    use: tei.number.non-negative\n"
	loaded := operatorViewWorkspace(t, selected)

	available := validationeval.BuiltinImplementations()
	implementations, err := validationeval.ResolveImplementations(
		scenarioImplementationSelections(loaded.OperatorImplementations), available, nil,
	)
	if err != nil {
		t.Fatalf("a resolvable selection was refused: %v", err)
	}
	// Resolve one selection at a time, as the reader does for the operator a
	// rule names, so the copy's own selection is what is measured.
	var forOperator ImplementationList
	for _, implementation := range implementations {
		if string(implementation.Operator) == "sales.non_negative" {
			forOperator = append(forOperator, implementation)
		}
	}
	if len(forOperator) != 1 {
		t.Fatalf("got %d implementations for the copy's operator, want exactly one: %+v", len(forOperator), implementations)
	}
	got := forOperator[0]
	if got.Number == nil || got.Numbers != nil {
		t.Fatal("the single-input implementation did not arrive as a one-number check")
	}
	holds, err := got.Number(new(big.Rat))
	if err != nil {
		t.Fatal(err)
	}
	if !holds {
		t.Fatal("tei.number.non-negative rejected 0, so a different implementation was selected")
	}

	// The declaration must arrive too. Without it the evaluator reports the
	// operator as "not declared" even though the rule's Source declares it.
	declared := declaredOperatorByID(loaded.World, "sales.non_negative")
	if declared == nil {
		t.Fatalf("the declared operator did not arrive among %d", len(driver.NewResolver(loaded.World).Operators()))
	}
}

// A Workspace that selected nothing carries the declaration and no
// implementation. That shape is what makes an operator rule undecidable rather
// than silently dropped: the reader must not answer fewer rules than the
// Application names.
func TestEnvironmentKeepsTheDeclarationWhenNothingIsSelected(t *testing.T) {
	loaded := operatorViewWorkspace(t, "")
	// The reference Workspace selects implementations of its own, so "nothing
	// selected" is about the operator this copy declares and never selected.
	if hasImplementationSelection(loaded.OperatorImplementations, "sales.non_negative", "") {
		t.Fatalf("test setup: the copy selected an implementation for its own operator: %+v",
			loaded.OperatorImplementations)
	}
	implementations, err := validationeval.ResolveImplementations(nil, validationeval.BuiltinImplementations(), nil)
	if err != nil {
		t.Fatalf("resolving no selections failed: %v", err)
	}
	if len(implementations) != 0 {
		t.Fatalf("nothing was selected, but %d implementations arrived: %+v", len(implementations), implementations)
	}
	if declared := declaredOperatorByID(loaded.World, "sales.non_negative"); declared == nil {
		t.Fatalf("the declaration was dropped along with the missing implementation")
	}
}
