//go:build !tei_order_only && !tei_repair_only

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// A declared route's request cannot carry a row, so an application generated
// for such an operation could never run it: `tei target` refuses to make one.
func TestTargetRefusesAnOperationThatTakesARow(t *testing.T) {
	repo := filepath.Clean(filepath.Join(referenceWorkspacePath(t), "..", ".."))
	cli := filepath.Join(t.TempDir(), "tei.exe")
	build := exec.Command("go", "build", "-o", cli, "./cmd/tei")
	build.Dir = repo
	if raw, err := build.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, raw)
	}
	for name, tc := range map[string]struct {
		workspace func(t *testing.T) string
		operation string
		want      string
	}{
		"create": {func(t *testing.T) string {
			root := shelfNoteWorkspace(t, "")
			guardedShelfEdit(t, root, "semantic/sales/shelf-note.tei", "    output sales.shelf_note\n", "    input shelf_note sales.shelf_note\n    output sales.shelf_note\n")
			return root
		}, noteOperation, "shelf_note: a request to the declared route cannot carry this row input"},
		"update": {func(t *testing.T) string {
			root := normalStartWorkspace(t)
			// With input bindings the update derivation already refuses this.
			for _, pattern := range []string{"line-update.tei", "line-update-http.tei"} {
				full := filepath.Join(root, "applications", "order-entry", "patterns", pattern)
				raw, err := os.ReadFile(full)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(full, regexp.MustCompile(`(?m)^ +input .*\n`).ReplaceAll(raw, nil), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			guardedShelfEdit(t, root, "semantic/sales/line-actions.tei", "    input order_line_id sales.order_line_id\n", "    input order_line_id sales.order_line_id\n    input order_line sales.order_line\n")
			return root
		}, normalStartOperationID, "order_line: a request to the declared route cannot carry this row input"},
	} {
		t.Run(name, func(t *testing.T) {
			root := tc.workspace(t)
			dest := filepath.Join(t.TempDir(), "app")
			raw, err := exec.Command(cli, "target", "-workspace", root, "-out", dest, "-module", "example.com/row",
				"-reader", "sales_core/sales_core.order_line/find_by_order/sql/postgres", "-operation", tc.operation, "-no-checkout").CombinedOutput()
			if err == nil || !strings.Contains(string(raw), tc.want) {
				t.Fatalf("tei target: %v\n%s", err, raw)
			}
			if _, err := os.Stat(filepath.Join(dest, "go.mod")); err == nil {
				t.Fatal("an application was generated")
			}
		})
	}
}
