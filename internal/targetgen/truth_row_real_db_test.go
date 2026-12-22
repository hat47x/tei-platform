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

// installTruthWorkspace copies the reference Workspace, adds one boolean
// attribute to the order line (and the physical column it reads) and the four
// truth row operators with their implementation selection.
func installTruthWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	copyTree(t, filepath.Join("..", "..", "reference", "workspace"), root)

	dataPath := filepath.Join(root, "semantic", "sales", "order.tei")
	data, err := os.ReadFile(dataPath)
	if err != nil {
		t.Fatal(err)
	}
	const attributes = "    attribute shippedOn type std.date\n"
	edited := strings.Replace(string(data), attributes,
		attributes+"    attribute settled type std.boolean\n", 1)
	if edited == string(data) {
		t.Fatalf("%s has no anchored shippedOn attribute", dataPath)
	}
	if err := os.WriteFile(dataPath, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}

	persistencePath := filepath.Join(root, "databases", "sales-core", "persistence", "order-line.tei")
	persistence, err := os.ReadFile(persistencePath)
	if err != nil {
		t.Fatal(err)
	}
	const anchor = "    primary-key sales.order_line.order_line_id\n"
	edited = strings.Replace(string(persistence), anchor,
		anchor+"    column sales.order_line.settled -> settled storage boolean optional\n", 1)
	if edited == string(persistence) {
		t.Fatalf("%s has no anchored primary key", persistencePath)
	}
	if err := os.WriteFile(persistencePath, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}

	sqlPath := filepath.Join(root, "databases", "sales-core", "query-realizations", "order-line-find-by-order.sql")
	sqlText, err := os.ReadFile(sqlPath)
	if err != nil {
		t.Fatal(err)
	}
	editedSQL := strings.Replace(string(sqlText), "    shipped_on\n", "    shipped_on,\n    settled\n", 1)
	if editedSQL == string(sqlText) {
		t.Fatalf("%s has no anchored shipped_on column", sqlPath)
	}
	if err := os.WriteFile(sqlPath, []byte(editedSQL), 0o644); err != nil {
		t.Fatal(err)
	}

	realizationPath := filepath.Join(root, "databases", "sales-core", "query-realizations", "order-line-find-by-order.tei")
	realization, err := os.ReadFile(realizationPath)
	if err != nil {
		t.Fatal(err)
	}
	const resultAnchor = "        column shipped_on -> sales.order_line.shipped_on\n"
	edited = strings.Replace(string(realization), resultAnchor,
		resultAnchor+"        column settled -> sales.order_line.settled\n", 1)
	if edited == string(realization) {
		t.Fatalf("%s has no anchored result column", realizationPath)
	}
	if err := os.WriteFile(realizationPath, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}

	document := "# 真偽の行比較\n\n```tei\n" +
		"namespace sales\n\n" +
		"operator sales.every_is_true:\n" +
		"  takes value: truth of each row\n" +
		"  refutes on some rows\n\n" +
		"operator sales.every_is_false:\n" +
		"  takes value: truth of each row\n" +
		"  refutes on some rows\n\n" +
		"operator sales.some_is_true:\n" +
		"  takes value: truth of each row\n" +
		"  confirms on some rows\n\n" +
		"operator sales.some_is_false:\n" +
		"  takes value: truth of each row\n" +
		"  confirms on some rows\n\n" +
		"rule sales.order.lines.every_line_settled:\n" +
		"  sales.order_line.settled is sales.every_is_true per sales.order.lines\n\n" +
		"rule sales.order.lines.every_line_unsettled:\n" +
		"  sales.order_line.settled is sales.every_is_false per sales.order.lines\n\n" +
		"rule sales.order.lines.some_line_settled:\n" +
		"  sales.order_line.settled is sales.some_is_true per sales.order.lines\n\n" +
		"rule sales.order.lines.some_line_unsettled:\n" +
		"  sales.order_line.settled is sales.some_is_false per sales.order.lines\n" +
		"```\n"
	if err := os.WriteFile(filepath.Join(root, "semantic", "sales", "zz-truth-row.tei.md"), []byte(document), 0o644); err != nil {
		t.Fatal(err)
	}
	manifest := filepath.Join(root, "tei.workspace.yaml")
	manifestData, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	addition := "  - operator: sales.every_is_true\n    use: tei.truth.every-is-true\n" +
		"  - operator: sales.every_is_false\n    use: tei.truth.every-is-false\n" +
		"  - operator: sales.some_is_true\n    use: tei.truth.some-is-true\n" +
		"  - operator: sales.some_is_false\n    use: tei.truth.some-is-false\n"
	if err := os.WriteFile(manifest, []byte(string(manifestData)+addition), 0o644); err != nil {
		t.Fatal(err)
	}
	applicationPath := filepath.Join(root, "applications", "order-entry", "application.tei")
	application, err := os.ReadFile(applicationPath)
	if err != nil {
		t.Fatal(err)
	}
	const usesAnchor = "    uses validation sales.order_line.quantity_positive\n"
	edited = strings.Replace(string(application), usesAnchor,
		usesAnchor+
			"    uses validation sales.order.lines.every_line_settled\n"+
			"    uses validation sales.order.lines.every_line_unsettled\n"+
			"    uses validation sales.order.lines.some_line_settled\n"+
			"    uses validation sales.order.lines.some_line_unsettled\n", 1)
	if edited == string(application) {
		t.Fatalf("%s has no anchored uses validation", applicationPath)
	}
	if err := os.WriteFile(applicationPath, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// TestTheGeneratedApplicationAnswersTruthRowOperators reads real rows and
// answers the four truth operators from the same declared read. Order 4401 holds
// a false settled flag, 4402 holds true, 4403 has no lines, and 4404 holds NULL.
func TestTheGeneratedApplicationAnswersTruthRowOperators(t *testing.T) {
	root := installTruthWorkspace(t)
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
			settled boolean
		)`,
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("prepare order_lines: %v", err)
		}
	}
	t.Cleanup(func() { _, _ = db.Exec(`drop table if exists public.order_lines`) })
	for _, row := range []struct {
		id, order, line int
		settled         any
	}{
		{1, 4401, 1, false},
		{2, 4402, 1, true},
		{3, 4404, 1, nil},
	} {
		if _, err := db.Exec(`insert into public.order_lines
			(order_line_id, order_id, line_number, item_code, quantity, unit_price, settled)
			values ($1, $2, $3, 'M-100', 1, 10, $4)`,
			row.id, row.order, row.line, row.settled); err != nil {
			t.Fatalf("insert order_line %d: %v", row.id, err)
		}
	}

	app, err := targetgen.Generate(targetgen.Options{
		Root: root,
		Rules: []string{
			"sales.order.lines.every_line_settled",
			"sales.order.lines.every_line_unsettled",
			"sales.order.lines.some_line_settled",
			"sales.order.lines.some_line_unsettled",
		},
		ReaderID: "sales_core/sales_core.order_line/find_by_order/sql/postgres",
	})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if len(app.Rules) != 4 {
		t.Fatalf("lowered %d rules, expected four truth row operators", len(app.Rules))
	}
	built, err := targetgen.Build(targetgen.BuildOptions{
		Generation: app,
		Dir:        filepath.Join(t.TempDir(), "build"),
		ModulePath: "example.com/truth-row-app",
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
		order, everyTrue, everyFalse, someTrue, someFalse string
		reason                                            string
	}{
		{"4401", "not-satisfied", "satisfied", "not-satisfied", "satisfied", ""},
		{"4402", "satisfied", "not-satisfied", "satisfied", "not-satisfied", ""},
		{"4403", "satisfied", "satisfied", "not-satisfied", "not-satisfied", ""},
		{"4404", "undecided", "undecided", "undecided", "undecided", "value-null (attribute sales.order_line.settled)"},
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
			"sales.order.lines.every_line_settled":   c.everyTrue,
			"sales.order.lines.every_line_unsettled": c.everyFalse,
			"sales.order.lines.some_line_settled":    c.someTrue,
			"sales.order.lines.some_line_unsettled":  c.someFalse,
		} {
			if got := body.Answers[rule]; got != want {
				t.Fatalf("order %s %s=%q, independently expected %q (answers=%v reasons=%v)",
					c.order, rule, got, want, body.Answers, body.Reasons)
			}
		}
		if c.reason == "" {
			if len(body.Reasons) != 0 {
				t.Fatalf("order %s decided answers carry reasons: %v", c.order, body.Reasons)
			}
			continue
		}
		for rule := range body.Answers {
			if got := body.Reasons[rule]; got != c.reason {
				t.Fatalf("order %s %s reason=%q, expected %q", c.order, rule, got, c.reason)
			}
		}
	}
}
