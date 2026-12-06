package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/validation"
)

// `tei rule-constraint-plan` reports what a rule's physical enforcement already
// is and what a database owner could add. Before this, it answered only for
// relation-unique rules: a `required-if` rule was silently absent from every
// report, so a reader could not tell "this rule is enforced physically" from
// "this plan never looks at this kind of rule".
//
// This test drives the shipped CLI against an isolated Workspace whose
// required-if rule reads two optional columns, and checks that the plan names
// the rule and says the rule is not enforced by a column constraint. The
// expected status and reason are written from the rule's meaning and the
// columns' nullability, not read back from the command.

const requiredIfPlanManifest = `# tei.workspace.yaml
workspace: scn001
formatVersion: 1
languages:
  - tei.authoring/v1
sources:
  - semantic
  - databases
`

const requiredIfPlanModel = `namespace sales

data OrderLine {
    attribute orderLineId type std.identifier
    attribute discount type std.decimal
    attribute discountReason type std.text
}
`

// The rule lives in a `.tei.md` source: a `rule` declaration is not admitted in
// a legacy semantic `.tei` file.
const requiredIfPlanRules = "# 割引理由\n\n" +
	"```tei\n" +
	"namespace sales\n\n" +
	"rule sales.order_line.discount_reason_required:\n" +
	"  sales.order_line.discount_reason is required if sales.order_line.discount\n" +
	"```\n"

// A database declares the persistence its own directory holds.
const requiredIfPlanDatabase = `database sales_core {
    kind relational
    ownership managed-here
    uses semantic sales
}
`

// A persistence mapping lives under `databases/<database>/persistence/`, next
// to that database's `database.tei`; the loader reads the `persist` blocks from
// there.
const requiredIfPlanPersistence = `persist sales_core.order_lines {
    database sales_core
    semantic sales.order_line
    table public.order_lines
    column sales.order_line.order_line_id -> order_line_id storage int64 required
    column sales.order_line.discount -> discount storage decimal optional
    column sales.order_line.discount_reason -> discount_reason storage varchar optional
}
`

func writeRequiredIfPlanWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	databaseDir := filepath.Join(root, "databases", "sales_core")
	persistenceDir := filepath.Join(databaseDir, "persistence")
	for _, dir := range []string{filepath.Join(root, "semantic"), databaseDir, persistenceDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	files := map[string]string{
		filepath.Join(root, "tei.workspace.yaml"):          requiredIfPlanManifest,
		filepath.Join(root, "semantic", "model.tei"):       requiredIfPlanModel,
		filepath.Join(root, "semantic", "discount.tei.md"): requiredIfPlanRules,
		filepath.Join(databaseDir, "database.tei"):         requiredIfPlanDatabase,
		filepath.Join(persistenceDir, "order_lines.tei"):   requiredIfPlanPersistence,
	}
	for path, content := range files {
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// TestRuleConstraintPlanNamesARequiredIfRule drives the shipped CLI and reads
// the plan it printed.
func TestRuleConstraintPlanNamesARequiredIfRule(t *testing.T) {
	root := writeRequiredIfPlanWorkspace(t)
	stdout := runCLICommand(t, "rule-constraint-plan", "-workspace", root)
	var plan validation.RuleConstraintPlanTable
	if err := json.Unmarshal(stdout, &plan); err != nil {
		t.Fatalf("cannot read the plan: %v\n%s", err, stdout)
	}
	if plan.Effect != "read-only" {
		t.Fatalf("effect=%q, want read-only", plan.Effect)
	}
	// The report names what it covers, so a rule of another kind being absent
	// from Plans is a stated gap rather than a silent one.
	planned := map[string]bool{}
	for _, kind := range plan.PlannedKinds {
		planned[kind] = true
	}
	if !planned["required-if"] || !planned["relation-unique"] {
		t.Fatalf("plannedKinds=%v, want both kinds this plan answers for", plan.PlannedKinds)
	}

	var found *validation.RuleConstraintPlan
	for i := range plan.Plans {
		if plan.Plans[i].Kind == "required-if" {
			found = &plan.Plans[i]
			break
		}
	}
	if found == nil {
		t.Fatalf("the required-if rule is absent from the plan; the command silently skips a kind it does not know: %+v", plan.Plans)
	}
	if found.Rule != "sales.order_line.discount_reason_required" {
		t.Fatalf("rule=%q", found.Rule)
	}
	// Both columns are optional, so no column constraint enforces the
	// implication: a row could hold a discount and no reason.
	if found.Status != "blocked" {
		t.Fatalf("status=%q reason=%s; two optional columns cannot enforce 'reason is required if discount holds a value'",
			found.Status, found.Reason)
	}
	if !strings.Contains(found.Reason, "optional") {
		t.Fatalf("the reason does not name the nullability that blocks it: %q", found.Reason)
	}
	if len(found.Columns) != 2 || found.Columns[0] != "discount" || found.Columns[1] != "discount_reason" {
		t.Fatalf("columns=%v, want the trigger then the required column", found.Columns)
	}
	if found.SuggestedName != "" {
		t.Fatalf("a blocked plan proposed %q; the plan does not write CHECK constraints", found.SuggestedName)
	}

	// A blocked rule must not be rendered as a SQL statement: the renderer
	// only emits statements for proposed plans, and this plan is never
	// proposed.
	rendered := validation.RenderRuleConstraintSQL(plan)
	for _, statement := range rendered.Statements {
		if statement.Rule == "sales.order_line.discount_reason_required" {
			t.Fatalf("the required-if rule was rendered as %q", statement.Statement)
		}
	}
}
