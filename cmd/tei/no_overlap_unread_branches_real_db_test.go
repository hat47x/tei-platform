package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The last two undecided reasons in no_overlap.go are about a value the reader
// did not read at all: `value-not-fetched` (a period's date was not selected) and
// `relation-key-not-fetched` (the group value was not selected). The decision
// reports them before the partial and NULL reasons, because what reading more
// could settle is reported first.
//
// These are reached by a Workspace that maps the attribute in persistence but
// leaves the column out of the detail Query's `result` block. That is the
// product's own distinction between "the table holds a value" and "the read
// brought it back"; the earlier tests all selected every column, so neither
// branch was ever observed.
//
// The expectations are written from the rule's meaning — a compare that needs a
// value the read did not bring back cannot be decided — not read back from the
// run.

// removeQueryColumn drops a raw column from both the Query's SELECT list and its
// `result` block. The two have to agree — a SELECT column with no result mapping
// makes the Query fail to execute, and a result mapping with no SELECT column
// would describe a value the Query does not return. Dropping both is what makes
// the reader report the attribute as not fetched while the table still holds it.
func removeQueryColumn(t *testing.T, root, raw, attribute string) {
	t.Helper()
	realizationPath := filepath.Join(root, "databases", "sales-core", "query-realizations", "order-line-find-by-order.tei")
	realization, err := os.ReadFile(realizationPath)
	if err != nil {
		t.Fatal(err)
	}
	mapping := "        column " + raw + " -> " + attribute + "\n"
	if strings.Count(string(realization), mapping) != 1 {
		t.Fatalf("the realization does not map %q exactly once: %s", raw, realization)
	}
	if err := os.WriteFile(realizationPath, []byte(replaceOnce(t, string(realization), mapping, "")), 0o644); err != nil {
		t.Fatal(err)
	}

	sqlPath := filepath.Join(root, "databases", "sales-core", "query-realizations", "order-line-find-by-order.sql")
	sqlText, err := os.ReadFile(sqlPath)
	if err != nil {
		t.Fatal(err)
	}
	// The column is the last line of the SELECT list. `appendSelectColumns`
	// writes it as `,\n    <raw>\n` — the comma belongs to the line before and
	// the last column has no trailing comma — so removing `,\n    <raw>` leaves
	// the newline that ends the previous line in place. Dropping the newline
	// instead would join the last column to `FROM`.
	var dropped bool
	for _, spelling := range []string{",\n    " + raw, "    " + raw + ",\n"} {
		if strings.Count(string(sqlText), spelling) == 1 {
			if err := os.WriteFile(sqlPath, []byte(replaceOnce(t, string(sqlText), spelling, "")), 0o644); err != nil {
				t.Fatal(err)
			}
			dropped = true
			break
		}
	}
	if !dropped {
		t.Fatalf("the Query does not select %q in a spelling this helper can drop: %s", raw, sqlText)
	}
}

// noOverlapNoGroupReadWorkspace maps the group attribute in persistence and
// leaves it out of the Query, so the reader does not fetch it.
func noOverlapNoGroupReadWorkspace(t *testing.T) string {
	t.Helper()
	root := noOverlapNullGroupWorkspace(t)
	removeQueryColumn(t, root, "period_group", "sales.order_line.period_group")
	return root
}

// TestANoOverlapRuleReportsAnUnreadGroupKey fixes `UndecidedRelationKeyNotFetched`:
// the group value exists in the table but the read did not bring it back, so
// whether two rows are one group is not known from this read.
func TestANoOverlapRuleReportsAnUnreadGroupKey(t *testing.T) {
	binary, _ := noOverlapFixture(t)
	root := noOverlapNoGroupReadWorkspace(t)
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace whose read omits the group did not validate: %s%s",
			validated.stdout, validated.stderr)
	}
	report, got := runRowScopedProductView(t, binary, root, "1208")
	if got.code != 0 || !report.OK || report.Error != nil || report.Result == nil {
		t.Fatalf("CLI failed: code=%d stdout=%s stderr=%s", got.code, got.stdout, got.stderr)
	}
	read := report.Result
	reason, held := read.PerRelationUndecided[noOverlapRuleID]
	if !held {
		t.Fatalf("%s is not reported undecided although the read omitted the group value: %+v",
			noOverlapRuleID, read.PerRelation)
	}
	if !strings.HasPrefix(reason, "relation-key-not-fetched") {
		t.Fatalf("reason=%q, want the reason that names an unread group key", reason)
	}
	if answer := read.PerRelation[noOverlapRuleID]; answer != "undecided" {
		t.Fatalf("%s=%q, want the word undecided", noOverlapRuleID, answer)
	}
}

// noOverlapNoDateReadWorkspace maps the period end in persistence and leaves it
// out of the Query, so the reader does not fetch it.
func noOverlapNoDateReadWorkspace(t *testing.T) string {
	t.Helper()
	root := noOverlapWorkspace(t)
	removeQueryColumn(t, root, "period_end", "sales.order_line.period_end")
	return root
}

// TestANoOverlapRuleReportsAnUnreadPeriodEnd fixes `UndecidedValueNotFetched`:
// the period's last day exists in the table but the read did not bring it back,
// so whether the two periods share a day is not known from this read.
func TestANoOverlapRuleReportsAnUnreadPeriodEnd(t *testing.T) {
	binary, _ := noOverlapFixture(t)
	root := noOverlapNoDateReadWorkspace(t)
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace whose read omits the period end did not validate: %s%s",
			validated.stdout, validated.stderr)
	}
	report, got := runRowScopedProductView(t, binary, root, "1200")
	if got.code != 0 || !report.OK || report.Error != nil || report.Result == nil {
		t.Fatalf("CLI failed: code=%d stdout=%s stderr=%s", got.code, got.stdout, got.stderr)
	}
	read := report.Result
	reason, held := read.PerRelationUndecided[noOverlapRuleID]
	if !held {
		t.Fatalf("%s is not reported undecided although the read omitted the period end: %+v",
			noOverlapRuleID, read.PerRelation)
	}
	if !strings.HasPrefix(reason, "value-not-fetched") {
		t.Fatalf("reason=%q, want the reason that names an unread date", reason)
	}
	if answer := read.PerRelation[noOverlapRuleID]; answer != "undecided" {
		t.Fatalf("%s=%q, want the word undecided", noOverlapRuleID, answer)
	}
}
