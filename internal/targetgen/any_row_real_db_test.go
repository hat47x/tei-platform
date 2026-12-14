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

func installAnyWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	copyTree(t, filepath.Join("..", "..", "reference", "workspace"), root)
	document := "# 任意型の行比較\n\n```tei\n" +
		"namespace sales\n\n" +
		"operator sales.any_every_same_as:\n" +
		"  takes value: any of each row\n" +
		"  takes other: any\n" +
		"  refutes on some rows\n\n" +
		"operator sales.any_every_different_from:\n" +
		"  takes value: any of each row\n" +
		"  takes other: any\n" +
		"  refutes on some rows\n\n" +
		"operator sales.any_some_same_as:\n" +
		"  takes value: any of each row\n" +
		"  takes other: any\n" +
		"  confirms on some rows\n\n" +
		"operator sales.any_some_different_from:\n" +
		"  takes value: any of each row\n" +
		"  takes other: any\n" +
		"  confirms on some rows\n\n" +
		"rule sales.order_line.quantity_same_as_ten:\n" +
		"  sales.order_line.quantity is sales.any_every_same_as other: 10 per sales.order.lines\n\n" +
		"rule sales.order_line.quantity_differs_from_ten:\n" +
		"  sales.order_line.quantity is sales.any_some_different_from other: 10 per sales.order.lines\n\n" +
		"rule sales.order_line.item_code_same_as_m100:\n" +
		"  sales.order_line.item_code is sales.any_every_same_as other: \"M-100\" per sales.order.lines\n\n" +
		"rule sales.order_line.quantity_same_as_item_code:\n" +
		"  sales.order_line.quantity is sales.any_every_same_as other: sales.order_line.item_code per sales.order.lines\n\n" +
		"rule sales.order_line.quantity_differs_from_item_code:\n" +
		"  sales.order_line.quantity is sales.any_some_different_from other: sales.order_line.item_code per sales.order.lines\n" +
		"```\n"
	if err := os.WriteFile(filepath.Join(root, "semantic", "sales", "zz-any-row.tei.md"), []byte(document), 0o644); err != nil {
		t.Fatal(err)
	}
	manifest := filepath.Join(root, "tei.workspace.yaml")
	manifestData, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	addition := "  - operator: sales.any_every_same_as\n    use: tei.any.every-same-as\n" +
		"  - operator: sales.any_every_different_from\n    use: tei.any.every-different-from\n" +
		"  - operator: sales.any_some_same_as\n    use: tei.any.some-same-as\n" +
		"  - operator: sales.any_some_different_from\n    use: tei.any.some-different-from\n"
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
			"    uses validation sales.order_line.quantity_same_as_ten\n"+
			"    uses validation sales.order_line.quantity_differs_from_ten\n"+
			"    uses validation sales.order_line.item_code_same_as_m100\n"+
			"    uses validation sales.order_line.quantity_same_as_item_code\n"+
			"    uses validation sales.order_line.quantity_differs_from_item_code\n", 1)
	if edited == string(application) {
		t.Fatalf("%s has no anchored uses validation", applicationPath)
	}
	if err := os.WriteFile(applicationPath, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// TestTheGeneratedApplicationAnswersAnyRowComparisons reads real rows and
// answers the any comparisons from the same declared read. Order 4601 holds
// quantity 10 with code M-100, 4602 holds 5 with M-100, 4603 has no lines, and
// 4604 holds 10 with M-200. A number and a text that spell the same characters
// are different values.
func TestTheGeneratedApplicationAnswersAnyRowComparisons(t *testing.T) {
	root := installAnyWorkspace(t)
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
		quantity, code  string
	}{
		{1, 4601, 1, "10", "M-100"},
		{2, 4602, 1, "5", "M-100"},
		{4, 4604, 1, "10", "M-200"},
	} {
		if _, err := db.Exec(`insert into public.order_lines
			(order_line_id, order_id, line_number, item_code, quantity, unit_price)
			values ($1, $2, $3, $4, $5, 10)`,
			row.id, row.order, row.line, row.code, row.quantity); err != nil {
			t.Fatalf("insert order_line %d: %v", row.id, err)
		}
	}

	app, err := targetgen.Generate(targetgen.Options{
		Root: root,
		Rules: []string{
			"sales.order_line.quantity_same_as_ten",
			"sales.order_line.quantity_differs_from_ten",
			"sales.order_line.item_code_same_as_m100",
			"sales.order_line.quantity_same_as_item_code",
			"sales.order_line.quantity_differs_from_item_code",
		},
		ReaderID: "sales_core/sales_core.order_line/find_by_order/sql/postgres",
	})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if len(app.Rules) != 5 {
		t.Fatalf("lowered %d rules, expected five any comparisons", len(app.Rules))
	}
	built, err := targetgen.Build(targetgen.BuildOptions{
		Generation: app,
		Dir:        filepath.Join(t.TempDir(), "build"),
		ModulePath: "example.com/any-row-app",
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
		order, sameTen, differsTen, codeSame, crossSame, crossDiffers string
	}{
		{"4601", "satisfied", "not-satisfied", "satisfied", "not-satisfied", "satisfied"},
		{"4602", "not-satisfied", "satisfied", "satisfied", "not-satisfied", "satisfied"},
		{"4603", "satisfied", "not-satisfied", "satisfied", "satisfied", "not-satisfied"},
		{"4604", "satisfied", "not-satisfied", "not-satisfied", "not-satisfied", "satisfied"},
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
			"sales.order_line.quantity_same_as_ten":            c.sameTen,
			"sales.order_line.quantity_differs_from_ten":       c.differsTen,
			"sales.order_line.item_code_same_as_m100":          c.codeSame,
			"sales.order_line.quantity_same_as_item_code":      c.crossSame,
			"sales.order_line.quantity_differs_from_item_code": c.crossDiffers,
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
