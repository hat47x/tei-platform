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

// installRangeWorkspace copies the reference Workspace and adds the two range
// row operators and their implementation selection.
func installRangeWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	copyTree(t, filepath.Join("..", "..", "reference", "workspace"), root)
	document := "# 範囲の行比較\n\n```tei\n" +
		"namespace sales\n\n" +
		"operator sales.every_within:\n" +
		"  takes value: number of each row\n" +
		"  takes low: number of each row\n" +
		"  takes high: number of each row\n" +
		"  refutes on some rows\n\n" +
		"operator sales.some_outside:\n" +
		"  takes value: number of each row\n" +
		"  takes low: number of each row\n" +
		"  takes high: number of each row\n" +
		"  confirms on some rows\n\n" +
		"rule sales.order_line.quantity_within_2_10:\n" +
		"  sales.order_line.quantity is sales.every_within low: 2 high: 10 per sales.order.lines\n\n" +
		"rule sales.order_line.quantity_outside_2_10:\n" +
		"  sales.order_line.quantity is sales.some_outside low: 2 high: 10 per sales.order.lines\n\n" +
		"rule sales.order_line.quantity_within_price_to_ten:\n" +
		"  sales.order_line.quantity is sales.every_within low: sales.order_line.unit_price high: 10 per sales.order.lines\n" +
		"```\n"
	if err := os.WriteFile(filepath.Join(root, "semantic", "sales", "zz-range-row.tei.md"), []byte(document), 0o644); err != nil {
		t.Fatal(err)
	}
	manifest := filepath.Join(root, "tei.workspace.yaml")
	manifestData, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	addition := "  - operator: sales.every_within\n    use: tei.number.every-within\n" +
		"  - operator: sales.some_outside\n    use: tei.number.some-outside\n"
	if err := os.WriteFile(manifest, []byte(string(manifestData)+addition), 0o644); err != nil {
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
			"    uses validation sales.order_line.quantity_within_2_10\n"+
			"    uses validation sales.order_line.quantity_outside_2_10\n"+
			"    uses validation sales.order_line.quantity_within_price_to_ten\n", 1)
	if edited == string(application) {
		t.Fatalf("%s has no anchored uses validation", applicationPath)
	}
	if err := os.WriteFile(applicationPath, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// TestTheGeneratedApplicationAnswersRangeRowComparisons reads real rows and
// answers the range comparisons from the same declared read. 4501 holds 5
// (within 2..10), 4502 holds 1 (below), 4503 holds 20 (above), 4504 has no
// lines, and 4506 holds 5 with a unit price of 9 so the column-bound low
// refutes it.
func TestTheGeneratedApplicationAnswersRangeRowComparisons(t *testing.T) {
	root := installRangeWorkspace(t)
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
		{1, 4501, 1, "5", "2"},
		{2, 4502, 1, "1", "2"},
		{3, 4503, 1, "20", "2"},
		{4, 4506, 1, "5", "9"},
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
			"sales.order_line.quantity_within_2_10",
			"sales.order_line.quantity_outside_2_10",
			"sales.order_line.quantity_within_price_to_ten",
		},
		ReaderID: "sales_core/sales_core.order_line/find_by_order/sql/postgres",
	})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if len(app.Rules) != 3 {
		t.Fatalf("lowered %d rules, expected three range comparisons", len(app.Rules))
	}
	built, err := targetgen.Build(targetgen.BuildOptions{
		Generation: app,
		Dir:        filepath.Join(t.TempDir(), "build"),
		ModulePath: "example.com/range-row-app",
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
		order, within, outside, withinPrice string
	}{
		{"4501", "satisfied", "not-satisfied", "satisfied"},
		{"4502", "not-satisfied", "satisfied", "not-satisfied"},
		{"4503", "not-satisfied", "satisfied", "not-satisfied"},
		{"4504", "satisfied", "not-satisfied", "satisfied"},
		{"4506", "satisfied", "not-satisfied", "not-satisfied"},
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
			"sales.order_line.quantity_within_2_10":         c.within,
			"sales.order_line.quantity_outside_2_10":        c.outside,
			"sales.order_line.quantity_within_price_to_ten": c.withinPrice,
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
