package targetgen_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"tei/internal/targetgen"
)

// installDayWorkspace copies the period Workspace (which carries the period_end
// date column) and adds the four day row comparisons and their implementation
// selection.
func installDayWorkspace(t *testing.T) string {
	t.Helper()
	root := installPeriodWorkspace(t)
	document := "# 日付の行比較\n\n```tei\n" +
		"namespace sales\n\n" +
		"operator sales.every_not_before:\n" +
		"  takes value: date of each row\n" +
		"  takes deadline: date of each row\n" +
		"  refutes on some rows\n\n" +
		"operator sales.every_not_after:\n" +
		"  takes value: date of each row\n" +
		"  takes cutoff: date of each row\n" +
		"  refutes on some rows\n\n" +
		"operator sales.some_before:\n" +
		"  takes value: date of each row\n" +
		"  takes deadline: date of each row\n" +
		"  confirms on some rows\n\n" +
		"operator sales.some_after:\n" +
		"  takes value: date of each row\n" +
		"  takes cutoff: date of each row\n" +
		"  confirms on some rows\n\n" +
		"rule sales.order_line.shipped_not_before_april:\n" +
		"  sales.order_line.shipped_on is sales.every_not_before deadline: 2026-04-01 per sales.order.lines\n\n" +
		"rule sales.order_line.shipped_not_after_april:\n" +
		"  sales.order_line.shipped_on is sales.every_not_after cutoff: 2026-04-01 per sales.order.lines\n\n" +
		"rule sales.order_line.some_shipped_before_april:\n" +
		"  sales.order_line.shipped_on is sales.some_before deadline: 2026-04-01 per sales.order.lines\n\n" +
		"rule sales.order_line.some_shipped_after_april:\n" +
		"  sales.order_line.shipped_on is sales.some_after cutoff: 2026-04-01 per sales.order.lines\n\n" +
		"rule sales.order_line.shipped_not_before_period_end:\n" +
		"  sales.order_line.shipped_on is sales.every_not_before deadline: sales.order_line.period_end per sales.order.lines\n\n" +
		"rule sales.order_line.shipped_not_after_period_end:\n" +
		"  sales.order_line.shipped_on is sales.every_not_after cutoff: sales.order_line.period_end per sales.order.lines\n" +
		"```\n"
	if err := os.WriteFile(filepath.Join(root, "semantic", "sales", "zz-day-comparison.tei.md"), []byte(document), 0o644); err != nil {
		t.Fatal(err)
	}
	manifest := filepath.Join(root, "tei.workspace.yaml")
	data, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	addition := "  - operator: sales.every_not_before\n    use: tei.day.every-not-before\n" +
		"  - operator: sales.every_not_after\n    use: tei.day.every-not-after\n" +
		"  - operator: sales.some_before\n    use: tei.day.some-before\n" +
		"  - operator: sales.some_after\n    use: tei.day.some-after\n"
	if err := os.WriteFile(manifest, []byte(string(data)+addition), 0o644); err != nil {
		t.Fatal(err)
	}
	applicationPath := filepath.Join(root, "applications", "order-entry", "application.tei")
	application, err := os.ReadFile(applicationPath)
	if err != nil {
		t.Fatal(err)
	}
	const anchor = "    uses validation sales.order_line.quantity_positive\n"
	edited := strings.Replace(string(application), anchor,
		anchor+
			"    uses validation sales.order_line.shipped_not_before_april\n"+
			"    uses validation sales.order_line.shipped_not_after_april\n"+
			"    uses validation sales.order_line.some_shipped_before_april\n"+
			"    uses validation sales.order_line.some_shipped_after_april\n"+
			"    uses validation sales.order_line.shipped_not_before_period_end\n"+
			"    uses validation sales.order_line.shipped_not_after_period_end\n", 1)
	if edited == string(application) {
		t.Fatalf("%s has no anchored uses validation", applicationPath)
	}
	if err := os.WriteFile(applicationPath, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// TestTheGeneratedApplicationAnswersDayRowComparisons reads real rows and
// answers the four day comparisons from the same declared read. A day is read
// as the normalised day: order 4101 ships on 2026-04-05 with a period that ends
// on 2026-04-10, order 4102 ships on 2026-03-20 with a period that ends on
// 2026-03-25, and order 4103 has no lines.
func TestTheGeneratedApplicationAnswersDayRowComparisons(t *testing.T) {
	root := installDayWorkspace(t)
	db := realReaderDatabase(t)
	for _, statement := range []string{
		`drop table if exists public.order_lines`,
		`create table public.order_lines (
			order_line_id bigint primary key,
			order_id bigint not null,
			line_number bigint not null,
			item_code varchar not null,
			quantity numeric not null,
			unit_price numeric not null,
			shipped_on date,
			period_end date
		)`,
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("prepare order_lines: %v", err)
		}
	}
	t.Cleanup(func() { _, _ = db.Exec(`drop table if exists public.order_lines`) })
	for _, row := range []struct {
		id, order, line      int
		shippedOn, periodEnd string
	}{
		{1, 4101, 1, "2026-04-05", "2026-04-10"},
		{2, 4102, 1, "2026-03-20", "2026-03-25"},
	} {
		if _, err := db.Exec(`insert into public.order_lines
			(order_line_id, order_id, line_number, item_code, quantity, unit_price, shipped_on, period_end)
			values ($1, $2, $3, 'M-100', 1, 10, $4, $5)`,
			row.id, row.order, row.line, row.shippedOn, row.periodEnd); err != nil {
			t.Fatalf("insert order_line %d: %v", row.id, err)
		}
	}

	app, err := targetgen.Generate(targetgen.Options{
		Root: root,
		Rules: []string{
			"sales.order_line.shipped_not_before_april",
			"sales.order_line.shipped_not_after_april",
			"sales.order_line.some_shipped_before_april",
			"sales.order_line.some_shipped_after_april",
			"sales.order_line.shipped_not_before_period_end",
			"sales.order_line.shipped_not_after_period_end",
		},
		ReaderID: "sales_core/sales_core.order_line/find_by_order/sql/postgres",
	})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if len(app.Rules) != 6 {
		t.Fatalf("lowered %d rules, expected six day comparisons", len(app.Rules))
	}
	for _, rule := range app.Rules {
		if !rule.RowComparison {
			t.Fatalf("rule %s is not a row comparison: %+v", rule.ID, rule)
		}
		if rule.Attribute != "sales.order_line.shipped_on" {
			t.Fatalf("rule %s reads %s", rule.ID, rule.Attribute)
		}
	}
	built, err := targetgen.Build(targetgen.BuildOptions{
		Generation: app,
		Dir:        filepath.Join(t.TempDir(), "build"),
		ModulePath: "example.com/day-row-app",
	})
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	binary := filepath.Join(t.TempDir(), "app")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	if err := os.WriteFile(binary, built.Binary, 0o700); err != nil {
		t.Fatal(err)
	}

	addr := freeAddress(t)
	cmd := exec.Command(binary, "-serve")
	cmd.Env = append(os.Environ(),
		"TEI_TARGET_ADDR="+addr,
		"TEI_TARGET_PG_DSN="+os.Getenv("TEI_TEST_POSTGRES_DSN"))
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatalf("start the development server: %v", err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
	})
	if err := waitForServer(addr, 20*time.Second); err != nil {
		t.Fatalf("the server did not answer: %v\n%s", err, stderr.String())
	}

	for _, c := range []struct {
		order, notBefore, notAfter, someBefore, someAfter, beforePeriod, afterPeriod string
	}{
		{"4101", "satisfied", "not-satisfied", "not-satisfied", "satisfied", "not-satisfied", "satisfied"},
		{"4102", "not-satisfied", "satisfied", "satisfied", "not-satisfied", "not-satisfied", "satisfied"},
		{"4103", "satisfied", "satisfied", "not-satisfied", "not-satisfied", "satisfied", "satisfied"},
	} {
		response, err := http.Get("http://" + addr + "/relations?order_id=" + c.order)
		if err != nil {
			t.Fatalf("order %s: %v", c.order, err)
		}
		var body struct {
			Coverage string            `json:"coverage"`
			Answers  map[string]string `json:"answers"`
			Reasons  map[string]string `json:"reasons"`
		}
		if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
			response.Body.Close()
			t.Fatalf("order %s: %v", c.order, err)
		}
		response.Body.Close()
		if body.Coverage != "complete" {
			t.Fatalf("order %s coverage=%q, want complete", c.order, body.Coverage)
		}
		for rule, want := range map[string]string{
			"sales.order_line.shipped_not_before_april":      c.notBefore,
			"sales.order_line.shipped_not_after_april":       c.notAfter,
			"sales.order_line.some_shipped_before_april":     c.someBefore,
			"sales.order_line.some_shipped_after_april":      c.someAfter,
			"sales.order_line.shipped_not_before_period_end": c.beforePeriod,
			"sales.order_line.shipped_not_after_period_end":  c.afterPeriod,
		} {
			if got := body.Answers[rule]; got != want {
				t.Fatalf("order %s %s=%q, independently expected %q (answers=%v reasons=%v)",
					c.order, rule, got, want, body.Answers, body.Reasons)
			}
		}
		if len(body.Reasons) != 0 {
			t.Fatalf("order %s decided answers carry reasons: %v", c.order, body.Reasons)
		}
	}
}
