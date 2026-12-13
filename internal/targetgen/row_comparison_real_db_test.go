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

// installRowComparisonWorkspace copies the reference Workspace and adds the
// row-scoped every-at-most contract, two rules (one comparing against a column
// and one against a constant) and their implementation selection.
func installRowComparisonWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	copyTree(t, filepath.Join("..", "..", "reference", "workspace"), root)
	document := "# 行集合の比較\n\n" +
		"各行の数量は、その行の単価以下でなければならない。\n\n" +
		"```tei\n" +
		"namespace sales\n\n" +
		"operator sales.at_most:\n" +
		"  takes value: number of each row\n" +
		"  takes limit: number of each row\n" +
		"  refutes on some rows\n\n" +
		"rule sales.order_line.quantity_at_most_price:\n" +
		"  sales.order_line.quantity is sales.at_most limit: sales.order_line.unit_price per sales.order.lines\n\n" +
		"rule sales.order_line.quantity_at_most_ten:\n" +
		"  sales.order_line.quantity is sales.at_most limit: 10 per sales.order.lines\n\n" +
		"operator sales.at_least:\n" +
		"  takes value: number of each row\n" +
		"  takes floor: number of each row\n\n" +
		"rule sales.order_line.quantity_at_least_price:\n" +
		"  sales.order_line.quantity is sales.at_least floor: sales.order_line.unit_price per sales.order.lines\n\n" +
		"operator sales.some_above:\n" +
		"  takes value: number of each row\n" +
		"  takes limit: number of each row\n" +
		"  confirms on some rows\n\n" +
		"operator sales.some_below:\n" +
		"  takes value: number of each row\n" +
		"  takes floor: number of each row\n" +
		"  confirms on some rows\n\n" +
		"rule sales.order_line.quantity_some_above_price:\n" +
		"  sales.order_line.quantity is sales.some_above limit: sales.order_line.unit_price per sales.order.lines\n\n" +
		"rule sales.order_line.quantity_some_below_price:\n" +
		"  sales.order_line.quantity is sales.some_below floor: sales.order_line.unit_price per sales.order.lines\n" +
		"```\n"
	if err := os.WriteFile(filepath.Join(root, "semantic", "sales", "zz-row-comparison.tei.md"), []byte(document), 0o644); err != nil {
		t.Fatal(err)
	}
	manifest := filepath.Join(root, "tei.workspace.yaml")
	data, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	addition := "  - operator: sales.at_most\n    use: tei.number.every-at-most\n" +
		"  - operator: sales.at_least\n    use: tei.number.every-at-least\n" +
		"  - operator: sales.some_above\n    use: tei.number.some-above\n" +
		"  - operator: sales.some_below\n    use: tei.number.some-below\n"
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
			"    uses validation sales.order_line.quantity_at_most_price\n"+
			"    uses validation sales.order_line.quantity_at_most_ten\n"+
			"    uses validation sales.order_line.quantity_at_least_price\n"+
			"    uses validation sales.order_line.quantity_some_above_price\n"+
			"    uses validation sales.order_line.quantity_some_below_price\n", 1)
	if edited == string(application) {
		t.Fatalf("%s has no anchored uses validation", applicationPath)
	}
	if err := os.WriteFile(applicationPath, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// TestTheGeneratedApplicationAnswersRowComparisons reads real rows and answers
// two row-scoped every-at-most rules: the limit is a column of the same rows in
// one rule and one constant in the other. Order 2001 holds everywhere, 2002
// holds nowhere, 2003 has no lines.
func TestTheGeneratedApplicationAnswersRowComparisons(t *testing.T) {
	root := installRowComparisonWorkspace(t)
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
			shipped_on date
		)`,
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("prepare order_lines: %v", err)
		}
	}
	t.Cleanup(func() { _, _ = db.Exec(`drop table if exists public.order_lines`) })
	for _, row := range []struct {
		id, order, line int
		quantity, price string
	}{
		// 2001: every quantity is at most its own unit price and at most ten.
		{1, 2001, 1, "2", "2"},
		{2, 2001, 2, "3", "5"},
		// 2002: 6 is above both its price (5) and ten.
		{3, 2002, 1, "6", "5"},
		{4, 2002, 2, "2", "3"},
		// 2004: 11 is within its own price (20) but above ten.
		{5, 2004, 1, "11", "20"},
		// 2005: 5 is below its price (10); 2006: 20 is above it.
		{6, 2005, 1, "5", "10"},
		{7, 2006, 1, "20", "10"},
	} {
		if _, err := db.Exec(`insert into public.order_lines
			(order_line_id, order_id, line_number, item_code, quantity, unit_price)
			values ($1, $2, $3, 'M-100', $4, $5)`,
			row.id, row.order, row.line, row.quantity, row.price); err != nil {
			t.Fatalf("insert order_line %d: %v", row.id, err)
		}
	}

	app, err := targetgen.Generate(targetgen.Options{
		Root: root,
		Rules: []string{
			"sales.order_line.quantity_at_most_price",
			"sales.order_line.quantity_at_most_ten",
			"sales.order_line.quantity_at_least_price",
			"sales.order_line.quantity_some_above_price",
			"sales.order_line.quantity_some_below_price",
		},
		ReaderID: "sales_core/sales_core.order_line/find_by_order/sql/postgres",
	})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if len(app.Rules) != 5 {
		t.Fatalf("lowered %d rules, expected both row comparisons", len(app.Rules))
	}
	for _, rule := range app.Rules {
		if !rule.RowComparison {
			t.Fatalf("rule %s is not a row comparison: %+v", rule.ID, rule)
		}
		switch rule.ID {
		case "sales.order_line.quantity_at_most_price":
			if rule.RowKind != "every-at-most" || rule.LimitColumn != "sales.order_line.unit_price" || rule.LimitValue != "" || rule.RowPolicy != "refutes on some rows" {
				t.Fatalf("unexpected column comparison: %+v", rule)
			}
		case "sales.order_line.quantity_at_most_ten":
			if rule.RowKind != "every-at-most" || rule.LimitColumn != "" || rule.LimitValue != "10" {
				t.Fatalf("unexpected constant comparison: %+v", rule)
			}
		}
	}
	built, err := targetgen.Build(targetgen.BuildOptions{
		Generation: app,
		Dir:        filepath.Join(t.TempDir(), "build"),
		ModulePath: "example.com/row-comparison-app",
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
		order, columnState, tenState, leastState, aboveState, belowState string
	}{
		{"2001", "satisfied", "satisfied", "not-satisfied", "not-satisfied", "satisfied"},
		{"2002", "not-satisfied", "satisfied", "not-satisfied", "satisfied", "satisfied"},
		{"2003", "satisfied", "satisfied", "satisfied", "not-satisfied", "not-satisfied"},
		{"2004", "satisfied", "not-satisfied", "not-satisfied", "not-satisfied", "satisfied"},
		{"2005", "satisfied", "satisfied", "not-satisfied", "not-satisfied", "satisfied"},
		{"2006", "not-satisfied", "not-satisfied", "satisfied", "satisfied", "not-satisfied"},
	} {
		response, err := http.Get("http://" + addr + "/relations?order_id=" + c.order)
		if err != nil {
			t.Fatalf("GET /relations for order %s: %v", c.order, err)
		}
		var body struct {
			Coverage string            `json:"coverage"`
			Answers  map[string]string `json:"answers"`
			Reasons  map[string]string `json:"reasons"`
		}
		if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
			response.Body.Close()
			t.Fatalf("decode /relations for order %s: %v", c.order, err)
		}
		response.Body.Close()
		if body.Coverage != "complete" {
			t.Fatalf("order %s coverage=%q, expected complete", c.order, body.Coverage)
		}
		if body.Answers["sales.order_line.quantity_at_most_price"] != c.columnState {
			t.Fatalf("order %s column rule=%q, expected %s (answers=%v reasons=%v)",
				c.order, body.Answers["sales.order_line.quantity_at_most_price"], c.columnState, body.Answers, body.Reasons)
		}
		if body.Answers["sales.order_line.quantity_at_least_price"] != c.leastState {
			t.Fatalf("order %s at-least rule=%q, expected %s (answers=%v reasons=%v)",
				c.order, body.Answers["sales.order_line.quantity_at_least_price"], c.leastState, body.Answers, body.Reasons)
		}
		if body.Answers["sales.order_line.quantity_some_above_price"] != c.aboveState {
			t.Fatalf("order %s some-above rule=%q, expected %s (answers=%v reasons=%v)",
				c.order, body.Answers["sales.order_line.quantity_some_above_price"], c.aboveState, body.Answers, body.Reasons)
		}
		if body.Answers["sales.order_line.quantity_some_below_price"] != c.belowState {
			t.Fatalf("order %s some-below rule=%q, expected %s (answers=%v reasons=%v)",
				c.order, body.Answers["sales.order_line.quantity_some_below_price"], c.belowState, body.Answers, body.Reasons)
		}
		if body.Answers["sales.order_line.quantity_at_most_ten"] != c.tenState {
			t.Fatalf("order %s constant rule=%q, expected %s (answers=%v reasons=%v)",
				c.order, body.Answers["sales.order_line.quantity_at_most_ten"], c.tenState, body.Answers, body.Reasons)
		}
	}
}
