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

// installUnaryRowWorkspace copies the reference Workspace and adds the four
// sign and zero row operators, one rule for each, and their implementation
// selection.
func installUnaryRowWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	copyTree(t, filepath.Join("..", "..", "reference", "workspace"), root)
	document := "# 符号とゼロの行演算\n\n```tei\n" +
		"namespace sales\n\n" +
		"operator sales.every_non_negative:\n" +
		"  takes value: number of each row\n" +
		"  refutes on some rows\n\n" +
		"operator sales.every_non_zero:\n" +
		"  takes value: number of each row\n" +
		"  refutes on some rows\n\n" +
		"operator sales.some_zero:\n" +
		"  takes value: number of each row\n" +
		"  confirms on some rows\n\n" +
		"operator sales.some_negative:\n" +
		"  takes value: number of each row\n" +
		"  confirms on some rows\n\n" +
		"operator sales.every_non_negative_absent_zero:\n" +
		"  takes value: number of each row absent as zero\n" +
		"  refutes on some rows\n\n" +
		"rule sales.order_line.price_every_non_negative:\n" +
		"  sales.order_line.unit_price is sales.every_non_negative per sales.order.lines\n\n" +
		"rule sales.order_line.price_every_non_negative_absent_zero:\n" +
		"  sales.order_line.unit_price is sales.every_non_negative_absent_zero per sales.order.lines\n\n" +
		"rule sales.order_line.quantity_every_non_zero:\n" +
		"  sales.order_line.quantity is sales.every_non_zero per sales.order.lines\n\n" +
		"rule sales.order_line.quantity_some_zero:\n" +
		"  sales.order_line.quantity is sales.some_zero per sales.order.lines\n\n" +
		"rule sales.order_line.price_some_negative:\n" +
		"  sales.order_line.unit_price is sales.some_negative per sales.order.lines\n" +
		"```\n"
	if err := os.WriteFile(filepath.Join(root, "semantic", "sales", "zz-unary-row.tei.md"), []byte(document), 0o644); err != nil {
		t.Fatal(err)
	}
	manifest := filepath.Join(root, "tei.workspace.yaml")
	data, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	addition := "  - operator: sales.every_non_negative\n    use: tei.number.every-non-negative\n" +
		"  - operator: sales.every_non_negative_absent_zero\n    use: tei.number.every-non-negative\n" +
		"  - operator: sales.every_non_zero\n    use: tei.number.every-non-zero\n" +
		"  - operator: sales.some_zero\n    use: tei.number.some-zero\n" +
		"  - operator: sales.some_negative\n    use: tei.number.some-negative\n"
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
			"    uses validation sales.order_line.price_every_non_negative\n"+
			"    uses validation sales.order_line.price_every_non_negative_absent_zero\n"+
			"    uses validation sales.order_line.quantity_every_non_zero\n"+
			"    uses validation sales.order_line.quantity_some_zero\n"+
			"    uses validation sales.order_line.price_some_negative\n", 1)
	if edited == string(application) {
		t.Fatalf("%s has no anchored uses validation", applicationPath)
	}
	if err := os.WriteFile(applicationPath, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// TestTheGeneratedApplicationAnswersUnaryRowOperators reads real rows and
// answers the four sign and zero operators from the same declared read. Order
// 4001 holds a negative price and a zero quantity, 4002 holds neither, and 4003
// has no lines.
func TestTheGeneratedApplicationAnswersUnaryRowOperators(t *testing.T) {
	root := installUnaryRowWorkspace(t)
	db := realReaderDatabase(t)
	for _, statement := range []string{
		`drop table if exists public.order_lines`,
		`create table public.order_lines (
			order_line_id bigint primary key,
			order_id bigint not null,
			line_number bigint not null,
			item_code varchar not null,
			quantity numeric not null,
			unit_price numeric,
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
		{1, 4001, 1, "0", "-5"},
		{2, 4002, 1, "2", "10"},
		{3, 4002, 2, "3", "20"},
		{4, 4004, 1, "1", "NULL"},
	} {
		var price any = row.price
		if row.price == "NULL" {
			price = nil
		}
		if _, err := db.Exec(`insert into public.order_lines
			(order_line_id, order_id, line_number, item_code, quantity, unit_price)
			values ($1, $2, $3, 'M-100', $4, $5)`,
			row.id, row.order, row.line, row.quantity, price); err != nil {
			t.Fatalf("insert order_line %d: %v", row.id, err)
		}
	}

	app, err := targetgen.Generate(targetgen.Options{
		Root: root,
		Rules: []string{
			"sales.order_line.price_every_non_negative",
			"sales.order_line.price_every_non_negative_absent_zero",
			"sales.order_line.quantity_every_non_zero",
			"sales.order_line.quantity_some_zero",
			"sales.order_line.price_some_negative",
		},
		ReaderID: "sales_core/sales_core.order_line/find_by_order/sql/postgres",
	})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if len(app.Rules) != 5 {
		t.Fatalf("lowered %d rules, expected four unary row operators", len(app.Rules))
	}
	for _, rule := range app.Rules {
		if !rule.RowComparison {
			t.Fatalf("rule %s is not a row comparison: %+v", rule.ID, rule)
		}
		if rule.LimitColumn != "" || rule.LimitValue != "" {
			t.Fatalf("the unary rule %s carries a bound: %+v", rule.ID, rule)
		}
	}
	built, err := targetgen.Build(targetgen.BuildOptions{
		Generation: app,
		Dir:        filepath.Join(t.TempDir(), "build"),
		ModulePath: "example.com/unary-row-app",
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
		order, priceNonNegative, quantityNonZero, quantityZero, priceNegative string
	}{
		{"4001", "not-satisfied", "not-satisfied", "satisfied", "satisfied"},
		{"4002", "satisfied", "satisfied", "not-satisfied", "not-satisfied"},
		{"4003", "satisfied", "satisfied", "not-satisfied", "not-satisfied"},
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
			"sales.order_line.price_every_non_negative":             c.priceNonNegative,
			"sales.order_line.price_every_non_negative_absent_zero": c.priceNonNegative,
			"sales.order_line.quantity_every_non_zero":              c.quantityNonZero,
			"sales.order_line.quantity_some_zero":                   c.quantityZero,
			"sales.order_line.price_some_negative":                  c.priceNegative,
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

	// A row whose price the database holds as NULL: the plain operator keeps the
	// row's own reason (a null is a value that is absent, not one read as zero),
	// and the rule that declares `absent as zero` reads it as zero, which is
	// not negative.
	response, err := http.Get("http://" + addr + "/relations?order_id=4004")
	if err != nil {
		t.Fatalf("order 4004: %v", err)
	}
	var nullBody struct {
		Coverage string            `json:"coverage"`
		Answers  map[string]string `json:"answers"`
		Reasons  map[string]string `json:"reasons"`
	}
	if err := json.NewDecoder(response.Body).Decode(&nullBody); err != nil {
		response.Body.Close()
		t.Fatalf("order 4004: %v", err)
	}
	response.Body.Close()
	if nullBody.Coverage != "complete" {
		t.Fatalf("order 4004 coverage=%q, want complete", nullBody.Coverage)
	}
	if got := nullBody.Answers["sales.order_line.price_every_non_negative"]; got != "undecided" {
		t.Fatalf("order 4004 price_every_non_negative=%q, want undecided: the price is NULL", got)
	}
	if got := nullBody.Reasons["sales.order_line.price_every_non_negative"]; got != "value-null (attribute sales.order_line.unit_price)" {
		t.Fatalf("order 4004 reason=%q, want value-null about the unit price", got)
	}
	if got := nullBody.Answers["sales.order_line.price_every_non_negative_absent_zero"]; got != "satisfied" {
		t.Fatalf("order 4004 price_every_non_negative_absent_zero=%q, want satisfied: absent as zero is not negative", got)
	}
	if _, held := nullBody.Reasons["sales.order_line.price_every_non_negative_absent_zero"]; held {
		t.Fatalf("order 4004 the absent-as-zero answer carries a reason: %v", nullBody.Reasons)
	}
}
