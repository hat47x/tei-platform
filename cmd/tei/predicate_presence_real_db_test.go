package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestPresenceAbsencePredicatesReadRealPostgres(t *testing.T) {
	binary, dsn := referenceDayRowSetFixture(t)
	t.Setenv("TEI_VIEW_PG_DSN", dsn)
	root := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "reference", "workspace"), root)
	installOrderLineResultColumns(t, root, [2]string{"shipped_on", "sales.order_line.shipped_on"})
	write := func(path, content string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	appendTo := func(rel, content string) {
		t.Helper()
		path := filepath.Join(root, filepath.FromSlash(rel))
		old, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		write(path, string(old)+content)
	}
	appendTo("tei.workspace.yaml", "languages:\n  - tei.authoring/v1\nimplementations:\n  - operator: sales.line_is_absent\n    use: tei.presence.is-absent\n  - operator: sales.lines_every_absent\n    use: tei.presence.every-absent\n")
	write(filepath.Join(root, "semantic", "sales", "zz-presence-absent.tei.md"), "# Absence\n\n```tei\nnamespace sales\n\n"+
		"operator sales.line_is_absent:\n  takes value: presence\n\n"+
		"operator sales.lines_every_absent:\n  takes value: presence of each row\n  refutes on some rows\n\n"+
		"rule sales.order_line.ship_day_absent:\n  sales.order_line.shipped_on is sales.line_is_absent\n\n"+
		"rule sales.order.lines.every_ship_day_absent:\n  sales.order_line.shipped_on is sales.lines_every_absent per sales.order.lines\n```\n")
	const app = "applications/order-entry/application.tei"
	appPath := filepath.Join(root, filepath.FromSlash(app))
	source, err := os.ReadFile(appPath)
	if err != nil {
		t.Fatal(err)
	}
	const anchor = "    uses validation sales.order_line.quantity_positive\n"
	write(appPath, replaceOnce(t, string(source), anchor, anchor+"    uses validation sales.order_line.ship_day_absent\n    uses validation sales.order.lines.every_ship_day_absent\n"))
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("validate failed: %s%s", validated.stdout, validated.stderr)
	}
	for _, tc := range []struct {
		order, want string
		keys        []string
	}{
		{"1001", "not-satisfied", []string{"1", "2"}}, // Both dates exist.
		{"1002", "satisfied", []string{"3", "4"}},     // Both stored values are NULL.
		{"9000", "satisfied", nil},                    // No rows in the seed.
	} {
		t.Run(tc.order, func(t *testing.T) {
			got := runCLIProcessWithStreams(t, binary, "view", "-workspace", root, "-application", "order_entry", "-pattern", "order_entry.order_lines", "-environment", "development", "-input", "order_id="+tc.order, "-format", "json")
			var report struct {
				OK     bool
				Result struct {
					PerRow      map[string]map[string]string
					PerRelation map[string]string
				}
			}
			if err := json.Unmarshal([]byte(got.stdout), &report); err != nil || got.code != 0 || !report.OK {
				t.Fatalf("view failed: %v %s%s", err, got.stdout, got.stderr)
			}
			if relation := report.Result.PerRelation["sales.order.lines.every_ship_day_absent"]; relation != tc.want {
				t.Fatalf("relation=%q, want %q", relation, tc.want)
			}
			if len(report.Result.PerRow) != len(tc.keys) {
				t.Fatalf("wrong row count: %+v", report.Result.PerRow)
			}
			for _, key := range tc.keys {
				if row := report.Result.PerRow[key]["sales.order_line.ship_day_absent"]; row != tc.want {
					t.Fatalf("row %s=%q, want %q", key, row, tc.want)
				}
			}
		})
	}
}
