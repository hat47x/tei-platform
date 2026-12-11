package architecturecheck

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The failure model's design record (`plan/design/UNIFIED_FAILURE_MODEL_2026-11.md`)
// lists the boundaries where the model has *not* been applied yet in its
// "未適用" section. Each row names the implementation path that is missing.
//
// Measured need (2026-12-10): the first row said "Data Provider / Operator 層 |
// 未着手。`internal/database/sqlgen` が `main` に無いため…" while
// `internal/database/sqlgen/failure.go` **was already on main**, carrying a
// `DatabaseFailure` that implements the model's three axes. The record
// described a past version, and no test noticed.
//
// This test fixes that pairing: each "未適用" row names an implementation path,
// and the row is stale when that path **exists on main**. If the path exists,
// the row must have been updated (moved to the applied list, or rewritten to
// name what remains unapplied).
//
// It reads text on both sides: it cannot tell whether the applied
// implementation is complete, only that the record no longer says "not
// started" about something that exists.

const failureModelDocPath = "../../plan/design/UNIFIED_FAILURE_MODEL_2026-11.md"

// staleRows pairs each 未適用 row's marker text with the implementation path
// whose existence on main makes the row stale, plus the stale-claim phrase the
// row must not keep while the path exists. The claim is part of the row's own
// wording ("main に無いため"), so the check only fires when the row still says
// the artifact is missing.
var staleRows = []struct {
	marker         string
	implementation string
	staleClaim     string
}{
	{
		marker:         "Data Provider / Operator 層",
		implementation: "internal/database/sqlgen",
		staleClaim:     "未着手",
	},
	{
		marker:         "LineAmounts.java.tmpl",
		implementation: "tools/reference-generator-selection/templates/LineAmounts.java.tmpl",
		staleClaim:     "main`にテンプレートが無い",
	},
}

func TestFailureModelUnappliedRowsMatchTheImplementation(t *testing.T) {
	raw, err := os.ReadFile(failureModelDocPath)
	if err != nil {
		t.Fatal(err)
	}
	doc := strings.ReplaceAll(string(raw), "\r\n", "\n")

	i := strings.Index(doc, "### 未適用")
	if i < 0 {
		t.Fatalf("the failure model record has no 未適用 section")
	}
	rest := doc[i+len("### 未適用"):]
	end := len(doc)
	if j := strings.Index(rest, "\n### "); j >= 0 {
		end = i + len("### 未適用") + j
	}
	section := doc[i:end]

	for _, row := range staleRows {
		// The row must either be updated/removed from the record, or it must no
		// longer claim the artifact is missing while the artifact exists.
		implPath := filepath.FromSlash("../../" + row.implementation)
		_, implErr := os.Stat(implPath)
		rowLine := rowLineContaining(section, row.marker)
		stale := rowLine != "" && strings.Contains(rowLine, row.staleClaim)
		if implErr == nil && stale {
			t.Errorf("the failure model record's 未適用 row %q still says %q, but %s exists on main; update the row to state the artifact's real status", row.marker, row.staleClaim, row.implementation)
		}
	}
}

// rowLineContaining returns the first line of the section that contains the
// marker text, or "" when none does.
func rowLineContaining(section, marker string) string {
	for _, line := range strings.Split(section, "\n") {
		if strings.Contains(line, marker) {
			return line
		}
	}
	return ""
}
