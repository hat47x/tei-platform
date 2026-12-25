package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	dsl "tei/reference/tei-dsl-surface"
)

// Every checked-in reference fixture is projected (native + authoring) through
// the reference's own projection functions and then handed to the product's
// validate. Fixtures that cannot become a product Workspace are listed with the
// refusal the product makes, so a refusal is an asserted boundary rather than a
// silent skip. A new fixture defaults to "must validate", which is the strict
// direction.
func TestEveryReferenceFixtureProjectsToAValidWorkspace(t *testing.T) {
	fixtureDir := filepath.Join("..", "..", "reference", "tei-dsl-surface", "fixtures")

	// refusedBecause records fixtures whose product-validate refusal is a
	// boundary we assert: the projection itself may succeed (or fail at
	// projection time), and the product refusal text must contain the marker.
	refusedBecause := map[string]string{
		// Grouped rules use `for each`, which the product rule-authoring
		// surface has no operator scope for: projection refuses first.
		"groups.demo.dsl": "E_PROJECT_GROUPED",
		// These fixtures select implementations that exist only in the reference
		// (aggregates, distinct count, or a fixture-specific implementation
		// name); the product does not carry them, so its selection cannot
		// resolve.
		"concepts.demo.dsl":  "TEI_OPERATOR_IMPLEMENTATION_UNAVAILABLE",
		"musubi.example.dsl": "TEI_OPERATOR_IMPLEMENTATION_UNAVAILABLE",
		"stock.demo.dsl":     "TEI_OPERATOR_IMPLEMENTATION_UNAVAILABLE",
		// These sources declare an operator in the standard `tei.*` namespace
		// while their source namespace is `sales`; the product parser requires a
		// declaration id to belong to the declared namespace. Aggregates are
		// refused for this reason before their implementation is consulted.
		"aggregates.demo.dsl":  "must belong to the declared namespace",
		"aggregates2.demo.dsl": "must belong to the declared namespace",
		"scopes.demo.dsl":      "must belong to the declared namespace",
		// A minimal fixture that carries data and no rule: the product rule
		// authoring source requires at least one rule.
		"csv.demo.dsl":    "declares no rule",
		"sales.order.dsl": "declares no rule",
		// A refutation is about the rows a rule reads; the product requires the
		// operator to declare an input read over all rows. The reference still
		// permits `refutes on some rows` on a per-record operator.
		"sales.partial.dsl": "refutes on some rows",
		"product.rules.dsl": "refutes on some rows",
		// A rules-only fixture: its validation rules name attributes and a
		// relation that the same source does not declare.
		"sales.validation.dsl": "UNKNOWN_SEMANTIC_VALIDATION_ATTRIBUTE",
	}

	entries, err := os.ReadDir(fixtureDir)
	if err != nil {
		t.Fatalf("read fixtures: %v", err)
	}
	for _, entry := range entries {
		name := entry.Name()
		if filepath.Ext(name) != ".dsl" {
			continue
		}
		wantMarker, expectRefusal := refusedBecause[name]
		t.Run(name, func(t *testing.T) {
			raw, err := os.ReadFile(filepath.Join(fixtureDir, name))
			if err != nil {
				t.Fatalf("read: %v", err)
			}
			ws, err := dsl.LowerSource(name, raw)
			if err != nil {
				t.Fatalf("lower: %v", err)
			}
			native, err := dsl.ProjectNativeTEI(ws)
			if err != nil {
				assertRefusal(t, expectRefusal, wantMarker, err.Error())
				return
			}
			authoring, err := dsl.ProjectMarkdown(ws)
			if err != nil {
				assertRefusal(t, expectRefusal, wantMarker, err.Error())
				return
			}
			dir := t.TempDir()
			manifest := manifestFor(ws.Implementations)
			if err := os.WriteFile(filepath.Join(dir, "tei.workspace.yaml"), []byte(manifest), 0o644); err != nil {
				t.Fatalf("manifest: %v", err)
			}
			dataDir := filepath.Join(dir, "semantic", strings.TrimSuffix(name, ".dsl"))
			if err := os.MkdirAll(dataDir, 0o755); err != nil {
				t.Fatalf("mkdir: %v", err)
			}
			if err := os.WriteFile(filepath.Join(dataDir, "definitions.tei"), []byte(native), 0o644); err != nil {
				t.Fatalf("native: %v", err)
			}
			if err := os.WriteFile(filepath.Join(dataDir, "rules.tei.md"), []byte("# rules\n\n```tei\n"+authoring+"```\n"), 0o644); err != nil {
				t.Fatalf("authoring: %v", err)
			}
			var report bytes.Buffer
			code, err := validateWorkspace(&report, dir)
			if err != nil {
				t.Fatalf("validate: %v", err)
			}
			if expectRefusal {
				if code == 0 {
					t.Fatalf("%s was expected to be refused with %q but validated", name, wantMarker)
				}
				if !strings.Contains(report.String(), wantMarker) {
					t.Fatalf("%s was refused for a different reason; want %q:\n%s", name, wantMarker, report.String())
				}
				return
			}
			if code != 0 {
				t.Fatalf("tei validate refused the projection of %s (exit %d):\n%s", name, code, report.String())
			}
		})
	}
}

func assertRefusal(t *testing.T, expectRefusal bool, marker, got string) {
	t.Helper()
	if !expectRefusal {
		t.Fatalf("projection refused a fixture expected to validate: %s", got)
	}
	if !strings.Contains(got, marker) {
		t.Fatalf("projection refused with a different reason; want %q: %s", marker, got)
	}
}

// manifestFor writes the implementation selections the source declared, so the
// projected Workspace selects the same implementations the DSL did. A source
// with no selection writes no implementations entry: the product manifest has
// no empty-list form.
func manifestFor(implementations map[string]string) string {
	var b strings.Builder
	b.WriteString("workspace: p04_fixtures\nformatVersion: 1\nsources:\n  - semantic\n\nlanguages:\n  - tei.authoring/v1\n")
	if len(implementations) == 0 {
		return b.String()
	}
	b.WriteString("\nimplementations:\n")
	ops := make([]string, 0, len(implementations))
	for op := range implementations {
		ops = append(ops, op)
	}
	sort.Strings(ops)
	for _, op := range ops {
		fmt.Fprintf(&b, "  - operator: %s\n    use: %s\n", op, implementations[op])
	}
	return b.String()
}
