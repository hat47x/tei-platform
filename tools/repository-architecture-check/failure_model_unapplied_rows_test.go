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
// whose existence on main makes the row stale.
var staleRows = []struct {
	marker         string
	implementation string
}{
	{
		marker:         "Data Provider / Operator 層",
		implementation: "internal/database/sqlgen",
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
		// The row must either be updated/removed from the record, or its marker
		// must no longer claim "not started" while the implementation exists.
		implDir := filepath.FromSlash("../../" + row.implementation)
		_, implErr := os.Stat(implDir)
		rowLine := rowLineContaining(section, row.marker)
		notStarted := rowLine != "" && strings.Contains(rowLine, "未着手")
		if implErr == nil && notStarted {
			t.Errorf("the failure model record's 未適用 row %q says the implementation is 未着手, but %s exists on main; update the row to state what remains unapplied", row.marker, row.implementation)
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
