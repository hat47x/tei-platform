package targetgen_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/targetgen"
)

// relationUniqueRuleSource adds one rule kind the Go target does not lower to
// the fixture Workspace, so the default selection has something to skip.
const relationUniqueRuleSource = `namespace sales

validation sales.order.lines.max_unique relation-unique {
  relation sales.order.lines
  attribute sales.order_line.max_quantity
}
`

func addRelationUniqueRule(t *testing.T, root string) {
	t.Helper()
	dir := filepath.Join(root, "semantic", "sales")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "skipped-rule.tei"), []byte(relationUniqueRuleSource), 0o600); err != nil {
		t.Fatal(err)
	}
}

// A caller that omits -rule asks for every rule the generator can realize. The
// rules it cannot lower are reported with the generator's own reason, so the
// caller does not have to infer the gap from the rule list.
func TestDefaultSelectionReportsTheRulesItCannotLower(t *testing.T) {
	root := fixtureRoot(t, "within")
	addRelationUniqueRule(t, root)

	app, err := targetgen.Generate(targetgen.Options{Root: root})
	if err != nil {
		t.Fatal(err)
	}
	if len(app.Rules) != 2 {
		t.Fatalf("default selection lowered %d rules, expected the two within rules", len(app.Rules))
	}
	if len(app.Skipped) != 1 {
		t.Fatalf("default selection reported %d skipped rules, expected the relation-unique rule: %+v",
			len(app.Skipped), app.Skipped)
	}
	if app.Skipped[0].ID != "sales.order.lines.max_unique" {
		t.Fatalf("skipped rule is %q", app.Skipped[0].ID)
	}
	if !strings.Contains(app.Skipped[0].Reason, "relation-unique") {
		t.Fatalf("the skip does not carry the generator's own reason: %q", app.Skipped[0].Reason)
	}
}

// Naming the same rule is an error, not a skip: the caller asked for it.
func TestNamedSelectionRefusesTheRuleItCannotLower(t *testing.T) {
	root := fixtureRoot(t, "within")
	addRelationUniqueRule(t, root)

	_, err := targetgen.Generate(targetgen.Options{
		Root:  root,
		Rules: []string{"sales.order.lines.max_unique"},
	})
	if err == nil || !strings.Contains(err.Error(), "relation-unique") {
		t.Fatalf("naming an unlowerable rule did not fail with its kind: %v", err)
	}
}
