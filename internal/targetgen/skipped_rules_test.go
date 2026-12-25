package targetgen_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/targetgen"
)

// relationUniqueRuleSource adds a relation-unique rule to the fixture
// Workspace. The default selection leaves relation rules out (they need a
// reader that covers the relation, chosen after the selection), so it has
// something to skip with a reason.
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
	// The code is what a caller branches on; the reason is prose for a person.
	if app.Skipped[0].Code != targetgen.SkipRelationRuleNeedsReader {
		t.Fatalf("the skip does not carry a machine-readable code: %+v", app.Skipped[0])
	}
}

// unimplementedOperatorRuleSource declares an operator and a rule that uses it,
// but the manifest selects no implementation for that operator. The Workspace
// validates (a declaration without an selection is a declaration), while the Go
// target cannot lower it. Naming that Rule is a refusal whose code is
// RULE_NOT_LOWERABLE: the fix is to select an implementation, not to name a
// reader.
const unimplementedOperatorRuleSource = `# 実装未選択の演算子

` + "```tei" + `
namespace sales

operator sales.at_most_label:
  takes value: number of each row
  takes limit: text
  refutes on some rows

rule sales.order_line.label_at_most:
  sales.order_line.quantity is sales.at_most_label limit: "abc" per sales.order.lines
` + "```" + `
`

// A Rule the lowering refuses is reported with RULE_NOT_LOWERABLE, so a caller
// can tell "this declaration cannot be realized as it stands" from "a reader is
// missing" and from "the Workspace would not load".
func TestARuleTheLoweringRefusesCarriesItsOwnCode(t *testing.T) {
	root := fixtureRoot(t, "within")
	dir := filepath.Join(root, "semantic", "sales")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "unimplemented-operator.tei.md"), []byte(unimplementedOperatorRuleSource), 0o600); err != nil {
		t.Fatal(err)
	}

	app, err := targetgen.Generate(targetgen.Options{Root: root})
	if err != nil {
		t.Fatalf("the default selection refused the generation instead of reporting the skip: %v", err)
	}
	var found *targetgen.SkippedRule
	for i := range app.Skipped {
		if app.Skipped[i].ID == "sales.order_line.label_at_most" {
			found = &app.Skipped[i]
		}
	}
	if found == nil {
		t.Fatalf("the rule the lowering refused is not reported as skipped: %+v", app.Skipped)
	}
	if found.Code != targetgen.SkipRuleNotLowerable {
		t.Fatalf("code=%q, want %q", found.Code, targetgen.SkipRuleNotLowerable)
	}
	if !strings.Contains(found.Reason, "sales.at_most_label") {
		t.Fatalf("the reason does not name the operator it could not bind: %q", found.Reason)
	}

	// Naming it is a refusal, not a skip, with the same code on both sides.
	_, genErr := targetgen.Generate(targetgen.Options{Root: root, Rules: []string{"sales.order_line.label_at_most"}})
	if genErr == nil {
		t.Fatal("naming the refused Rule succeeded")
	}
	var refused targetgen.RuleNotLowerableError
	if !errors.As(genErr, &refused) || refused.Code != targetgen.SkipRuleNotLowerable {
		t.Fatalf("the named Rule's refusal is not a RULE_NOT_LOWERABLE: %v", genErr)
	}
}

// A rule whose Attribute the named reader does not bring back is skipped with
// READER_MISSING_ATTRIBUTE rather than emitted as an application that would
// answer "undecided" for every row it read.
func TestRuleTheReaderCannotFillCarriesItsOwnCode(t *testing.T) {
	root := copyReferenceWorkspace(t)
	// The reference detail Query returns the quantity, so the reader fills it.
	// Dropping the column from the result block leaves the table holding the
	// value while the read no longer brings it back.
	removeResultColumn(t, root, "quantity", "sales.order_line.quantity")
	// The reader-first selection reports the skip on the Application, so read
	// it back through a generation that names no Rule.
	app, err := targetgen.Generate(targetgen.Options{
		Root:     root,
		ReaderID: "sales_core/sales_core.order_line/find_by_order/sql/postgres",
	})
	if err != nil {
		t.Fatalf("the generation failed: %v", err)
	}
	var found *targetgen.SkippedRule
	for i := range app.Skipped {
		if app.Skipped[i].Code == targetgen.SkipReaderMissingAttribute {
			found = &app.Skipped[i]
		}
	}
	if found == nil {
		t.Fatalf("no skip carries %q: %+v", targetgen.SkipReaderMissingAttribute, app.Skipped)
	}
	if !strings.Contains(found.Reason, "sales.order_line.quantity") {
		t.Fatalf("the reason does not name the Attribute the reader omits: %q", found.Reason)
	}
}

// Naming a relation rule without a reader that covers the relation is an
// error, not a skip: the caller asked for a relation-wide answer and nothing
// can read the rows of that relation.
func TestNamedRelationRuleWithoutAReaderIsRefused(t *testing.T) {
	root := fixtureRoot(t, "within")
	addRelationUniqueRule(t, root)

	_, err := targetgen.Generate(targetgen.Options{
		Root:  root,
		Rules: []string{"sales.order.lines.max_unique"},
	})
	if err == nil {
		t.Fatal("naming a relation rule without a covering reader did not fail")
	}
	// The refusal is typed, so a caller branches on the code instead of on a
	// sentence, and it still says which read is missing.
	var refused targetgen.RuleNotLowerableError
	if !errors.As(err, &refused) {
		t.Fatalf("the refusal is not a RuleNotLowerableError: %v", err)
	}
	if refused.Code != targetgen.SkipRelationRuleNeedsReader {
		t.Fatalf("code=%q, want %q", refused.Code, targetgen.SkipRelationRuleNeedsReader)
	}
	if !strings.Contains(err.Error(), "sales.order.lines") {
		t.Fatalf("the refusal does not name the relation: %v", err)
	}
	if !strings.Contains(err.Error(), "header-detail binding") {
		t.Fatalf("the refusal does not say the read is what is missing: %v", err)
	}
}
